package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
)

// HighlightRulesVersion é a versão das regras de conteúdo patrocinado que quem pede um
// destaque aceita no formulário. É própria do destaque: não é TermsVersion, e mudar as
// regras daqui não pede que ninguém aceite os termos de novo. Destaques novos e reenviados
// aceitam a versão atual.
const HighlightRulesVersion = "2026-11-25"

const (
	maxHighlightTitle       = 100
	maxHighlightSummary     = 140
	maxHighlightLocation    = 120
	maxHighlightTicketPrice = 60
	maxHighlightDescription = 2000
	maxHighlightLink        = 500
)

var (
	ErrHighlightFinal    = errors.New("Este destaque já foi encerrado")
	ErrHighlightLive     = errors.New("Este destaque já foi ao ar; encerre-o em vez de apagar")
	ErrHighlightSent     = errors.New("Este destaque já foi enviado e aguarda aprovação")
	ErrHighlightNoSend   = errors.New("Só um rascunho ou um destaque recusado pode ser enviado")
	ErrHighlightLiveEdit = errors.New("Edite o destaque aprovado para criar a versão em revisão e envie as fotos nela")
	ErrHighlightRevision = errors.New("Esta é a versão em revisão; apague-a para descartá-la")
)

// HighlightDeps usa struct para que dependências novas não mudem a assinatura do construtor.
type HighlightDeps struct {
	Highlights HighlightStore
	Users      UserStore
	Files      FileStore
	// Notice guarda o aviso de preço do formulário; nil = sem aviso (404 na leitura).
	Notice HighlightNoticeStore
	// Borders dá os vizinhos do bairro de quem vê; nil = só o próprio bairro.
	Borders BorderStore
}

// HighlightService é o pedido de destaque: quem pede cria o rascunho, edita, envia para
// aprovação, acompanha, encerra e apaga o que nunca foi ao ar. A aprovação é do admin.
type HighlightService struct {
	d   HighlightDeps
	Now func() time.Time
}

func NewHighlightService(d HighlightDeps) *HighlightService {
	return &HighlightService{d: d, Now: time.Now}
}

// HighlightInput é o corpo de criar e editar. Não tem bairro: ele vem sempre da conta,
// lida do banco, e um valor do cliente é ignorado.
type HighlightInput struct {
	Kind        domain.HighlightKind `json:"kind"`
	Title       string               `json:"title"`
	Summary     string               `json:"summary"`
	Location    string               `json:"location"`
	TicketPrice string               `json:"ticket_price"`
	Description string               `json:"description"`
	LinkURL     string               `json:"link_url"`
	StartsAt    *time.Time           `json:"starts_at"`
	EndsAt      *time.Time           `json:"ends_at"`
	ShowFrom    *time.Time           `json:"show_from"`
	// AcceptRules só vale ao editar um aprovado: a versão em revisão volta para a
	// aprovação, e quem reenvia aceita a versão atual das regras.
	AcceptRules bool `json:"accept_rules"`
}

// publisher devolve a conta se ela pode anunciar (mesma regra e mesma recusa dos anúncios)
// e, se não, a recusa do primeiro item que falta.
func (s *HighlightService) publisher(ctx context.Context, userID uuid.UUID) (domain.User, error) {
	u, err := s.d.Users.GetByID(ctx, userID)
	if err != nil {
		return domain.User{}, err
	}
	if msg := publishRefusalFor(u); msg != "" {
		return domain.User{}, &PublishNotAllowedError{Message: msg}
	}
	return u, nil
}

// owned devolve o destaque se é da conta; de outra conta, repository.ErrNotFound (404):
// não revela que existe.
func (s *HighlightService) owned(ctx context.Context, ownerID, id uuid.UUID) (domain.Highlight, error) {
	h, err := s.d.Highlights.GetByID(ctx, id)
	if err != nil {
		return domain.Highlight{}, err
	}
	if h.UserID != ownerID {
		return domain.Highlight{}, repository.ErrNotFound
	}
	return h, nil
}

