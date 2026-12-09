package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
)

const (
	ListingTTL = 30 * 24 * time.Hour
	PageSize   = 20
	MaxPhotos  = 6

	// DefaultFeedFillMin é o N do complemento quando ListingDeps.FeedFillMin não vem:
	// com menos de N anúncios no bairro, "meu bairro" completa com os vizinhos.
	DefaultFeedFillMin = 8

	MaxPhotoBytes = 2 << 20 // o frontend comprime para < 1 MB; 2 MB dá margem
)

var photoExt = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}

// ListingDeps usa struct para que dependências novas (Tasks 7 e 9) não mudem a assinatura do construtor.
type ListingDeps struct {
	Listings ListingStore
	Users    UserStore
	Files    FileStore // Task 7
	Notifier Notifier  // Task 9
	AppURL   string    // Task 9: link de renovação no e-mail
	// Borders dá os vizinhos de cada bairro para os alcances do feed. nil = nenhum bairro
	// tem fronteira.
	Borders BorderStore
	// Links, se informado, tem os links vencidos apagados a cada ciclo da rotina horária.
	Links LinkCleaner
	// Highlights, se informado, tem os destaques com período vencido encerrados a cada
	// ciclo da rotina horária; a falha só vai para o log, como a dos links.
	Highlights HighlightExpirer
	// FeedFillMin é o N do complemento de "meu bairro" (FEED_FILL_MIN); 0 = DefaultFeedFillMin.
	FeedFillMin int
	// ContactViews limita quantos contatos de outras pessoas cada conta abre no detalhe
	// (RATE_CONTACT_VIEWS_PER_USER anúncios diferentes por ratelimit.ContactViewWindow, 30 min). nil = sem limite (seed e testes).
	ContactViews ContactViewLimiter
}

type ListingService struct {
	d   ListingDeps
	Now func() time.Time
}

func NewListingService(d ListingDeps) *ListingService {
	return &ListingService{d: d, Now: time.Now}
}

type ListingInput struct {
	Title       string                 `json:"title"`
	Description string                 `json:"description"`
	Price       *float64               `json:"price"`
	Category    domain.ListingCategory `json:"category"`
	// Period é o período do preço, obrigatório no aluguel e descartado nos outros tipos.
	Period *domain.PricePeriod `json:"period"`
	// Purpose e PropertyType são obrigatórios em Imóveis e descartados nas outras categorias.
	Purpose           *domain.ListingPurpose   `json:"purpose"`
	PropertyType      *domain.PropertyType     `json:"property_type"`
	ContactPhone      *string                  `json:"contact_phone"`
	ContactWhatsApp   *string                  `json:"contact_whatsapp"`
	ContactVisibility domain.ContactVisibility `json:"contact_visibility"`
}

type ListingPage struct {
	Items   []domain.Listing `json:"items"`
	HasMore bool             `json:"has_more"`
	// PageSize vai na resposta para o cliente calcular páginas sem duplicar a constante.
	PageSize int `json:"page_size"`
}

// FeedScope é o alcance do feed, sempre relativo ao bairro de quem está logado.
type FeedScope string

const (
	ScopeNeighborhood FeedScope = "bairro"   // só o bairro de quem vê
	ScopeNeighbors    FeedScope = "vizinhos" // o bairro e os que fazem fronteira com ele
	ScopeAll          FeedScope = "todos"    // todos os ativos (o padrão, e o de quem não entrou)
)

// LoginForScope é a recusa de "meu bairro" e "bairros vizinhos" para quem não entrou: sem
// conta, não há bairro de referência.
const LoginForScope = "Entre na sua conta para ver os anúncios do seu bairro"

// FeedPage é a página do feed. CompletedWithNeighbors diz que "meu bairro" tinha menos de
// N anúncios e a lista foi completada com os dos vizinhos; vale igual em todas as páginas
// da mesma consulta.
type FeedPage struct {
	ListingPage
	CompletedWithNeighbors bool `json:"completed_with_neighbors"`
}

func (s *ListingService) Create(ctx context.Context, ownerID uuid.UUID, in ListingInput) (domain.Listing, error) {
	in, err := normalizeListing(in)
	if err != nil {
		return domain.Listing{}, err
	}
	owner, err := s.publisher(ctx, ownerID)
	if err != nil {
		return domain.Listing{}, err
	}
	now := s.Now()
	l := domain.Listing{
		ID: uuid.New(), UserID: ownerID, NeighborhoodID: owner.NeighborhoodID,
		Title: in.Title, Description: in.Description, Price: in.Price, Category: in.Category, Period: in.Period,
		Purpose: in.Purpose, PropertyType: in.PropertyType,
		Photos:       []string{},
		ContactPhone: in.ContactPhone, ContactWhatsApp: in.ContactWhatsApp, ContactVisibility: in.ContactVisibility,
		Status: domain.ListingActive, ExpiresAt: now.Add(ListingTTL), CreatedAt: now,
	}
	if err := s.d.Listings.Create(ctx, l); err != nil {
		return domain.Listing{}, err
	}
	return s.d.Listings.GetByID(ctx, l.ID) // relê para trazer o nome do bairro
}

// publisher devolve o usuário se ele tem cadastro completo e, se não tiver, a recusa do
// primeiro item que falta. Vale para criar e para tudo que mantém um anúncio no ar
// (editar, renovar, reativar, enviar fotos); pausar, marcar como vendido, remover foto e
// apagar continuam liberados, para quem perdeu a permissão encerrar o que já tem.
func (s *ListingService) publisher(ctx context.Context, userID uuid.UUID) (domain.User, error) {
	u, err := s.d.Users.GetByID(ctx, userID)
	if err != nil {
		return domain.User{}, err
	}
	if msg := publishRefusalFor(u); msg != "" {
		return domain.User{}, &PublishNotAllowedError{Message: msg}
	}
	return u, nil
}

