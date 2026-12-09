package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
)

var (
	ErrHighlightNotPending = errors.New("Este destaque não está aguardando aprovação")
	ErrHighlightNotLive    = errors.New("Só um destaque aprovado pode ser tirado do ar")
	ErrHighlightExpired    = errors.New("O período deste destaque já passou; peça a quem pediu que corrija as datas")
	ErrHighlightChanged    = errors.New("O pedido mudou; abra de novo para conferir")
)

// HighlightSlotError é a aprovação recusada por falta de vaga: Neighborhood já teria
// domain.MaxHighlightsPerNeighborhood destaques no ar ao mesmo tempo no período pedido.
// Vira HTTP 409.
type HighlightSlotError struct{ Neighborhood string }

func (e *HighlightSlotError) Error() string {
	return fmt.Sprintf("Sem vaga: %s já teria %d destaques no ar ao mesmo tempo nesse período",
		e.Neighborhood, domain.MaxHighlightsPerNeighborhood)
}

// MaxHighlightReason é o tamanho máximo do motivo de recusar ou tirar do ar.
const MaxHighlightReason = 500

// MaxPriceNoticeText é o tamanho máximo do texto do aviso de preço (a CHECK do banco).
const MaxPriceNoticeText = 300

// PriceNoticeLabel é o retrato do aviso de preço no histórico do admin.
const PriceNoticeLabel = "Aviso de preço dos destaques"

// AdminHighlight é o destaque como o admin o vê: inteiro, com quem pediu (nome e e-mail,
// nunca telefone, WhatsApp nem endereço). Approved é, numa versão em revisão, o aprovado
// que ela substitui (só no detalhe).
type AdminHighlight struct {
	domain.Highlight
	Owner    domain.ListingOwner `json:"owner"`
	Approved *domain.Highlight   `json:"approved,omitempty"`
}

func (s *HighlightService) withOwners(ctx context.Context, items []domain.Highlight) ([]AdminHighlight, error) {
	ids := make([]uuid.UUID, 0, len(items))
	for _, h := range items {
		ids = append(ids, h.UserID)
	}
	owners, err := s.d.Users.Owners(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]AdminHighlight, len(items))
	for i, h := range items {
		out[i] = AdminHighlight{Highlight: h, Owner: owners[h.UserID]}
	}
	return out, nil
}

// AdminQueue é a fila do admin: os pedidos aguardando aprovação (novos e versões em
// revisão de aprovados), os enviados há mais tempo primeiro.
func (s *HighlightService) AdminQueue(ctx context.Context) ([]AdminHighlight, error) {
	items, err := s.d.Highlights.ListPending(ctx)
	if err != nil {
		return nil, err
	}
	return s.withOwners(ctx, items)
}

// AdminLive é a lista do admin dos destaques no ar (aprovados), o que termina primeiro
// antes; Revision traz a versão em revisão, se houver.
func (s *HighlightService) AdminLive(ctx context.Context) ([]AdminHighlight, error) {
	items, err := s.d.Highlights.ListApproved(ctx)
	if err != nil {
		return nil, err
	}
	return s.withOwners(ctx, items)
}

// AdminGet devolve um destaque em qualquer situação; numa versão em revisão, com o
// aprovado que ela substitui.
func (s *HighlightService) AdminGet(ctx context.Context, id uuid.UUID) (AdminHighlight, error) {
	h, err := s.d.Highlights.GetByID(ctx, id)
	if err != nil {
		return AdminHighlight{}, err
	}
	out, err := s.withOwners(ctx, []domain.Highlight{h})
	if err != nil {
		return AdminHighlight{}, err
	}
	if h.RevisionOf != nil {
		parent, err := s.d.Highlights.GetByID(ctx, *h.RevisionOf)
		if err != nil {
			return AdminHighlight{}, err
		}
		parent.Revision = nil
		out[0].Approved = &parent
	}
	return out[0], nil
}

// livePeriod é o período no ar de h aprovado em now: o evento, do "mostrar a partir de"
// (sem ele, da aprovação) até o fim do último dia; a divulgação, do início ao fim pedidos.
func livePeriod(h domain.Highlight, now time.Time) (from, until time.Time) {
	if h.Kind == domain.HighlightPromo {
		return h.StartsAt, *h.EndsAt
	}
	from = now
	if h.ShowFrom != nil {
		from = *h.ShowFrom
	}
	last := h.StartsAt
	if h.EndsAt != nil {
		last = *h.EndsAt
	}
	return from, endOfDay(last)
}