// Create grava um rascunho. O bairro é o da conta, lido do banco.
func (s *HighlightService) Create(ctx context.Context, ownerID uuid.UUID, in HighlightInput) (domain.Highlight, error) {
	if !in.Kind.Valid() {
		return domain.Highlight{}, invalid("kind", "escolha evento ou divulgação")
	}
	in, err := normalizeHighlight(in, in.Kind)
	if err != nil {
		return domain.Highlight{}, err
	}
	owner, err := s.publisher(ctx, ownerID)
	if err != nil {
		return domain.Highlight{}, err
	}
	now := s.Now()
	h := domain.Highlight{
		ID: uuid.New(), UserID: ownerID, Kind: in.Kind, Status: domain.HighlightDraft,
		NeighborhoodID: *owner.NeighborhoodID, Photos: []string{}, CreatedAt: now, UpdatedAt: now,
	}
	applyHighlight(&h, in)
	if err := s.d.Highlights.Create(ctx, h); err != nil {
		return domain.Highlight{}, err
	}
	return s.d.Highlights.GetByID(ctx, h.ID)
}

// Get devolve o destaque da conta (com a versão em revisão, se houver).
func (s *HighlightService) Get(ctx context.Context, ownerID, id uuid.UUID) (domain.Highlight, error) {
	return s.owned(ctx, ownerID, id)
}

// Public devolve a página pública do destaque: só o aprovado, no período e de conta não
// suspensa, para qualquer pessoa (visitante incluído). Em qualquer outro caso (não existe,
// aguardando, recusado, encerrado, tirado do ar, fora do período, versão em revisão, dono
// suspenso) é repository.ErrNotFound, para não revelar o que existe. A conta suspensa não
// muda o status do destaque: reativada, a página volta.
func (s *HighlightService) Public(ctx context.Context, id uuid.UUID) (domain.HighlightPublic, error) {
	h, err := s.d.Highlights.GetByID(ctx, id)
	if err != nil {
		return domain.HighlightPublic{}, err
	}
	if !h.LiveAt(s.Now()) {
		return domain.HighlightPublic{}, repository.ErrNotFound
	}
	owner, err := s.d.Users.GetByID(ctx, h.UserID)
	if err != nil {
		return domain.HighlightPublic{}, err
	}
	if owner.SuspendedAt != nil {
		return domain.HighlightPublic{}, repository.ErrNotFound
	}
	return h.Public(), nil
}

// Mine lista os destaques da conta, mais novos primeiro.
func (s *HighlightService) Mine(ctx context.Context, ownerID uuid.UUID) ([]domain.Highlight, error) {
	return s.d.Highlights.ListByOwner(ctx, ownerID)
}

// Update edita o destaque. O tipo não muda. Rascunho e pendente seguem como estão (um
// recusado volta a rascunho); um aprovado ganha a versão em revisão, que vai para a
// aprovação (com o aceite da versão atual das regras) sem tirar a aprovada do ar: a
// resposta é a versão em revisão, e as fotos dela vão pelo ID dela. Encerrado ou tirado do
// ar não edita.
func (s *HighlightService) Update(ctx context.Context, ownerID, id uuid.UUID, in HighlightInput) (domain.Highlight, error) {
	h, err := s.owned(ctx, ownerID, id)
	if err != nil {
		return domain.Highlight{}, err
	}
	if in.Kind != "" && in.Kind != h.Kind {
		return domain.Highlight{}, invalid("kind", "o tipo do destaque não muda depois de criado")
	}
	in, err = normalizeHighlight(in, h.Kind)
	if err != nil {
		return domain.Highlight{}, err
	}
	owner, err := s.publisher(ctx, ownerID)
	if err != nil {
		return domain.Highlight{}, err
	}
	if h.Status.Final() {
		return domain.Highlight{}, ErrHighlightFinal
	}
	now := s.Now()
	if h.Status == domain.HighlightApproved {
		return s.editApproved(ctx, h, owner, in, now)
	}
	from := h.Status
	applyHighlight(&h, in)
	h.UpdatedAt = now
	if from == domain.HighlightRejected {
		h.Status = domain.HighlightDraft
	}
	if err := s.d.Highlights.Update(ctx, h, from); err != nil {
		return domain.Highlight{}, err
	}
	return s.d.Highlights.GetByID(ctx, h.ID)
}