// viewerState é o que decide o contato que alguém vê: o bairro dele e se o e-mail foi
// confirmado.
type viewerState struct {
	neighborhoodID *uuid.UUID
	confirmed      bool
}

// viewerFor resolve a situação de quem está vendo os itens; visitante sem conta não tem
// bairro nem e-mail confirmado. Lê do banco (nunca do token), para refletir na hora
// mudanças de bairro e a confirmação do e-mail, mas só quando algum item depende dela:
// um anúncio de outra pessoa. Devolve também o viewer a usar no redactContact: nil
// quando o usuário do token não existe mais, que vê como visitante sem conta (confirmar
// o e-mail não resolveria nada para ele).
func (s *ListingService) viewerFor(ctx context.Context, viewer *uuid.UUID, items []domain.Listing) (viewerState, *uuid.UUID, error) {
	unknown := viewerState{}
	if viewer == nil || !slices.ContainsFunc(items, func(l domain.Listing) bool {
		return l.UserID != *viewer
	}) {
		return unknown, viewer, nil // nenhum item consulta a situação
	}
	u, err := s.d.Users.GetByID(ctx, *viewer)
	if errors.Is(err, repository.ErrNotFound) {
		return unknown, nil, nil // token de usuário que não existe mais
	}
	if err != nil {
		return viewerState{}, nil, err
	}
	return viewerState{neighborhoodID: u.NeighborhoodID, confirmed: u.EmailConfirmedAt != nil}, viewer, nil
}

// Feed devolve anúncios ativos do alcance pedido, do mais novo para o mais antigo,
// PageSize por página. Alcance vazio é "todos". Em "meu bairro", com menos de N anúncios
// no bairro (já com a categoria) e algum vizinho, a lista traz os do bairro e depois os
// dos vizinhos, numa ordem só, para a paginação não repetir anúncios. query é a busca:
// todas as palavras precisam aparecer no título ou na descrição; vazia = sem busca.
func (s *ListingService) Feed(ctx context.Context, scope FeedScope, category domain.ListingCategory, query string, page int, viewer *uuid.UUID) (FeedPage, error) {
	return s.FeedFiltered(ctx, scope, category, "", "", query, page, viewer)
}

// FeedFiltered é o Feed com os filtros de Imóveis. purpose e propertyType só combinam com
// anúncios de Imóveis (os outros não têm os campos); vazio = sem filtro. A categoria
// Venda ou Aluguel nunca traz imóveis, porque Imóveis é uma categoria própria.
func (s *ListingService) FeedFiltered(ctx context.Context, scope FeedScope, category domain.ListingCategory, purpose domain.ListingPurpose, propertyType domain.PropertyType, query string, page int, viewer *uuid.UUID) (FeedPage, error) {
	if category != "" && !category.Valid() {
		return FeedPage{}, invalid("category", "categoria inválida")
	}
	if purpose != "" && !purpose.Valid() {
		return FeedPage{}, invalid("purpose", "finalidade inválida")
	}
	if propertyType != "" && !propertyType.Valid() {
		return FeedPage{}, invalid("property_type", "tipo de imóvel inválido")
	}
	words, err := searchWords(query)
	if err != nil {
		return FeedPage{}, err
	}
	f := repository.ListingFilter{Status: domain.ListingActive, Category: category, Purpose: purpose, PropertyType: propertyType, Words: words, HideSuspendedOwners: true}
	completed := false
	var me *domain.User // quem vê, já lido do banco pelo alcance
	switch scope {
	case "", ScopeAll:
	case ScopeNeighborhood, ScopeNeighbors:
		if f, completed, me, err = s.scopeFilter(ctx, f, scope, viewer); err != nil {
			return FeedPage{}, err
		}
	default:
		return FeedPage{}, invalid("scope", "alcance inválido")
	}
	res, err := s.page(ctx, f, page)
	if err != nil {
		return FeedPage{}, err
	}
	var state viewerState
	if me != nil {
		// O alcance já leu o usuário neste pedido: não precisa ler de novo para o contato.
		state = viewerState{neighborhoodID: me.NeighborhoodID, confirmed: me.EmailConfirmedAt != nil}
	} else if state, viewer, err = s.viewerFor(ctx, viewer, res.Items); err != nil {
		return FeedPage{}, err
	}
	for i := range res.Items {
		redactContact(&res.Items[i], viewer, state)
		// O feed nunca traz telefone nem WhatsApp, para ninguém (nem para o dono): o contato
		// só sai no detalhe, para não dar para coletar todos os contatos de uma vez. O motivo
		// calculado por redactContact fica, e o resto do item não muda.
		res.Items[i].ContactPhone, res.Items[i].ContactWhatsApp = nil, nil
	}
	return FeedPage{ListingPage: res, CompletedWithNeighbors: completed}, nil
}

// Limites da busca do feed, em caracteres, contados sem os espaços das pontas.
const (
	SearchMinLen = 2
	SearchMaxLen = 100
)

