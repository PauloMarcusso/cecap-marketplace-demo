package memstore

import (
	"context"
	"sort"
	"strings"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
)

// AdminNeighborhoods espelha o que o repository.NeighborhoodRepo faz para o painel do
// admin: a lista com números, as fronteiras e o registro no histórico (que mora nos
// anúncios).
type AdminNeighborhoods struct {
	hoods    *Neighborhoods
	users    *Users
	listings *Listings
}

func NewAdminNeighborhoods(hoods *Neighborhoods, users *Users, listings *Listings) *AdminNeighborhoods {
	return &AdminNeighborhoods{hoods: hoods, users: users, listings: listings}
}

func (s *AdminNeighborhoods) AdminList(_ context.Context, words []string) ([]domain.AdminNeighborhood, error) {
	userCount := map[uuid.UUID]int{}
	s.users.mu.Lock()
	for _, u := range s.users.byID {
		if u.NeighborhoodID != nil {
			userCount[*u.NeighborhoodID]++
		}
	}
	s.users.mu.Unlock()
	listingCount := map[uuid.UUID]int{}
	s.listings.mu.Lock()
	for _, l := range s.listings.byID {
		if l.Status == domain.ListingActive && l.NeighborhoodID != nil {
			listingCount[*l.NeighborhoodID]++
		}
	}
	s.listings.mu.Unlock()

	s.hoods.mu.Lock()
	defer s.hoods.mu.Unlock()
	result := []domain.AdminNeighborhood{}
	for _, h := range s.hoods.items {
		text := fold(h.Name + " " + h.City + " " + h.State)
		match := true
		for _, w := range words {
			if !strings.Contains(text, fold(w)) {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		borders := 0
		for k := range s.hoods.borders {
			if k[0] == h.ID || k[1] == h.ID {
				borders++
			}
		}
		result = append(result, domain.AdminNeighborhood{Neighborhood: h,
			Users: userCount[h.ID], ActiveListings: listingCount[h.ID], Borders: borders})
	}
	sort.Slice(result, func(i, j int) bool {
		a, b := result[i], result[j]
		if fold(a.Name) != fold(b.Name) {
			return fold(a.Name) < fold(b.Name)
		}
		return fold(a.City) < fold(b.City)
	})
	return result, nil
}

func (s *AdminNeighborhoods) BorderNeighbors(ctx context.Context, id uuid.UUID) ([]domain.Neighborhood, error) {
	if _, ok := s.hoods.byID(id); !ok {
		return nil, repository.ErrNotFound
	}
	ids, _ := s.hoods.Neighbors(ctx, id)
	result := []domain.Neighborhood{}
	for _, nid := range ids {
		if h, ok := s.hoods.byID(nid); ok {
			result = append(result, h)
		}
	}
	sort.Slice(result, func(i, j int) bool { return fold(result[i].Name) < fold(result[j].Name) })
	return result, nil
}

func (s *AdminNeighborhoods) AddBorderByAdmin(_ context.Context, a domain.AdminAction, other uuid.UUID) error {
	return s.change(a, other, func(key [2]uuid.UUID) error {
		if s.hoods.borders[key] {
			return repository.ErrConflict
		}
		s.hoods.borders[key] = true
		return nil
	})
}

func (s *AdminNeighborhoods) RemoveBorderByAdmin(_ context.Context, a domain.AdminAction, other uuid.UUID) error {
	return s.change(a, other, func(key [2]uuid.UUID) error {
		if !s.hoods.borders[key] {
			return repository.ErrNotFound
		}
		delete(s.hoods.borders, key)
		return nil
	})
}

func (s *AdminNeighborhoods) change(a domain.AdminAction, other uuid.UUID, apply func(key [2]uuid.UUID) error) error {
	if a.TargetID == nil {
		return repository.ErrNotFound
	}
	first, ok1 := s.hoods.byID(*a.TargetID)
	second, ok2 := s.hoods.byID(other)
	if !ok1 || !ok2 {
		return repository.ErrNotFound
	}
	if a.AdminID != nil {
		if _, err := s.users.GetByID(context.Background(), *a.AdminID); err != nil {
			return repository.ErrInvalidReference // a FK de admin_actions.admin_id
		}
	}
	s.hoods.mu.Lock()
	err := apply(borderKey(*a.TargetID, other))
	s.hoods.mu.Unlock()
	if err != nil {
		return err
	}
	a.TargetLabel = repository.BorderLabel(first, second)
	s.listings.log(a)
	return nil
}

func (s *AdminNeighborhoods) MergePreview(_ context.Context, keep, leaving uuid.UUID) (domain.NeighborhoodMerge, error) {
	return s.merge(keep, leaving, nil)
}

func (s *AdminNeighborhoods) MergeByAdmin(_ context.Context, a domain.AdminAction, leaving uuid.UUID) (domain.NeighborhoodMerge, error) {
	if a.TargetID == nil {
		return domain.NeighborhoodMerge{}, repository.ErrNotFound
	}
	return s.merge(*a.TargetID, leaving, &a)
}

// merge conta (a == nil) ou faz a junção, como o repository.NeighborhoodRepo. Os números
// são os mesmos nos dois casos.
func (s *AdminNeighborhoods) merge(keepID, leavingID uuid.UUID, a *domain.AdminAction) (domain.NeighborhoodMerge, error) {
	keep, ok1 := s.hoods.byID(keepID)
	out, ok2 := s.hoods.byID(leavingID)
	if !ok1 || !ok2 || keepID == leavingID {
		return domain.NeighborhoodMerge{}, repository.ErrNotFound
	}
	if keep.City != out.City || keep.State != out.State || keep.Kind != out.Kind {
		return domain.NeighborhoodMerge{}, repository.ErrNotMergeable
	}
	if a != nil && a.AdminID != nil {
		if _, err := s.users.GetByID(context.Background(), *a.AdminID); err != nil {
			return domain.NeighborhoodMerge{}, repository.ErrInvalidReference
		}
	}
	m := domain.NeighborhoodMerge{Keep: keep, Leaving: out}
	apply := a != nil

	s.users.mu.Lock()
	for id, u := range s.users.byID {
		if u.NeighborhoodID != nil && *u.NeighborhoodID == leavingID {
			m.Users++
			if apply {
				u.NeighborhoodID = &keepID
				u.Neighborhood, u.City, u.State = keep.Name, keep.City, keep.State
				s.users.byID[id] = u
			}
		}
	}
	s.users.mu.Unlock()
	s.listings.mu.Lock()
	for id, l := range s.listings.byID {
		if l.NeighborhoodID != nil && *l.NeighborhoodID == leavingID {
			m.Listings++
			if apply {
				l.NeighborhoodID = &keepID
				s.listings.byID[id] = l
			}
		}
	}
	s.listings.mu.Unlock()

	s.hoods.mu.Lock()
	var adds [][2]uuid.UUID
	for k := range s.hoods.borders {
		var other uuid.UUID
		switch leavingID {
		case k[0]:
			other = k[1]
		case k[1]:
			other = k[0]
		default:
			continue
		}
		if other == keepID || s.hoods.borders[borderKey(keepID, other)] {
			m.BordersDiscarded++
		} else {
			m.BordersMoved++
			adds = append(adds, borderKey(keepID, other))
		}
		if apply {
			delete(s.hoods.borders, k)
		}
	}
	if apply {
		for _, nk := range adds {
			s.hoods.borders[nk] = true
		}
		kept := s.hoods.items[:0]
		for _, h := range s.hoods.items {
			if h.ID != leavingID {
				kept = append(kept, h)
			}
		}
		s.hoods.items = kept
	}
	s.hoods.mu.Unlock()
	if apply {
		a.TargetLabel = repository.MergeLabel(keep, out)
		a.Reason = repository.MergeReason(m, a.Reason)
		a.TargetID = &keepID
		s.listings.log(*a)
	}
	return m, nil
}