// editApproved grava a edição de um aprovado na versão em revisão (criada agora ou a que
// já existia), que fica aguardando aprovação.
func (s *HighlightService) editApproved(ctx context.Context, h domain.Highlight, owner domain.User, in HighlightInput, now time.Time) (domain.Highlight, error) {
	if !in.AcceptRules {
		return domain.Highlight{}, invalid("accept_rules", acceptRulesMsg)
	}
	rev := h.Revision
	creating := rev == nil
	if creating {
		c := h
		c.ID, c.RevisionOf, c.Revision = uuid.New(), &h.ID, nil
		c.Photos = slices.Clone(h.Photos)
		c.ApprovedAt, c.ApprovedBy, c.LiveFrom, c.LiveUntil, c.EndedAt = nil, nil, nil, nil, nil
		c.RejectionReason, c.CreatedAt = "", now
		rev = &c
	}
	from := rev.Status
	applyHighlight(rev, in)
	rev.NeighborhoodID = *owner.NeighborhoodID
	rev.Status, rev.UpdatedAt, rev.SubmittedAt = domain.HighlightPending, now, &now
	rev.RejectionReason = ""
	rev.RulesAcceptedAt, rev.RulesVersion = &now, ptrTo(HighlightRulesVersion)
	if err := s.checkReady(*rev, now); err != nil {
		return domain.Highlight{}, err
	}
	if creating {
		if err := s.d.Highlights.Create(ctx, *rev); err != nil {
			if errors.Is(err, repository.ErrDuplicate) { // outra requisição criou a revisão no meio
				return domain.Highlight{}, repository.ErrStatusChanged
			}
			return domain.Highlight{}, err
		}
	} else if err := s.d.Highlights.Update(ctx, *rev, from); err != nil {
		return domain.Highlight{}, err
	}
	return s.d.Highlights.GetByID(ctx, rev.ID)
}

const acceptRulesMsg = "Marque que leu e aceita as regras de conteúdo patrocinado"

// Submit envia o rascunho (ou o recusado) para aprovação: pede o aceite das regras (sem
// ele, 400), confere que está completo (foto de fundo, datas que ainda não passaram) e
// grava só a data e a versão do aceite. O bairro é o da conta no momento do pedido.
func (s *HighlightService) Submit(ctx context.Context, ownerID, id uuid.UUID, acceptRules bool) (domain.Highlight, error) {
	h, err := s.owned(ctx, ownerID, id)
	if err != nil {
		return domain.Highlight{}, err
	}
	owner, err := s.publisher(ctx, ownerID)
	if err != nil {
		return domain.Highlight{}, err
	}
	switch h.Status {
	case domain.HighlightDraft, domain.HighlightRejected:
	case domain.HighlightPending:
		return domain.Highlight{}, ErrHighlightSent
	case domain.HighlightApproved:
		return domain.Highlight{}, ErrHighlightNoSend
	default:
		return domain.Highlight{}, ErrHighlightFinal
	}
	if !acceptRules {
		return domain.Highlight{}, invalid("accept_rules", acceptRulesMsg)
	}
	now, from := s.Now(), h.Status
	if err := s.checkReady(h, now); err != nil {
		return domain.Highlight{}, err
	}
	h.NeighborhoodID = *owner.NeighborhoodID
	h.Status, h.SubmittedAt, h.UpdatedAt, h.RejectionReason = domain.HighlightPending, &now, now, ""
	h.RulesAcceptedAt, h.RulesVersion = &now, ptrTo(HighlightRulesVersion)
	if err := s.d.Highlights.Update(ctx, h, from); err != nil {
		return domain.Highlight{}, err
	}
	return s.d.Highlights.GetByID(ctx, h.ID)
}