// searchWords separa a busca em palavras. Vazia ou só espaços = sem busca (nil); fora de
// SearchMinLen..SearchMaxLen caracteres é inválida, assim como bytes que não são UTF-8 ou o
// byte nulo, que o Postgres recusaria (viraria 500 em vez de 400).
func searchWords(query string) ([]string, error) {
	if !utf8.ValidString(query) || strings.ContainsRune(query, 0) {
		return nil, invalid("q", "A busca tem caracteres inválidos")
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	if n := utf8.RuneCountInString(query); n < SearchMinLen || n > SearchMaxLen {
		return nil, invalid("q", fmt.Sprintf("A busca precisa ter de %d a %d caracteres", SearchMinLen, SearchMaxLen))
	}
	// Palavra repetida não muda o resultado: entra uma vez só no SQL.
	var words []string
	for _, w := range strings.Fields(query) {
		if !slices.ContainsFunc(words, func(seen string) bool { return strings.EqualFold(seen, w) }) {
			words = append(words, w)
		}
	}
	return words, nil
}

// scopeFilter restringe f ao bairro de quem vê (lido do banco, nunca do cliente) e, conforme
// o alcance, aos vizinhos. Diz também se "meu bairro" foi completado com os vizinhos e
// devolve o usuário lido, para o Feed não consultá-lo de novo.
func (s *ListingService) scopeFilter(ctx context.Context, f repository.ListingFilter, scope FeedScope, viewer *uuid.UUID) (repository.ListingFilter, bool, *domain.User, error) {
	if viewer == nil {
		return f, false, nil, invalid("scope", LoginForScope)
	}
	u, err := s.d.Users.GetByID(ctx, *viewer)
	if errors.Is(err, repository.ErrNotFound) {
		return f, false, nil, invalid("scope", LoginForScope) // token de usuário que não existe mais
	}
	if err != nil {
		return f, false, nil, err
	}
	if u.NeighborhoodID == nil {
		return f, false, nil, invalid("scope", "Seu cadastro não tem bairro; veja todos os anúncios")
	}
	hood := *u.NeighborhoodID
	var neighbors []uuid.UUID
	if s.d.Borders != nil {
		if neighbors, err = s.d.Borders.Neighbors(ctx, hood); err != nil {
			return f, false, nil, err
		}
	}
	f.NeighborhoodIDs = []uuid.UUID{hood}
	if len(neighbors) == 0 {
		return f, false, &u, nil // sem fronteira, "bairros vizinhos" é o próprio bairro
	}
	if scope == ScopeNeighborhood {
		fillMin := s.d.FeedFillMin
		if fillMin <= 0 {
			fillMin = DefaultFeedFillMin
		}
		own := f
		own.Limit = fillMin // basta saber se chega a N
		items, err := s.d.Listings.List(ctx, own)
		if err != nil {
			return f, false, nil, err
		}
		if len(items) >= fillMin {
			return f, false, &u, nil
		}
		// Só completa se os vizinhos têm algum anúncio (com a categoria); sem isso a lista
		// seria a do bairro e a resposta diria que completou sem ter completado.
		theirs := f
		theirs.NeighborhoodIDs, theirs.Limit = neighbors, 1
		if items, err = s.d.Listings.List(ctx, theirs); err != nil {
			return f, false, nil, err
		}
		if len(items) == 0 {
			return f, false, &u, nil
		}
		f.NeighborhoodFirst = &hood
	}
	f.NeighborhoodIDs = append(f.NeighborhoodIDs, neighbors...)
	return f, scope == ScopeNeighborhood, &u, nil
}

// page busca a página `page` (1-based) de PageSize itens que casam com o filtro.
func (s *ListingService) page(ctx context.Context, f repository.ListingFilter, page int) (ListingPage, error) {
	f.Limit, f.Offset = pageWindow(page)
	items, err := s.d.Listings.List(ctx, f)
	if err != nil {
		return ListingPage{}, err
	}
	items, hasMore := trimPage(items)
	return ListingPage{Items: items, HasMore: hasMore, PageSize: PageSize}, nil
}

// Get devolve o anúncio. Anúncio não ativo só é visível para o dono; o de conta suspensa
// não é visível para ninguém (o dono suspenso nem entra), e volta ao reativar.
func (s *ListingService) Get(ctx context.Context, id uuid.UUID, viewer *uuid.UUID) (domain.Listing, error) {
	l, err := s.d.Listings.GetByID(ctx, id)
	if err != nil {
		return domain.Listing{}, err
	}
	if l.OwnerSuspended {
		return domain.Listing{}, repository.ErrNotFound
	}
	isOwner := viewer != nil && *viewer == l.UserID
	if l.Status != domain.ListingActive && !isOwner {
		return domain.Listing{}, repository.ErrNotFound
	}
	// Lido antes do limite de contatos: se esta leitura falhar, nenhuma vaga da cota é gasta.
	seller, err := s.d.Listings.SellerOf(ctx, l.UserID)
	if err != nil {
		return domain.Listing{}, err
	}
	l.Owner = &seller
	state, viewer, err := s.viewerFor(ctx, viewer, []domain.Listing{l})
	if err != nil {
		return domain.Listing{}, err
	}
	redactContact(&l, viewer, state)
	// Só conta o anúncio cujo contato de outra pessoa é entregue; os que já saem ocultos e
	// os do dono não gastam a cota, e reabrir um já liberado na janela nunca é recusado.
	if s.d.ContactViews != nil && viewer != nil && !isOwner && l.ContactHiddenReason == "" &&
		(l.ContactPhone != nil || l.ContactWhatsApp != nil) {
		if !s.d.ContactViews.Allow(viewer.String(), id.String()) {
			l.ContactPhone, l.ContactWhatsApp = nil, nil
			l.ContactHiddenReason = domain.HiddenContactLimit
		}
	}
	return l, nil
}

// Mine devolve os anúncios do dono, paginados como o feed. Status vazio = todos os status;
// senão, só os daquela situação.
func (s *ListingService) Mine(ctx context.Context, ownerID uuid.UUID, status domain.ListingStatus, page int) (ListingPage, error) {
	if status != "" && !status.Valid() {
		return ListingPage{}, invalid("status", "situação inválida")
	}
	return s.page(ctx, repository.ListingFilter{UserID: &ownerID, Status: status}, page)
}

func (s *ListingService) Renew(ctx context.Context, ownerID, id uuid.UUID) (domain.Listing, error) {
	l, err := s.owned(ctx, ownerID, id)
	if err != nil {
		return domain.Listing{}, err
	}
	if l.Status == domain.ListingSold {
		return domain.Listing{}, invalid("status", "anúncio vendido não pode ser renovado")
	}
	if _, err := s.publisher(ctx, ownerID); err != nil {
		return domain.Listing{}, err
	}
	from := l.Status
	l.Status = domain.ListingActive
	l.ExpiresAt = s.Now().Add(ListingTTL)
	l.ExpiryNotifiedAt = nil
	return s.saveStatus(ctx, l, from)
}

// SetStatus aplica as transições permitidas ao dono:
// active→paused, paused→active, (active|paused|expired)→sold. Expirar é papel do job.
// Reativar um anúncio que venceu enquanto estava pausado vale como renovação.
func (s *ListingService) SetStatus(ctx context.Context, ownerID, id uuid.UUID, status domain.ListingStatus) (domain.Listing, error) {
	l, err := s.owned(ctx, ownerID, id)
	if err != nil {
		return domain.Listing{}, err
	}
	ok := false
	switch status {
	case domain.ListingPaused:
		ok = l.Status == domain.ListingActive
	case domain.ListingActive:
		ok = l.Status == domain.ListingPaused
	case domain.ListingSold:
		ok = l.Status != domain.ListingSold
	}
	if !ok {
		return domain.Listing{}, invalid("status", "mudança de status não permitida")
	}
	if status == domain.ListingActive {
		if _, err := s.publisher(ctx, ownerID); err != nil {
			return domain.Listing{}, err
		}
	}
	from := l.Status
	l.Status = status
	if status == domain.ListingActive && !s.Now().Before(l.ExpiresAt) {
		l.ExpiresAt = s.Now().Add(ListingTTL)
		l.ExpiryNotifiedAt = nil
	}
	return s.saveStatus(ctx, l, from)
}

// saveStatus grava só status e prazo de l (uma edição ou foto removida no meio não é
// desfeita) e devolve o anúncio relido. from é o status lido antes da mudança: se outra
// requisição o mudou no meio (ex.: vendido em outra aba), nada é gravado.
func (s *ListingService) saveStatus(ctx context.Context, l domain.Listing, from domain.ListingStatus) (domain.Listing, error) {
	if err := s.d.Listings.UpdateStatus(ctx, l, from); err != nil {
		return domain.Listing{}, err
	}
	return s.d.Listings.GetByID(ctx, l.ID)
}

type PhotoUpload struct {
	Body io.Reader
	Size int64
}

// AddPhotos valida o lote inteiro antes de enviar qualquer arquivo, para não deixar
// o anúncio com metade das fotos.
func (s *ListingService) AddPhotos(ctx context.Context, ownerID, id uuid.UUID, photos []PhotoUpload) (domain.Listing, error) {
	if s.d.Files == nil {
		return domain.Listing{}, ErrStorageUnavailable
	}
	l, err := s.owned(ctx, ownerID, id)
	if err != nil {
		return domain.Listing{}, err
	}
	if len(photos) == 0 {
		return domain.Listing{}, invalid("photos", "envie ao menos uma foto")
	}
	if _, err := s.publisher(ctx, ownerID); err != nil {
		return domain.Listing{}, err
	}
	if len(l.Photos)+len(photos) > MaxPhotos {
		return domain.Listing{}, invalid("photos", fmt.Sprintf("máximo de %d fotos por anúncio", MaxPhotos))
	}

	var ok []checkedPhoto
	for _, p := range photos {
		c, err := checkPhoto(p)
		if err != nil {
			return domain.Listing{}, err
		}
		ok = append(ok, c)
	}

	urls := make([]string, 0, len(ok))
	// discard apaga os arquivos deste envio quando eles não entram no anúncio.
	discard := func() {
		for _, u := range urls {
			s.deleteFile(ctx, l.ID, u)
		}
	}
	for _, c := range ok {
		key := fmt.Sprintf("listings/%s/%s%s", l.ID, uuid.NewString(), photoExt[c.ct])
		if err := s.d.Files.Put(ctx, key, c.body, c.ct); err != nil {
			discard()
			return domain.Listing{}, err
		}
		urls = append(urls, s.d.Files.PublicURL(key))
	}
	// Acrescenta às fotos atuais, não à lista lida: uma remoção no meio não é desfeita.
	// O limite é conferido de novo na gravação, contra outro envio ao mesmo tempo.
	added, err := s.d.Listings.AppendPhotos(ctx, l.ID, urls, MaxPhotos)
	if err != nil {
		discard()
		return domain.Listing{}, err
	}
	if !added {
		discard()
		// O anúncio apagado no meio do envio é 404, não o limite de fotos.
		if _, err := s.d.Listings.GetByID(ctx, l.ID); err != nil {
			return domain.Listing{}, err
		}
		return domain.Listing{}, invalid("photos", fmt.Sprintf("máximo de %d fotos por anúncio", MaxPhotos))
	}
	return s.d.Listings.GetByID(ctx, l.ID)
}

// checkedPhoto é uma foto validada, já sem metadados, pronta para o armazenamento.
type checkedPhoto struct {
	body io.Reader
	ct   string
}

// checkPhoto confere tamanho e formato pelo conteúdo e tira os metadados (EXIF, GPS, XMP,
// comentários): só esses bytes vão para o storage.
func checkPhoto(p PhotoUpload) (checkedPhoto, error) {
	const unsupported = "formato de foto não suportado (use JPEG, PNG ou WebP)"
	if p.Size > MaxPhotoBytes {
		return checkedPhoto{}, invalid("photos", "cada foto deve ter no máximo 2 MB")
	}
	body, ct, err := sniff(p.Body)
	if err != nil {
		return checkedPhoto{}, err
	}
	if _, known := photoExt[ct]; !known {
		return checkedPhoto{}, invalid("photos", unsupported)
	}
	raw, err := io.ReadAll(io.LimitReader(body, MaxPhotoBytes+1))
	if err != nil {
		return checkedPhoto{}, err
	}
	if len(raw) > MaxPhotoBytes {
		return checkedPhoto{}, invalid("photos", "cada foto deve ter no máximo 2 MB")
	}
	clean, err := stripPhotoMetadata(ct, raw)
	if err != nil {
		return checkedPhoto{}, invalid("photos", unsupported)
	}
	return checkedPhoto{bytes.NewReader(clean), ct}, nil
}

// ReplacePhoto troca a foto de índice n por photo, na mesma posição (o ajuste de uma foto
// já publicada). Exige cadastro completo, como adicionar foto. expected, se não vazio, é a
// URL que quem pediu viu nessa posição; se não confere, ErrPhotosChanged e nada muda.
//
// O arquivo novo é gravado antes; a troca no anúncio é atômica e só quem trocou apaga o
// arquivo antigo. Se a troca não acontece (erro ou a foto saiu no meio), o arquivo novo
// é apagado e o anúncio fica como estava.
func (s *ListingService) ReplacePhoto(ctx context.Context, ownerID, id uuid.UUID, n int, expected string, photo PhotoUpload) (domain.Listing, error) {
	if s.d.Files == nil {
		return domain.Listing{}, ErrStorageUnavailable
	}
	l, err := s.owned(ctx, ownerID, id)
	if err != nil {
		return domain.Listing{}, err
	}
	if n < 0 || n >= len(l.Photos) {
		if expected != "" && n >= 0 {
			return domain.Listing{}, ErrPhotosChanged
		}
		return domain.Listing{}, invalid("photo", "foto não encontrada")
	}
	old := l.Photos[n]
	if expected != "" && expected != old {
		return domain.Listing{}, ErrPhotosChanged
	}
	if _, err := s.publisher(ctx, ownerID); err != nil {
		return domain.Listing{}, err
	}
	c, err := checkPhoto(photo)
	if err != nil {
		return domain.Listing{}, err
	}
	key := fmt.Sprintf("listings/%s/%s%s", l.ID, uuid.NewString(), photoExt[c.ct])
	if err := s.d.Files.Put(ctx, key, c.body, c.ct); err != nil {
		return domain.Listing{}, err
	}
	url := s.d.Files.PublicURL(key)
	replaced, err := s.d.Listings.ReplacePhoto(ctx, l.ID, old, url)
	if err != nil || !replaced {
		s.deleteFile(ctx, l.ID, url)
		if err != nil {
			return domain.Listing{}, err
		}
		// O anúncio apagado no meio é 404; a foto que saiu no meio, 409.
		if _, err := s.d.Listings.GetByID(ctx, l.ID); err != nil {
			return domain.Listing{}, err
		}
		return domain.Listing{}, ErrPhotosChanged
	}
	s.deleteFile(ctx, l.ID, old)
	return s.d.Listings.GetByID(ctx, l.ID)
}

// Update troca os campos editáveis do anúncio (os mesmos da criação, com as mesmas
// validações; sem contact_visibility, mantém a salva). Exige cadastro completo, como publicar. Não muda status, prazo, aviso de
// expiração, bairro nem fotos, e vale para anúncio em qualquer status.
func (s *ListingService) Update(ctx context.Context, ownerID, id uuid.UUID, in ListingInput) (domain.Listing, error) {
	l, err := s.owned(ctx, ownerID, id)
	if err != nil {
		return domain.Listing{}, err
	}
	if in.ContactVisibility == "" {
		in.ContactVisibility = l.ContactVisibility // sem o campo, mantém a visibilidade salva
	}
	in, err = normalizeListing(in)
	if err != nil {
		return domain.Listing{}, err
	}
	if _, err := s.publisher(ctx, ownerID); err != nil {
		return domain.Listing{}, err
	}
	l.Title, l.Description, l.Price, l.Category, l.Period = in.Title, in.Description, in.Price, in.Category, in.Period
	l.Purpose, l.PropertyType = in.Purpose, in.PropertyType
	l.ContactPhone, l.ContactWhatsApp, l.ContactVisibility = in.ContactPhone, in.ContactWhatsApp, in.ContactVisibility
	// Só os campos editáveis: uma pausa, expiração ou foto removida no meio não é desfeita.
	if err := s.d.Listings.UpdateDetails(ctx, l); err != nil {
		return domain.Listing{}, err
	}
	return s.d.Listings.GetByID(ctx, l.ID)
}

// MoveToMyNeighborhood liga o anúncio ao bairro atual do dono (regra 6.6): o único destino
// possível, lido do banco pela loja. O pedido não leva bairro nenhum. Exige cadastro
// completo, como editar, e vale em qualquer status; não muda status, prazo nem fotos. Já
// no bairro do dono, devolve o anúncio como está.
func (s *ListingService) MoveToMyNeighborhood(ctx context.Context, ownerID, id uuid.UUID) (domain.Listing, error) {
	if _, err := s.owned(ctx, ownerID, id); err != nil {
		return domain.Listing{}, err
	}
	if _, err := s.publisher(ctx, ownerID); err != nil {
		return domain.Listing{}, err
	}
	if err := s.d.Listings.MoveToOwnerNeighborhood(ctx, id); err != nil {
		return domain.Listing{}, err
	}
	return s.d.Listings.GetByID(ctx, id)
}

// RemovePhoto tira do anúncio a foto de índice n (0-based, a ordem de Photos) e apaga o
// arquivo. Não exige cadastro completo, como pausar ou apagar. expected, se não vazio, é
// a URL que quem pediu viu nessa posição; se não confere, ErrPhotosChanged e nada muda.
//
// A foto sai do anúncio numa operação atômica antes de o arquivo ser apagado, e só quem
// de fato a tirou apaga o arquivo: se o armazenamento falhar, fica um arquivo órfão
// (registrado no log), nunca um anúncio apontando para uma foto que não existe. Se outra
// requisição já tirou a foto, devolve o anúncio atual sem erro. Só são apagados arquivos
// do próprio anúncio no armazenamento; outra URL só sai da lista.
func (s *ListingService) RemovePhoto(ctx context.Context, ownerID, id uuid.UUID, n int, expected string) (domain.Listing, error) {
	if s.d.Files == nil {
		return domain.Listing{}, ErrStorageUnavailable
	}
	l, err := s.owned(ctx, ownerID, id)
	if err != nil {
		return domain.Listing{}, err
	}
	if n < 0 || n >= len(l.Photos) {
		if expected != "" && n >= 0 {
			// A tela ainda mostra uma foto que já saiu do fim da lista.
			return domain.Listing{}, ErrPhotosChanged
		}
		return domain.Listing{}, invalid("photo", "foto não encontrada")
	}
	url := l.Photos[n]
	if expected != "" && expected != url {
		return domain.Listing{}, ErrPhotosChanged
	}
	changed, err := s.d.Listings.RemovePhoto(ctx, l.ID, url)
	if err != nil {
		return domain.Listing{}, err
	}
	if changed {
		s.deleteFile(ctx, l.ID, url)
	}
	return s.d.Listings.GetByID(ctx, l.ID)
}

// deleteFile apaga o arquivo da foto url se ele é do anúncio no armazenamento.
func (s *ListingService) deleteFile(ctx context.Context, listingID uuid.UUID, url string) {
	deleteStoredFile(ctx, s.d.Files, url, fmt.Sprintf("listings/%s/", listingID), "remover foto do anúncio "+listingID.String())
}

// deleteStoredFile apaga o arquivo de url no armazenamento se a chave começa com prefix
// (só arquivos de anúncio, nunca outro). Sem o cancelamento da requisição: o dado já saiu
// do banco, e quem fechou a tela no meio não pode deixar o arquivo para trás. Uma falha
// só vai para o log, com what dizendo de onde veio: um arquivo órfão é o mal menor.
func deleteStoredFile(ctx context.Context, files FileStore, url, prefix, what string) {
	key, ok := files.KeyOf(url)
	if !ok || !strings.HasPrefix(key, prefix) {
		return
	}
	if err := files.Delete(context.WithoutCancel(ctx), key); err != nil {
		log.Printf("%s: arquivo %s ficou no armazenamento: %v", what, key, err)
	}
}

// Delete apaga o anúncio e, depois, os arquivos das fotos dele (falha de armazenamento só
// vai para o log, como em RemovePhoto: o anúncio já saiu). Sem armazenamento configurado
// não há arquivos para apagar.
func (s *ListingService) Delete(ctx context.Context, ownerID, id uuid.UUID) error {
	l, err := s.owned(ctx, ownerID, id)
	if err != nil {
		return err
	}
	if err := s.d.Listings.Delete(ctx, id); err != nil {
		return err
	}
	s.deletePhotoFiles(ctx, l)
	return nil
}

// deletePhotoFiles apaga os arquivos de todas as fotos de um anúncio já removido.
func (s *ListingService) deletePhotoFiles(ctx context.Context, l domain.Listing) {
	if s.d.Files == nil {
		return
	}
	for _, url := range l.Photos {
		s.deleteFile(ctx, l.ID, url)
	}
}

func (s *ListingService) owned(ctx context.Context, ownerID, id uuid.UUID) (domain.Listing, error) {
	l, err := s.d.Listings.GetByID(ctx, id)
	if err != nil {
		return domain.Listing{}, err
	}
	if l.UserID != ownerID {
		return domain.Listing{}, ErrForbidden
	}
	return l, nil
}

// redactContact aplica contact_visibility e registra o motivo quando oculta o contato.
// O dono nunca é redigido. Visitante nunca vê contato. registered exige conta com e-mail
// confirmado; neighborhood_only exige, além disso, morar no bairro do anúncio. O motivo
// é email_unconfirmed só quando confirmar o e-mail bastaria. Visibilidade desconhecida
// oculta o contato.
func redactContact(l *domain.Listing, viewer *uuid.UUID, v viewerState) {
	if viewer != nil && *viewer == l.UserID {
		return
	}
	sameNeighborhood := l.NeighborhoodID != nil && v.neighborhoodID != nil && *l.NeighborhoodID == *v.neighborhoodID
	var reason domain.ContactHiddenReason
	switch {
	case viewer == nil:
		reason = domain.HiddenLoginRequired
	case l.ContactVisibility == domain.ContactRegistered:
		if !v.confirmed {
			reason = domain.HiddenEmailUnconfirmed
		}
	case l.ContactVisibility == domain.ContactNeighborhoodOnly && sameNeighborhood:
		if !v.confirmed {
			reason = domain.HiddenEmailUnconfirmed
		}
	default:
		// Outro bairro, ou visibilidade desconhecida (não deveria existir). Para a
		// desconhecida nenhum motivo é exato; login_required e email_unconfirmed pediriam
		// uma ação impossível a quem já entrou e confirmou, então fica este.
		reason = domain.HiddenNeighborhoodOnly
	}
	if reason != "" {
		l.ContactPhone, l.ContactWhatsApp = nil, nil
		l.ContactHiddenReason = reason
	}
}

func trimOrNil(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}
	return &v
}

