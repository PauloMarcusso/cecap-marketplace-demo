package memstore

import (
	"context"
	"sort"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
)

// AdminActions espelha o repository.AdminActionRepo: só lista (filtros, ordem, paginação
// e o LEFT JOIN com users para o nome e o e-mail do admin). Os registros entram junto com
// a ação, pelo Listings.RemoveByAdmin, e moram no próprio Listings.
type AdminActions struct {
	users    *Users
	listings *Listings
}

// NewAdminActions lê o histórico gravado nos anúncios e o liga aos usuários (o JOIN).
func NewAdminActions(users *Users, listings *Listings) *AdminActions {
	return &AdminActions{users: users, listings: listings}
}

// snapshot copia os registros, para filtrar e ordenar fora do lock.
func (s *AdminActions) snapshot() []domain.AdminAction {
	s.listings.mu.Lock()
	defer s.listings.mu.Unlock()
	return append([]domain.AdminAction(nil), s.listings.adminLog...)
}

func (s *AdminActions) List(ctx context.Context, f repository.AdminActionFilter) ([]domain.AdminAction, error) {
	result := []domain.AdminAction{}
	for _, a := range s.snapshot() {
		if f.AdminID != nil && (a.AdminID == nil || *a.AdminID != *f.AdminID) {
			continue
		}
		if f.Action != "" && a.Action != f.Action {
			continue
		}
		if f.From != nil && a.CreatedAt.Before(*f.From) {
			continue
		}
		if f.To != nil && !a.CreatedAt.Before(*f.To) {
			continue
		}
		result = append(result, a)
	}
	sort.Slice(result, func(i, j int) bool {
		if !result[i].CreatedAt.Equal(result[j].CreatedAt) {
			return result[i].CreatedAt.After(result[j].CreatedAt)
		}
		return result[i].ID.String() < result[j].ID.String()
	})
	if f.Offset > 0 {
		if f.Offset >= len(result) {
			result = result[:0]
		} else {
			result = result[f.Offset:]
		}
	}
	if f.Limit > 0 && len(result) > f.Limit {
		result = result[:f.Limit]
	}
	for i := range result {
		if result[i].AdminID == nil {
			continue
		}
		if u, err := s.users.GetByID(ctx, *result[i].AdminID); err == nil {
			name, email := u.Name, u.Email
			result[i].AdminName, result[i].AdminEmail = &name, &email
		}
	}
	return result, nil
}

// All é um atalho de teste: todos os registros, na ordem em que entraram.
func (s *AdminActions) All() []domain.AdminAction { return s.snapshot() }