// checkReady confere o que o envio exige além do formulário: a foto de fundo do banner e
// que o evento ou a divulgação ainda não acabou.
func (s *HighlightService) checkReady(h domain.Highlight, now time.Time) error {
	if h.BannerPhoto == nil || *h.BannerPhoto == "" {
		return invalid("banner_photo", "Envie a foto de fundo do banner")
	}
	if h.Kind == domain.HighlightPromo {
		if !h.EndsAt.After(now) {
			return invalid("ends_at", "O fim da divulgação já passou")
		}
		return nil
	}
	last := h.StartsAt
	if h.EndsAt != nil {
		last = *h.EndsAt
	}
	if !endOfDay(last).After(now) {
		return invalid("starts_at", "A data do evento já passou")
	}
	return nil
}

// endOfDay é o fim do dia (em Brasília) em que t cai: até lá o evento fica no ar.
func endOfDay(t time.Time) time.Time {
	y, m, d := t.In(brasilia).Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, brasilia)
}

// End encerra o destaque de quem pede, a qualquer momento e sem volta. A versão em
// revisão, se houver, é descartada.
func (s *HighlightService) End(ctx context.Context, ownerID, id uuid.UUID) (domain.Highlight, error) {
	h, err := s.owned(ctx, ownerID, id)
	if err != nil {
		return domain.Highlight{}, err
	}
	if h.RevisionOf != nil {
		return domain.Highlight{}, ErrHighlightRevision
	}
	if h.Status.Final() {
		return domain.Highlight{}, ErrHighlightFinal
	}
	if err := s.d.Highlights.End(ctx, h.ID, s.Now()); err != nil {
		if errors.Is(err, repository.ErrStatusChanged) {
			return domain.Highlight{}, ErrHighlightFinal
		}
		return domain.Highlight{}, err
	}
	if h.Revision != nil {
		s.deleteUnshared(ctx, *h.Revision, h)
	}
	return s.d.Highlights.GetByID(ctx, h.ID)
}

// Delete apaga o destaque que nunca foi ao ar (e os arquivos dele). Quem já foi aprovado
// uma vez só se encerra. A versão em revisão pode ser apagada: descarta só ela.
func (s *HighlightService) Delete(ctx context.Context, ownerID, id uuid.UUID) error {
	h, err := s.owned(ctx, ownerID, id)
	if err != nil {
		return err
	}
	if h.WentLive() {
		return ErrHighlightLive
	}
	if err := s.d.Highlights.Delete(ctx, h.ID); err != nil {
		if errors.Is(err, repository.ErrConflict) {
			return ErrHighlightLive
		}
		return err
	}
	if h.RevisionOf != nil {
		parent, err := s.d.Highlights.GetByID(ctx, *h.RevisionOf)
		if err != nil {
			// Sem ler o aprovado não se sabe o que ele usa: nenhum arquivo é apagado.
			log.Printf("apagar revisão do destaque %s: arquivos mantidos, não foi possível ler o aprovado: %v", h.ID, err)
			return nil
		}
		s.deleteUnshared(ctx, h, parent)
		return nil
	}
	s.deleteUnshared(ctx, h, domain.Highlight{})
	return nil
}

// editablePhotos devolve o destaque se as fotos dele podem mudar (e a conta pode anunciar).
func (s *HighlightService) editablePhotos(ctx context.Context, ownerID, id uuid.UUID, publish bool) (domain.Highlight, error) {
	if s.d.Files == nil {
		return domain.Highlight{}, ErrStorageUnavailable
	}
	h, err := s.owned(ctx, ownerID, id)
	if err != nil {
		return domain.Highlight{}, err
	}
	if publish {
		if _, err := s.publisher(ctx, ownerID); err != nil {
			return domain.Highlight{}, err
		}
	}
	switch h.Status {
	case domain.HighlightApproved:
		return domain.Highlight{}, ErrHighlightLiveEdit
	case domain.HighlightEnded, domain.HighlightRemoved:
		return domain.Highlight{}, ErrHighlightFinal
	}
	return h, nil
}