// MaxPage limita ?page= para o cálculo do OFFSET nunca estourar.
const MaxPage = 10000

// pageWindow converte a página (1-based; < 1 = 1) no LIMIT e OFFSET das listas paginadas,
// com um item a mais para saber se há próxima página.
func pageWindow(page int) (limit, offset int) {
	if page < 1 {
		page = 1
	}
	if page > MaxPage {
		page = MaxPage // evita overflow de (page-1)*PageSize, que viraria OFFSET negativo
	}
	return PageSize + 1, (page - 1) * PageSize
}

// trimPage corta o item a mais pedido por pageWindow e diz se há próxima página; nunca
// devolve nil, para o JSON sair [] e não null.
func trimPage[T any](items []T) ([]T, bool) {
	hasMore := len(items) > PageSize
	if hasMore {
		items = items[:PageSize]
	}
	if items == nil {
		items = []T{}
	}
	return items, hasMore
}

// MaxPrice é o maior preço que cabe na coluna NUMERIC(12,2).
const MaxPrice = 99999999.99

// normalizeContact valida um contato do anúncio (nil passa) e o devolve só com os dígitos.
func normalizeContact(field string, c *string) (*string, error) {
	if c == nil {
		return nil, nil
	}
	d := canonicalPhone(*c)
	if !validPhone(d) {
		return nil, invalid(field, phoneMessage)
	}
	return &d, nil
}