func (s *HighlightService) highlightAction(kind domain.AdminActionKind, adminID, target uuid.UUID, reason, label string, at time.Time) domain.AdminAction {
	return domain.AdminAction{
		ID: uuid.New(), AdminID: &adminID, Action: kind, TargetType: domain.TargetHighlight,
		TargetID: &target, Reason: reason, TargetLabel: label, CreatedAt: at,
	}
}

// adminHighlightError traduz a recusa do store: a situação mudou entre a leitura e a gravação
// (changed), falta vaga, ou a conta do admin sumiu depois do RequireAdmin (403, não 500).
func adminHighlightError(err, changed error) error {
	var slot *repository.NoSlotError
	switch {
	case errors.As(err, &slot):
		return &HighlightSlotError{Neighborhood: slot.Neighborhood.Label()}
	case errors.Is(err, repository.ErrStatusChanged):
		return changed
	case errors.Is(err, repository.ErrInvalidReference):
		return ErrForbidden
	}
	return err
}

// seenVersion confere que veio o updated_at da versão que o admin viu (o do AdminGet;
// numa revisão, o da revisão).
func seenVersion(seen time.Time) error {
	if seen.IsZero() {
		return invalid("updated_at", "abra o pedido de novo para conferir a versão atual")
	}
	return nil
}

// Approve aprova o pedido id (novo ou versão em revisão) na versão seen, o updated_at que
// o admin viu: se quem pediu editou depois (campos ou fotos), ErrHighlightChanged e nada
// muda. O admin não mexe no conteúdo nem nas datas: aprova o que foi pedido. O período, a
// vaga e o título do histórico saem da linha travada na gravação. Só passa se nenhum
// bairro alcançado (o do pedido e cada vizinho) ficaria com mais de
// domain.MaxHighlightsPerNeighborhood aprovados no ar ao mesmo tempo no período (o que
// ainda não passou); pedidos aguardando não contam. A versão em revisão substitui a
// aprovada, e os arquivos que a aprovada usava e a nova não usa são apagados depois.
func (s *HighlightService) Approve(ctx context.Context, adminID, id uuid.UUID, seen time.Time) (AdminHighlight, error) {
	if err := seenVersion(seen); err != nil {
		return AdminHighlight{}, err
	}
	h, err := s.d.Highlights.GetByID(ctx, id)
	if err != nil {
		return AdminHighlight{}, err
	}
	if h.Status != domain.HighlightPending {
		return AdminHighlight{}, ErrHighlightNotPending
	}
	var parent *domain.Highlight
	if h.RevisionOf != nil {
		p, err := s.d.Highlights.GetByID(ctx, *h.RevisionOf)
		if err != nil {
			return AdminHighlight{}, err
		}
		if p.Status != domain.HighlightApproved {
			return AdminHighlight{}, ErrHighlightNotPending
		}
		parent = &p
	}
	now := s.Now()
	period := func(locked domain.Highlight) (from, until, check time.Time, err error) {
		from, until = livePeriod(locked, now)
		if !until.After(now) {
			return from, until, check, ErrHighlightExpired
		}
		check = from
		if check.Before(now) {
			check = now
		}
		return from, until, check, nil
	}
	target := h.ID
	if parent != nil {
		target = parent.ID
	}
	err = s.d.Highlights.Approve(ctx, repository.HighlightApproval{
		ID: h.ID, UpdatedAt: seen, Limit: domain.MaxHighlightsPerNeighborhood, Period: period,
		Action: s.highlightAction(domain.ActionApproveHighlight, adminID, target, "", h.Title, now),
	})
	if err != nil {
		return AdminHighlight{}, adminHighlightError(err, ErrHighlightChanged)
	}
	if parent != nil {
		if fresh, err := s.d.Highlights.GetByID(ctx, parent.ID); err != nil {
			log.Printf("aprovar revisão do destaque %s: arquivos mantidos, não foi possível ler o aprovado: %v", parent.ID, err)
		} else {
			s.deleteUnshared(ctx, *parent, fresh)
		}
	}
	return s.AdminGet(ctx, target)
}

func highlightReason(reason, what string) (string, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return "", invalid("reason", "informe o motivo "+what)
	}
	if utf8.RuneCountInString(reason) > MaxHighlightReason {
		return "", invalid("reason", fmt.Sprintf("o motivo pode ter até %d caracteres", MaxHighlightReason))
	}
	return reason, nil
}

