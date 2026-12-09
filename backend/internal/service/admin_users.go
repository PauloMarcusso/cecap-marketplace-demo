package service

import (
	"context"
	"errors"
	"strings"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
)

// AdminUserQuery são os filtros da aba Usuários como chegam na query string. Vazio = sem
// filtro.
type AdminUserQuery struct {
	Q              string // busca por nome ou e-mail, com as regras da busca do feed
	NeighborhoodID string // UUID do bairro da conta
	Status         string // uma das domain.AdminUserStatus
	Page           int    // 1-based; < 1 = 1
}

// AdminUserPage é uma página da aba Usuários, paginada como a lista de anúncios do admin.
type AdminUserPage struct {
	Items    []domain.AdminUser `json:"items"`
	HasMore  bool               `json:"has_more"`
	PageSize int                `json:"page_size"`
}

// ListUsers lista as contas para o admin (regra 12.1), mais novas primeiro, PageSize por
// página. Sem telefone nem WhatsApp (anti-objetivo 1).
func (s *AdminService) ListUsers(ctx context.Context, q AdminUserQuery) (AdminUserPage, error) {
	var f repository.AdminUserFilter
	if v := strings.TrimSpace(q.Status); v != "" {
		f.Status = domain.AdminUserStatus(v)
		if !f.Status.Valid() {
			return AdminUserPage{}, invalid("status", "situação inválida")
		}
	}
	if v := strings.TrimSpace(q.NeighborhoodID); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return AdminUserPage{}, invalid("neighborhood_id", "bairro inválido")
		}
		f.NeighborhoodID = &id
	}
	words, err := searchWords(q.Q)
	if err != nil {
		return AdminUserPage{}, err
	}
	f.Words = words
	f.Limit, f.Offset = pageWindow(q.Page)
	items, err := s.d.Users.AdminList(ctx, f)
	if err != nil {
		return AdminUserPage{}, err
	}
	items, hasMore := trimPage(items)
	return AdminUserPage{Items: items, HasMore: hasMore, PageSize: PageSize}, nil
}

// UserDetail devolve o detalhe da conta para o admin (regra 12.2). Sem telefone nem
// WhatsApp. repository.ErrNotFound se a conta não existe.
func (s *AdminService) UserDetail(ctx context.Context, id uuid.UUID) (domain.AdminUserDetail, error) {
	return s.d.Users.AdminDetail(ctx, id)
}

// PromoteUser dá a permissão de admin à conta userID (regra 13), com registro no histórico
// junto (reason é uma nota opcional). Vale na requisição seguinte: o RequireAdmin lê
// is_admin do banco. Conta suspensa precisa ser reativada antes; não exige e-mail
// confirmado (a spec não pede).
func (s *AdminService) PromoteUser(ctx context.Context, adminID, userID uuid.UUID, reason string) error {
	err := s.d.Users.Promote(ctx, s.userAction(domain.ActionPromoteUser, adminID, userID, strings.TrimSpace(reason)))
	return roleError(err, ErrAlreadyAdmin)
}

// DemoteUser tira a permissão de admin da conta userID (regra 13), com registro no
// histórico junto. Ninguém rebaixa a si mesmo, e o último admin não é rebaixado, nem com
// dois pedidos ao mesmo tempo (o store conta os admins sob trava).
func (s *AdminService) DemoteUser(ctx context.Context, adminID, userID uuid.UUID, reason string) error {
	if adminID == userID {
		return ErrDemoteSelf
	}
	err := s.d.Users.Demote(ctx, s.userAction(domain.ActionDemoteUser, adminID, userID, strings.TrimSpace(reason)))
	return roleError(err, ErrNotAdmin)
}

// roleError traduz a recusa do store na promoção e no rebaixamento. As checagens moram só
// no store, sob a trava: lê-las antes no service não evitaria a corrida.
func roleError(err, conflict error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, repository.ErrConflict):
		return conflict
	case errors.Is(err, repository.ErrTargetSuspended):
		return ErrPromoteSuspended
	case errors.Is(err, repository.ErrLastAdmin):
		return ErrLastAdmin
	case errors.Is(err, repository.ErrInvalidReference):
		return ErrForbidden // a conta do admin sumiu depois do RequireAdmin
	}
	return err
}