func normalizeListing(in ListingInput) (ListingInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.ContactPhone = trimOrNil(in.ContactPhone)
	in.ContactWhatsApp = trimOrNil(in.ContactWhatsApp)
	if in.ContactVisibility == "" {
		in.ContactVisibility = domain.ContactRegistered // "Todos", o padrão
	}

	if n := utf8.RuneCountInString(in.Title); n < 3 || n > 100 {
		return in, invalid("title", "o título deve ter entre 3 e 100 caracteres")
	}
	if hasWordWithoutVowel(in.Title) {
		return in, invalid("title", "Escreva o título com palavras. Ex.: Bicicleta aro 29.")
	}
	if !in.Category.Valid() {
		return in, invalid("category", "categoria inválida")
	}
	if !in.ContactVisibility.Valid() {
		return in, invalid("contact_visibility", "visibilidade de contato inválida")
	}
	if in.ContactPhone == nil && in.ContactWhatsApp == nil {
		return in, invalid("contact", "informe telefone ou WhatsApp")
	}
	var err error
	if in.ContactPhone, err = normalizeContact("contact_phone", in.ContactPhone); err != nil {
		return in, err
	}
	if in.ContactWhatsApp, err = normalizeContact("contact_whatsapp", in.ContactWhatsApp); err != nil {
		return in, err
	}
	if in.Category != domain.CategoryProperty {
		in.Purpose, in.PropertyType = nil, nil // só Imóveis tem finalidade e tipo
	}
	if in.Category != domain.CategoryRent && !(in.Category == domain.CategoryProperty && in.Purpose != nil && *in.Purpose == domain.PurposeRent) {
		in.Period = nil // só o aluguel (e o imóvel para alugar) tem período
	}
	switch in.Category {
	case domain.CategorySale:
		if in.Price == nil || *in.Price <= 0 {
			return in, invalid("price", "informe o preço da venda")
		}
	case domain.CategoryRent:
		if in.Price == nil || *in.Price <= 0 {
			return in, invalid("price", "informe o preço do aluguel")
		}
		if in.Period == nil || !in.Period.Valid() {
			return in, invalid("period", "informe o período do aluguel: dia, semana ou mês")
		}
	case domain.CategoryProperty:
		if in.Purpose == nil || !in.Purpose.Valid() {
			return in, invalid("purpose", "informe a finalidade do imóvel: venda ou aluguel")
		}
		if in.PropertyType == nil || !in.PropertyType.Valid() {
			return in, invalid("property_type", "informe o tipo do imóvel")
		}
		if in.Price == nil || *in.Price <= 0 {
			return in, invalid("price", "informe o preço do imóvel")
		}
		if *in.Purpose == domain.PurposeRent && (in.Period == nil || !in.Period.Valid()) {
			return in, invalid("period", "informe o período do aluguel: dia, semana ou mês")
		}
	case domain.CategoryGiveaway:
		in.Price = nil // desapego não exibe preço
	default:
		if in.Price != nil && *in.Price < 0 {
			return in, invalid("price", "preço inválido")
		}
	}
	// O teto da categoria vem antes do limite da coluna, para a mensagem citar o teto
	// mesmo em preços acima de MaxPrice.
	if in.Price != nil {
		if limit, msg, ok := priceCeiling(in.Category, in.Purpose); ok && *in.Price > limit {
			return in, invalid("price", msg)
		}
	}
	if in.Price != nil && *in.Price > MaxPrice {
		return in, invalid("price", "preço acima do limite permitido")
	}
	return in, nil
}