// SetBanner troca a foto de fundo do banner (as mesmas checagens e a mesma limpeza de
// metadados das fotos dos anúncios).
func (s *HighlightService) SetBanner(ctx context.Context, ownerID, id uuid.UUID, photo PhotoUpload) (domain.Highlight, error) {
	h, err := s.editablePhotos(ctx, ownerID, id, true)
	if err != nil {
		return domain.Highlight{}, err
	}
	c, err := checkPhoto(photo)
	if err != nil {
		return domain.Highlight{}, err
	}
	key := fmt.Sprintf("highlights/%s/%s%s", h.ID, uuid.NewString(), photoExt[c.ct])
	if err := s.d.Files.Put(ctx, key, c.body, c.ct); err != nil {
		return domain.Highlight{}, err
	}
	newURL := s.d.Files.PublicURL(key)
	if err := s.d.Highlights.SetBanner(ctx, h.ID, newURL); err != nil {
		s.deleteFile(ctx, h.ID, newURL)
		return domain.Highlight{}, err
	}
	if h.BannerPhoto != nil {
		s.deleteIfUnshared(ctx, h, *h.BannerPhoto)
	}
	return s.d.Highlights.GetByID(ctx, h.ID)
}

// AddPhotos acrescenta fotos ou o cartaz da página do destaque (até MaxPhotos). O lote
// inteiro é conferido antes de enviar qualquer arquivo.
func (s *HighlightService) AddPhotos(ctx context.Context, ownerID, id uuid.UUID, photos []PhotoUpload) (domain.Highlight, error) {
	h, err := s.editablePhotos(ctx, ownerID, id, true)
	if err != nil {
		return domain.Highlight{}, err
	}
	if len(photos) == 0 {
		return domain.Highlight{}, invalid("photos", "envie ao menos uma foto")
	}
	tooMany := invalid("photos", fmt.Sprintf("máximo de %d fotos por destaque", MaxPhotos))
	if len(h.Photos)+len(photos) > MaxPhotos {
		return domain.Highlight{}, tooMany
	}
	var ok []checkedPhoto
	for _, p := range photos {
		c, err := checkPhoto(p)
		if err != nil {
			return domain.Highlight{}, err
		}
		ok = append(ok, c)
	}
	urls := make([]string, 0, len(ok))
	discard := func() {
		for _, u := range urls {
			s.deleteFile(ctx, h.ID, u)
		}
	}
	for _, c := range ok {
		key := fmt.Sprintf("highlights/%s/%s%s", h.ID, uuid.NewString(), photoExt[c.ct])
		if err := s.d.Files.Put(ctx, key, c.body, c.ct); err != nil {
			discard()
			return domain.Highlight{}, err
		}
		urls = append(urls, s.d.Files.PublicURL(key))
	}
	added, err := s.d.Highlights.AppendPhotos(ctx, h.ID, urls, MaxPhotos)
	if err != nil {
		discard()
		return domain.Highlight{}, err
	}
	if !added {
		discard()
		if _, err := s.d.Highlights.GetByID(ctx, h.ID); err != nil {
			return domain.Highlight{}, err
		}
		return domain.Highlight{}, tooMany
	}
	return s.d.Highlights.GetByID(ctx, h.ID)
}

// RemovePhoto tira a foto de índice n da página do destaque. expected, se não vazio, é a
// URL que quem pediu viu nessa posição; se não confere, ErrPhotosChanged.
func (s *HighlightService) RemovePhoto(ctx context.Context, ownerID, id uuid.UUID, n int, expected string) (domain.Highlight, error) {
	h, err := s.editablePhotos(ctx, ownerID, id, false)
	if err != nil {
		return domain.Highlight{}, err
	}
	if n < 0 || n >= len(h.Photos) {
		if expected != "" {
			return domain.Highlight{}, ErrPhotosChanged
		}
		return domain.Highlight{}, invalid("photo", "foto não encontrada")
	}
	url := h.Photos[n]
	if expected != "" && expected != url {
		return domain.Highlight{}, ErrPhotosChanged
	}
	changed, err := s.d.Highlights.RemovePhoto(ctx, h.ID, url)
	if err != nil {
		return domain.Highlight{}, err
	}
	if !changed {
		return domain.Highlight{}, ErrPhotosChanged
	}
	s.deleteIfUnshared(ctx, h, url)
	return s.d.Highlights.GetByID(ctx, h.ID)
}

