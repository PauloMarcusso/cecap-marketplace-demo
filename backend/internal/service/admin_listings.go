package service

import (
	"context"
	"strings"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
)

// AdminListingQuery são os filtros da lista de anúncios do admin como chegam na query
// string. Vazio = sem filtro.
type AdminListingQuery struct {
	Status         string // uma das domain.ListingStatus; vazio = qualquer situação
	Category       string // uma das domain.ListingCategory
	NeighborhoodID string // UUID do bairro do anúncio
	UserID         string // UUID do dono
	Q              string // busca: as mesmas regras da busca do feed (título ou descrição)
	Page           int    // 1-based; < 1 = 1
}

// AdminListing é o anúncio como o admin o vê: inteiro, com o dono (nome e e-mail). O
// contato do anúncio nunca vem (telefone e WhatsApp são zerados); fica só o motivo do
// redactContact com o admin como quem vê.
type AdminListing struct {
	domain.Listing
	// NeighborhoodID sai só para o admin (no feed fica oculto): é o valor que o filtro
	// neighborhood_id recebe, já que nenhuma outra rota lista os bairros.
	NeighborhoodID *uuid.UUID          `json:"neighborhood_id"`
	Owner          domain.ListingOwner `json:"owner"`
}

// AdminListingPage é uma página da lista do admin, paginada como o feed.
type AdminListingPage struct {
	Items    []AdminListing `json:"items"`
	HasMore  bool           `json:"has_more"`
	PageSize int            `json:"page_size"`
}

// AdminList lista anúncios em qualquer situação para o painel do admin (regra 14), mais
// novos primeiro, PageSize por página. O telefone e o WhatsApp de contato seguem a mesma
// regra do feed: o admin é um viewer como outro qualquer, com o bairro e a confirmação
// do e-mail lidos do banco (anti-objetivo 1).
func (s *ListingService) AdminList(ctx context.Context, adminID uuid.UUID, q AdminListingQuery) (AdminListingPage, error) {
	var f repository.ListingFilter
	if v := strings.TrimSpace(q.Status); v != "" {
		f.Status = domain.ListingStatus(v)
		if !f.Status.Valid() {
			return AdminListingPage{}, invalid("status", "situação inválida")
		}
	}
	if v := strings.TrimSpace(q.Category); v != "" {
		f.Category = domain.ListingCategory(v)
		if !f.Category.Valid() {
			return AdminListingPage{}, invalid("category", "categoria inválida")
		}
	}
	if v := strings.TrimSpace(q.NeighborhoodID); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return AdminListingPage{}, invalid("neighborhood_id", "bairro inválido")
		}
		f.NeighborhoodIDs = []uuid.UUID{id}
	}
	if v := strings.TrimSpace(q.UserID); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return AdminListingPage{}, invalid("user_id", "dono inválido")
		}
		f.UserID = &id
	}
	words, err := searchWords(q.Q)
	if err != nil {
		return AdminListingPage{}, err
	}
	f.Words = words

	res, err := s.page(ctx, f, q.Page)
	if err != nil {
		return AdminListingPage{}, err
	}
	// O mesmo caminho do feed: a situação do admin vem do banco, nunca do token.
	state, viewer, err := s.viewerFor(ctx, &adminID, res.Items)
	if err != nil {
		return AdminListingPage{}, err
	}
	ids := make([]uuid.UUID, 0, len(res.Items))
	for i := range res.Items {
		redactContact(&res.Items[i], viewer, state)
		// Como o feed: a lista nunca traz telefone nem WhatsApp, nem para o admin; o contato
		// só sai no detalhe. O motivo calculado por redactContact fica.
		res.Items[i].ContactPhone, res.Items[i].ContactWhatsApp = nil, nil
		ids = append(ids, res.Items[i].UserID)
	}
	owners, err := s.d.Users.Owners(ctx, ids)
	if err != nil {
		return AdminListingPage{}, err
	}
	items := make([]AdminListing, len(res.Items))
	for i, l := range res.Items {
		items[i] = AdminListing{Listing: l, NeighborhoodID: l.NeighborhoodID, Owner: owners[l.UserID]}
	}
	return AdminListingPage{Items: items, HasMore: res.HasMore, PageSize: res.PageSize}, nil
}