// priceCeiling devolve o teto de preço da categoria (em Imóveis, da finalidade) e a
// mensagem de recusa. Desapego não tem preço, então não tem teto.
func priceCeiling(c domain.ListingCategory, purpose *domain.ListingPurpose) (float64, string, bool) {
	switch c {
	case domain.CategorySale:
		return 100000, "O preço máximo em Venda é R$ 100.000,00.", true
	case domain.CategoryService:
		return 100000, "O preço máximo em Serviço é R$ 100.000,00.", true
	case domain.CategoryWanted:
		return 100000, "O preço máximo em Procuro é R$ 100.000,00.", true
	case domain.CategoryRent:
		return 50000, "O preço máximo em Aluguel é R$ 50.000,00.", true
	case domain.CategoryProperty:
		if purpose != nil && *purpose == domain.PurposeRent {
			return 100000, "O preço máximo em Imóveis para alugar é R$ 100.000,00.", true
		}
		return 20000000, "O preço máximo em Imóveis à venda é R$ 20.000.000,00.", true
	}
	return 0, "", false
}

// hasWordWithoutVowel diz se o texto tem alguma palavra de 5 letras ou mais sem vogal
// (a, e, i, o, u, com ou sem acento). Palavra é uma sequência contínua de letras; dígitos,
// espaços e pontuação separam. Siglas curtas ("TV", "DVD", "LG") passam.
// titleVowels lista as vogais nas duas caixas, sem ToLower: assim "İ" (i turco) não vira
// vogal aqui e não diverge do app (validateListing.ts usa a mesma lista).
const titleVowels = "aeiouáàâãäéèêëíìîïóòôõöúùûüAEIOUÁÀÂÃÄÉÈÊËÍÌÎÏÓÒÔÕÖÚÙÛÜ"