// deleteFile apaga o arquivo de url se ele é de um destaque no armazenamento. O prefixo é
// o de todos os destaques, não só o de id: depois que a revisão aprovada substitui o
// aprovado, ele passa a usar arquivos que foram enviados com o ID da revisão.
func (s *HighlightService) deleteFile(ctx context.Context, id uuid.UUID, url string) {
	if s.d.Files == nil {
		return
	}
	deleteStoredFile(ctx, s.d.Files, url, "highlights/", "remover foto do destaque "+id.String())
}

// deleteIfUnshared apaga o arquivo de url da linha h, a menos que a outra ponta do par
// aprovado/revisão ainda o use (a revisão nasce com as fotos do aprovado).
func (s *HighlightService) deleteIfUnshared(ctx context.Context, h domain.Highlight, url string) {
	other := h.Revision
	if h.RevisionOf != nil {
		parent, err := s.d.Highlights.GetByID(ctx, *h.RevisionOf)
		if err != nil {
			log.Printf("remover foto do destaque %s: arquivo mantido, não foi possível ler o aprovado: %v", h.ID, err)
			return
		}
		other = &parent
	}
	if other != nil && (other.BannerPhoto != nil && *other.BannerPhoto == url || slices.Contains(other.Photos, url)) {
		return
	}
	s.deleteFile(ctx, h.ID, url)
}

// deleteUnshared apaga os arquivos de gone (já apagado do banco) que other não usa.
func (s *HighlightService) deleteUnshared(ctx context.Context, gone, other domain.Highlight) {
	if s.d.Files == nil {
		return
	}
	urls := slices.Clone(gone.Photos)
	if gone.BannerPhoto != nil {
		urls = append(urls, *gone.BannerPhoto)
	}
	for _, u := range urls {
		if other.BannerPhoto != nil && *other.BannerPhoto == u || slices.Contains(other.Photos, u) {
			continue
		}
		s.deleteFile(ctx, gone.ID, u)
	}
}

// applyHighlight copia o conteúdo editável de in para h.
func applyHighlight(h *domain.Highlight, in HighlightInput) {
	h.Title, h.Summary, h.Location, h.TicketPrice = in.Title, in.Summary, in.Location, in.TicketPrice
	h.Description, h.LinkURL = in.Description, in.LinkURL
	h.StartsAt, h.EndsAt, h.ShowFrom = *in.StartsAt, in.EndsAt, in.ShowFrom
}

