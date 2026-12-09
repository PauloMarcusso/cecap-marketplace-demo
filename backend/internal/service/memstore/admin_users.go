package memstore

import (
	"context"
	"sort"
	"strings"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
)

// adminUser é o retrato da conta na aba Usuários (sem telefone nem WhatsApp), como o
// SELECT do repository.UserRepo.
func adminUser(u domain.User) domain.AdminUser {
	return domain.AdminUser{
		ID: u.ID, Name: u.Name, Email: u.Email, EmailConfirmed: u.EmailConfirmedAt != nil, CEP: u.CEP,
		NeighborhoodID: u.NeighborhoodID, NeighborhoodName: u.NeighborhoodName, NeighborhoodKind: u.NeighborhoodKind,
		IsAdmin: u.IsAdmin, SuspendedAt: u.SuspendedAt, CreatedAt: u.CreatedAt,
	}
}

func matchesUserStatus(u domain.User, st domain.AdminUserStatus) bool {
	switch st {
	case domain.UserStatusActive:
		return u.SuspendedAt == nil && u.EmailConfirmedAt != nil
	case domain.UserStatusUnconfirmed:
		return u.SuspendedAt == nil && u.EmailConfirmedAt == nil
	case domain.UserStatusSuspended:
		return u.SuspendedAt != nil
	case domain.UserStatusAdmin:
		return u.IsAdmin
	}
	return true
}

// AdminList espelha o repository.UserRepo.AdminList: filtros, busca sem acento no nome e
// no e-mail, mais novas primeiro (no empate, pelo id) e paginação.
func (s *Users) AdminList(_ context.Context, f repository.AdminUserFilter) ([]domain.AdminUser, error) {
	s.mu.Lock()
	var all []domain.User
	for _, u := range s.byID {
		all = append(all, s.withHood(u))
	}
	s.mu.Unlock()

	result := []domain.AdminUser{}
	for _, u := range all {
		if f.NeighborhoodID != nil && (u.NeighborhoodID == nil || *u.NeighborhoodID != *f.NeighborhoodID) {
			continue
		}
		if !matchesUserStatus(u, f.Status) {
			continue
		}
		text := fold(u.Name + " " + u.Email)
		matches := true
		for _, w := range f.Words {
			if !strings.Contains(text, fold(w)) {
				matches = false
				break
			}
		}
		if matches {
			result = append(result, adminUser(u))
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if !result[i].CreatedAt.Equal(result[j].CreatedAt) {
			return result[i].CreatedAt.After(result[j].CreatedAt)
		}
		return result[i].ID.String() < result[j].ID.String()
	})
	return page(result, f.Limit, f.Offset), nil
}

// AdminDetail espelha o repository.UserRepo.AdminDetail. Lê os usuários, depois os anúncios
// (onde moram as denúncias e o histórico), sem segurar as duas travas juntas.
func (s *Users) AdminDetail(ctx context.Context, id uuid.UUID) (domain.AdminUserDetail, error) {
	u, err := s.GetByID(ctx, id)
	if err != nil {
		return domain.AdminUserDetail{}, err
	}
	d := domain.AdminUserDetail{
		AdminUser: adminUser(u), SuspensionReason: u.SuspensionReason,
		Listings: domain.NewOverviewByStatus(), Suspensions: []domain.UserSuspension{},
	}
	s.mu.Lock()
	listings := s.listings
	s.mu.Unlock()
	if listings == nil {
		return d, nil
	}
	var log []domain.AdminAction
	listings.mu.Lock()
	for _, l := range listings.byID {
		if l.UserID == id {
			d.Listings[l.Status]++
		}
	}
	for _, r := range listings.reports {
		if r.ReporterID == id {
			d.ReportsMade++
		}
		if r.ListingOwnerID != nil && *r.ListingOwnerID == id {
			d.ReportsReceived++
		}
	}
	for _, a := range listings.adminLog {
		if a.Action == domain.ActionSuspendUser && a.TargetID != nil && *a.TargetID == id {
			log = append(log, a)
		}
	}
	listings.mu.Unlock()

	sort.SliceStable(log, func(i, j int) bool { return log[i].CreatedAt.After(log[j].CreatedAt) })
	for _, a := range log {
		sus := domain.UserSuspension{At: a.CreatedAt, Reason: a.Reason}
		if a.AdminID != nil {
			if admin, err := s.GetByID(ctx, *a.AdminID); err == nil {
				name := admin.Name
				sus.AdminName = &name
			}
		}
		d.Suspensions = append(d.Suspensions, sus)
	}
	return d, nil
}

// Promote dá a permissão de admin e grava o registro, como o repository.UserRepo.
func (s *Users) Promote(_ context.Context, a domain.AdminAction) error {
	return s.setRole(a, true)
}

// Demote tira a permissão de admin e grava o registro, como o repository.UserRepo; recusa
// rebaixar o único admin (repository.ErrLastAdmin).
func (s *Users) Demote(_ context.Context, a domain.AdminAction) error {
	return s.setRole(a, false)
}

func (s *Users) setRole(a domain.AdminAction, admin bool) error {
	if a.TargetID == nil {
		return repository.ErrNotFound
	}
	s.mu.Lock()
	u, ok := s.byID[*a.TargetID]
	if !ok {
		s.mu.Unlock()
		return repository.ErrNotFound
	}
	if u.IsAdmin == admin {
		s.mu.Unlock()
		return repository.ErrConflict
	}
	if admin && u.SuspendedAt != nil {
		s.mu.Unlock()
		return repository.ErrTargetSuspended
	}
	if !admin {
		admins := 0
		for _, o := range s.byID {
			if o.IsAdmin {
				admins++
			}
		}
		if admins <= 1 {
			s.mu.Unlock()
			return repository.ErrLastAdmin
		}
	}
	if a.AdminID != nil {
		if _, ok := s.byID[*a.AdminID]; !ok {
			s.mu.Unlock()
			return repository.ErrInvalidReference // a FK de admin_actions.admin_id
		}
	}
	u.IsAdmin = admin
	s.byID[u.ID] = u
	listings := s.listings
	s.mu.Unlock()

	a.TargetLabel = repository.UserLabel(u.Name, u.Email)
	listings.log(a)
	return nil
}

// log grava um registro no histórico do admin (que mora nos anúncios). nil = sem
// histórico ligado (testes que não montam os anúncios).
func (s *Listings) log(a domain.AdminAction) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.adminLog = append(s.adminLog, a)
	s.mu.Unlock()
}