func hasWordWithoutVowel(s string) bool {
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if utf8.RuneCountInString(w) >= 5 && !strings.ContainsAny(w, titleVowels) {
			return true
		}
	}
	return false
}

const ExpiryWarning = 3 * 24 * time.Hour

// AdminRemove apaga o anúncio de qualquer usuário, registra a remoção no histórico do
// admin (quem, quando, motivo e o título como retrato) e avisa o dono com o motivo. A
// remoção e o registro acontecem juntos; as fotos e o e-mail vêm só depois.
func (s *ListingService) AdminRemove(ctx context.Context, adminID, id uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return invalid("reason", "informe o motivo da remoção")
	}
	l, err := s.d.Listings.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.d.Listings.RemoveByAdmin(ctx, domain.AdminAction{
		ID: uuid.New(), AdminID: &adminID, Action: domain.ActionRemoveListing,
		TargetType: domain.TargetListing, TargetID: &id, Reason: reason, CreatedAt: s.Now(),
	}); err != nil {
		// A FK do admin falhou: a conta dele sumiu depois do RequireAdmin. Nada foi apagado,
		// e quem não existe mais não é admin (403, não 500).
		if errors.Is(err, repository.ErrInvalidReference) {
			return ErrForbidden
		}
		return err
	}
	s.deletePhotoFiles(ctx, l)
	if owner, err := s.d.Users.GetByID(ctx, l.UserID); err == nil && s.d.Notifier != nil {
		logNotify(s.d.Notifier.ListingRemoved(owner.Email, l.Title, reason), "anúncio removido")
	}
	return nil
}