// normalizeHighlight confere o formulário do tipo kind e devolve o conteúdo limpo: textos
// sem espaços nas pontas, só o que o tipo usa, datas na ordem certa e link https://. Todo
// campo recusado vai pelo nome no JSON.
func normalizeHighlight(in HighlightInput, kind domain.HighlightKind) (HighlightInput, error) {
	in.Kind = kind
	in.Title, in.Summary, in.Location = strings.TrimSpace(in.Title), strings.TrimSpace(in.Summary), strings.TrimSpace(in.Location)
	in.TicketPrice, in.Description, in.LinkURL = strings.TrimSpace(in.TicketPrice), strings.TrimSpace(in.Description), strings.TrimSpace(in.LinkURL)
	too := func(field, v string, max int, name string) error {
		if utf8.RuneCountInString(v) > max {
			return invalid(field, fmt.Sprintf("%s: no máximo %d caracteres", name, max))
		}
		return nil
	}
	if in.Title == "" {
		return in, invalid("title", "Informe o título")
	}
	for _, c := range []struct {
		field, v, name string
		max            int
	}{
		{"title", in.Title, "Título", maxHighlightTitle}, {"summary", in.Summary, "Texto curto", maxHighlightSummary},
		{"location", in.Location, "Local", maxHighlightLocation}, {"ticket_price", in.TicketPrice, "Preço do ingresso", maxHighlightTicketPrice},
		{"description", in.Description, "Descrição", maxHighlightDescription},
	} {
		if err := too(c.field, c.v, c.max, c.name); err != nil {
			return in, err
		}
	}
	if err := checkHighlightLink(in.LinkURL); err != nil {
		return in, err
	}
	if in.StartsAt == nil || in.StartsAt.IsZero() {
		if kind == domain.HighlightEvent {
			return in, invalid("starts_at", "Informe a data e a hora de início do evento")
		}
		return in, invalid("starts_at", "Informe o início da divulgação")
	}
	switch kind {
	case domain.HighlightEvent:
		if in.Location == "" {
			return in, invalid("location", "Informe o local do evento")
		}
		if in.EndsAt != nil && in.EndsAt.Before(*in.StartsAt) {
			return in, invalid("ends_at", "O fim do evento não pode ser antes do início")
		}
		if in.ShowFrom != nil && in.ShowFrom.After(*in.StartsAt) {
			return in, invalid("show_from", "A data para começar a mostrar não pode ser depois do evento")
		}
		in.Summary = ""
	case domain.HighlightPromo:
		if in.Summary == "" {
			return in, invalid("summary", "Informe o texto curto da divulgação")
		}
		if in.EndsAt == nil || in.EndsAt.IsZero() {
			return in, invalid("ends_at", "Informe o fim da divulgação")
		}
		if !in.EndsAt.After(*in.StartsAt) {
			return in, invalid("ends_at", "O fim da divulgação precisa ser depois do início")
		}
		in.Location, in.TicketPrice, in.ShowFrom = "", "", nil
	}
	return in, nil
}

// checkHighlightLink aceita só link que começa literalmente com https:// (em minúsculas,
// como a CHECK do banco) e tem endereço (o dono confere o destino ao aprovar).
func checkHighlightLink(raw string) error {
	const msg = "O link precisa começar com https://"
	if raw == "" {
		return invalid("link_url", "Informe o link do destaque")
	}
	if !strings.HasPrefix(raw, "https://") || strings.ContainsAny(raw, " \t\r\n") {
		return invalid("link_url", msg)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return invalid("link_url", msg)
	}
	if utf8.RuneCountInString(raw) > maxHighlightLink {
		return invalid("link_url", fmt.Sprintf("O link pode ter no máximo %d caracteres", maxHighlightLink))
	}
	return nil
}

func ptrTo[T any](v T) *T { return &v }

// CarouselMax é o máximo de banners no carrossel da home.
const CarouselMax = 5

// Carousel devolve os banners do carrossel da home, sorteados a cada chamada, no máximo
// CarouselMax. Com conta (viewer), só os destaques do bairro da conta e dos vizinhos diretos
// (fronteira não é transitiva), com o bairro lido do banco, nunca do cliente. Sem conta, ou
// se a conta não existe mais ou não tem bairro, sorteia entre todos os no ar. Destaque de
// dono suspenso nunca entra.
func (s *HighlightService) Carousel(ctx context.Context, viewer *uuid.UUID) ([]domain.HighlightBanner, error) {
	var hoods []uuid.UUID
	if viewer != nil {
		u, err := s.d.Users.GetByID(ctx, *viewer)
		if err != nil && !errors.Is(err, repository.ErrNotFound) {
			return nil, err
		}
		if err == nil && u.NeighborhoodID != nil {
			hoods = []uuid.UUID{*u.NeighborhoodID}
			if s.d.Borders != nil {
				neighbors, err := s.d.Borders.Neighbors(ctx, *u.NeighborhoodID)
				if err != nil {
					return nil, err
				}
				hoods = append(hoods, neighbors...)
			}
		}
	}
	live, err := s.d.Highlights.ListLive(ctx, s.Now(), hoods, CarouselMax)
	if err != nil {
		return nil, err
	}
	rand.Shuffle(len(live), func(i, j int) { live[i], live[j] = live[j], live[i] })
	if len(live) > CarouselMax {
		live = live[:CarouselMax]
	}
	out := make([]domain.HighlightBanner, 0, len(live))
	for _, h := range live {
		out = append(out, h.Banner())
	}
	return out, nil
}