// Reject recusa o pedido id na versão seen (o updated_at que o admin viu, como em Approve)
// com motivo (obrigatório), que quem pediu vê. Numa versão em revisão, a aprovada continua
// no ar como estava.
func (s *HighlightService) Reject(ctx context.Context, adminID, id uuid.UUID, seen time.Time, reason string) (AdminHighlight, error) {
	reason, err := highlightReason(reason, "da recusa")
	if err != nil {
		return AdminHighlight{}, err
	}
	if err := seenVersion(seen); err != nil {
		return AdminHighlight{}, err
	}
	h, err := s.d.Highlights.GetByID(ctx, id)
	if err != nil {
		return AdminHighlight{}, err
	}
	if h.Status != domain.HighlightPending {
		return AdminHighlight{}, ErrHighlightNotPending
	}
	target := h.ID
	if h.RevisionOf != nil {
		target = *h.RevisionOf
	}
	a := s.highlightAction(domain.ActionRejectHighlight, adminID, target, reason, h.Title, s.Now())
	if err := s.d.Highlights.Reject(ctx, h.ID, seen, a); err != nil {
		return AdminHighlight{}, adminHighlightError(err, ErrHighlightChanged)
	}
	return s.AdminGet(ctx, h.ID)
}

// Remove tira do ar o aprovado id, com motivo (obrigatório). É definitivo: o destaque não
// volta, e a versão em revisão, se houver, é descartada.
func (s *HighlightService) Remove(ctx context.Context, adminID, id uuid.UUID, reason string) (AdminHighlight, error) {
	reason, err := highlightReason(reason, "para tirar do ar")
	if err != nil {
		return AdminHighlight{}, err
	}
	h, err := s.d.Highlights.GetByID(ctx, id)
	if err != nil {
		return AdminHighlight{}, err
	}
	if h.Status != domain.HighlightApproved || h.RevisionOf != nil {
		return AdminHighlight{}, ErrHighlightNotLive
	}
	a := s.highlightAction(domain.ActionRemoveHighlight, adminID, h.ID, reason, h.Title, s.Now())
	gone, err := s.d.Highlights.Remove(ctx, h.ID, a)
	if err != nil {
		return AdminHighlight{}, adminHighlightError(err, ErrHighlightNotLive)
	}
	if gone != nil {
		s.deleteUnshared(ctx, *gone, h)
	}
	return s.AdminGet(ctx, h.ID)
}

// PriceNoticeInput é o corpo do aviso de preço que o admin grava.
type PriceNoticeInput struct {
	Mode domain.HighlightPriceMode `json:"mode"`
	Text string                    `json:"text"`
}

// PriceNotice é o aviso de preço que o formulário "Divulgar no bairro" mostra (leitura
// pública).
func (s *HighlightService) PriceNotice(ctx context.Context) (domain.HighlightPriceNotice, error) {
	if s.d.Notice == nil {
		return domain.HighlightPriceNotice{}, repository.ErrNotFound
	}
	return s.d.Notice.PriceNotice(ctx)
}

var priceModeLabel = map[domain.HighlightPriceMode]string{
	domain.PriceFree:       "Gratuito por enquanto",
	domain.PriceNegotiable: "Valor a combinar comigo",
}

// SetPriceNotice grava o aviso de preço (modo e texto, que vale sem deploy) e o registro
// no histórico do admin, com o modo e o texto novos como motivo.
func (s *HighlightService) SetPriceNotice(ctx context.Context, adminID uuid.UUID, in PriceNoticeInput) (domain.HighlightPriceNotice, error) {
	if !in.Mode.Valid() {
		return domain.HighlightPriceNotice{}, invalid("mode", "escolha \"Gratuito por enquanto\" ou \"Valor a combinar comigo\"")
	}
	text := strings.TrimSpace(in.Text)
	if text == "" {
		return domain.HighlightPriceNotice{}, invalid("text", "escreva o texto do aviso")
	}
	if utf8.RuneCountInString(text) > MaxPriceNoticeText {
		return domain.HighlightPriceNotice{}, invalid("text", fmt.Sprintf("o aviso pode ter até %d caracteres", MaxPriceNoticeText))
	}
	if s.d.Notice == nil {
		return domain.HighlightPriceNotice{}, repository.ErrNotFound
	}
	now := s.Now()
	n := domain.HighlightPriceNotice{Mode: in.Mode, Text: text, UpdatedAt: now}
	a := domain.AdminAction{
		ID: uuid.New(), AdminID: &adminID, Action: domain.ActionSetHighlightPriceNotice, TargetType: domain.TargetSetting,
		Reason: priceModeLabel[in.Mode] + ": " + text, TargetLabel: PriceNoticeLabel, CreatedAt: now,
	}
	if err := s.d.Notice.SetPriceNotice(ctx, n, a); err != nil {
		return domain.HighlightPriceNotice{}, adminHighlightError(err, err)
	}
	return s.d.Notice.PriceNotice(ctx)
}