// RunExpiryJob expira anúncios vencidos e avisa, uma vez por ciclo, os que vencem em até 3 dias.
// Se o e-mail falhar, o anúncio não é marcado e o aviso é tentado de novo na próxima execução.
// Antes, apaga os links de uso único vencidos e encerra os destaques com período vencido; a
// falha dessas duas tarefas só vai para o log e não impede a expiração dos anúncios (nem o
// contrário).
func (s *ListingService) RunExpiryJob(ctx context.Context) error {
	now := s.Now()
	if s.d.Links != nil {
		if n, err := s.d.Links.DeleteExpired(ctx, now); err != nil {
			log.Printf("expiry job: limpeza de links vencidos: %v", err)
		} else if n > 0 {
			log.Printf("expiry job: %d link(s) vencido(s) apagado(s)", n)
		}
	}
	s.endExpiredHighlights(ctx, now)
	if n, err := s.d.Listings.ExpireOld(ctx, now); err != nil {
		return err
	} else if n > 0 {
		log.Printf("expiry job: %d anúncio(s) expirado(s)", n)
	}
	if s.d.Notifier == nil {
		return nil
	}
	soon, err := s.d.Listings.ExpiringBetween(ctx, now, now.Add(ExpiryWarning))
	if err != nil {
		return err
	}
	for _, l := range soon {
		owner, err := s.d.Users.GetByID(ctx, l.UserID)
		if err != nil {
			log.Printf("expiry job: dono do anúncio %s: %v", l.ID, err)
			continue
		}
		if err := s.d.Notifier.ListingExpiringSoon(owner.Email, l.Title, s.d.AppURL+"/my-listings"); err != nil {
			log.Printf("expiry job: e-mail para %s: %v", owner.Email, err)
			continue
		}
		if err := s.d.Listings.MarkExpiryNotified(ctx, l.ID, now); err != nil {
			return err
		}
	}
	return nil
}

// endExpiredHighlights encerra os destaques vencidos e apaga os arquivos das revisões
// descartadas. Não devolve erro: uma falha aqui só vai para o log e não para a expiração
// dos anúncios.
func (s *ListingService) endExpiredHighlights(ctx context.Context, now time.Time) {
	if s.d.Highlights == nil {
		return
	}
	n, files, err := s.d.Highlights.EndExpired(ctx, now)
	if err != nil {
		log.Printf("expiry job: encerrar destaques vencidos: %v", err)
		return
	}
	if n > 0 {
		log.Printf("expiry job: %d destaque(s) encerrado(s)", n)
	}
	if s.d.Files == nil {
		return
	}
	for _, url := range files {
		deleteStoredFile(ctx, s.d.Files, url, "highlights/", "encerrar destaque")
	}
}

// SitemapListing é o que o mapa do site (sitemap.xml) precisa de um anúncio.
type SitemapListing struct {
	ID        uuid.UUID
	CreatedAt time.Time
}

// SitemapMax é o limite de URLs de um arquivo de sitemap (protocolo sitemaps.org).
const SitemapMax = 50000

// SitemapListings devolve os anúncios ativos de donos não suspensos, os mesmos que o
// visitante vê no feed, até SitemapMax. A data é a de criação: o anúncio não guarda a da
// última edição.
func (s *ListingService) SitemapListings(ctx context.Context) ([]SitemapListing, error) {
	ls, err := s.d.Listings.List(ctx, repository.ListingFilter{
		Status: domain.ListingActive, HideSuspendedOwners: true, Limit: SitemapMax - 1,
	})
	if err != nil {
		return nil, err
	}
	if len(ls) >= SitemapMax-1 {
		log.Printf("sitemap: cortado em %d anúncios (limite de um arquivo); pode haver anúncios ativos fora dele", len(ls))
	}
	out := make([]SitemapListing, len(ls))
	for i, l := range ls {
		out[i] = SitemapListing{ID: l.ID, CreatedAt: l.CreatedAt}
	}
	return out, nil
}
