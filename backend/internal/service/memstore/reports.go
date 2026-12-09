package memstore

import (
	"context"
	"sort"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
)

// Reports espelha o repository.ReportRepo. As denúncias moram no Listings, para que a
// remoção pelo admin (Listings.RemoveByAdmin) as resolva junto e o apagar de um anúncio
// solte o vínculo (o ON DELETE SET NULL), como no banco.
type Reports struct {
	users    *Users
	listings *Listings
}

func NewReports(users *Users, listings *Listings) *Reports {
	return &Reports{users: users, listings: listings}
}

func (s *Reports) Create(ctx context.Context, r domain.Report) error {
	if _, err := s.users.GetByID(ctx, r.ReporterID); err != nil {
		return repository.ErrInvalidReference
	}
	s.listings.mu.Lock()
	defer s.listings.mu.Unlock()
	if r.ListingID == nil {
		return repository.ErrNotFound
	}
	l, ok := s.listings.byID[*r.ListingID]
	if !ok {
		return repository.ErrNotFound
	}
	for _, o := range s.listings.reports {
		// O índice único parcial (listing_id, reporter_id) WHERE status = 'open'.
		if o.Status == domain.ReportOpen && o.ListingID != nil && *o.ListingID == l.ID && o.ReporterID == r.ReporterID {
			return repository.ErrDuplicate
		}
	}
	r.ListingTitle, r.ListingOwnerID = l.Title, &l.UserID
	r.Status, r.ResolvedAt, r.ResolvedBy, r.ResolutionNote = domain.ReportOpen, nil, nil, ""
	s.listings.reports = append(s.listings.reports, r)
	return nil
}

// snapshot copia as denúncias e os anúncios, para montar as respostas fora do lock.
func (s *Reports) snapshot() ([]domain.Report, map[uuid.UUID]domain.Listing) {
	s.listings.mu.Lock()
	defer s.listings.mu.Unlock()
	listings := make(map[uuid.UUID]domain.Listing, len(s.listings.byID))
	for id, l := range s.listings.byID {
		listings[id] = l
	}
	return append([]domain.Report(nil), s.listings.reports...), listings
}

// person é o JOIN com users: nome e e-mail, nunca telefone.
func (s *Reports) person(ctx context.Context, id uuid.UUID) domain.ReportPerson {
	p := domain.ReportPerson{ID: id}
	if u, err := s.users.GetByID(ctx, id); err == nil {
		p.Name, p.Email = u.Name, u.Email
	}
	return p
}

func page[T any](items []T, limit, offset int) []T {
	if offset > 0 {
		if offset >= len(items) {
			return items[:0]
		}
		items = items[offset:]
	}
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items
}

func (s *Reports) OpenGroups(ctx context.Context, limit, offset int) ([]domain.ReportGroup, error) {
	reports, listings := s.snapshot()
	sort.SliceStable(reports, func(i, j int) bool {
		if !reports[i].CreatedAt.Equal(reports[j].CreatedAt) {
			return reports[i].CreatedAt.Before(reports[j].CreatedAt)
		}
		return reports[i].ID.String() < reports[j].ID.String()
	})
	byListing := map[uuid.UUID]*domain.ReportGroup{}
	groups := []*domain.ReportGroup{}
	for _, r := range reports {
		if r.Status != domain.ReportOpen || r.ListingID == nil {
			continue
		}
		l, ok := listings[*r.ListingID]
		if !ok {
			continue
		}
		g := byListing[l.ID]
		if g == nil {
			g = &domain.ReportGroup{
				Listing: domain.ReportedListing{
					ID: l.ID, Title: l.Title, Status: l.Status, Owner: s.person(ctx, l.UserID), Photo: firstPhoto(l.Photos),
				},
				ByReason: map[domain.ReportReason]int{}, OldestAt: r.CreatedAt,
			}
			byListing[l.ID] = g
			groups = append(groups, g)
		}
		g.Count++
		g.ByReason[r.Reason]++
		g.Reports = append(g.Reports, domain.OpenReport{
			ID: r.ID, Reason: r.Reason, Details: r.Details, CreatedAt: r.CreatedAt, Reporter: s.person(ctx, r.ReporterID),
		})
	}
	sort.SliceStable(groups, func(i, j int) bool {
		a, b := groups[i], groups[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		if !a.OldestAt.Equal(b.OldestAt) {
			return a.OldestAt.Before(b.OldestAt)
		}
		return a.Listing.ID.String() < b.Listing.ID.String()
	})
	out := make([]domain.ReportGroup, 0, len(groups))
	for _, g := range page(groups, limit, offset) {
		out = append(out, *g)
	}
	return out, nil
}

func (s *Reports) Resolved(ctx context.Context, status domain.ReportStatus, limit, offset int) ([]domain.ResolvedReport, error) {
	reports, _ := s.snapshot()
	out := []domain.ResolvedReport{}
	for _, r := range reports {
		if r.Status == domain.ReportOpen || (status != "" && r.Status != status) {
			continue
		}
		rr := domain.ResolvedReport{
			ID: r.ID, ListingID: r.ListingID, ListingTitle: r.ListingTitle, Reason: r.Reason, Details: r.Details,
			CreatedAt: r.CreatedAt, Reporter: s.person(ctx, r.ReporterID), Status: r.Status,
			ResolvedAt: *r.ResolvedAt, ResolutionNote: r.ResolutionNote,
		}
		if r.ListingOwnerID != nil {
			if u, err := s.users.GetByID(ctx, *r.ListingOwnerID); err == nil { // o LEFT JOIN
				rr.ListingOwner = &domain.ReportPerson{ID: u.ID, Name: u.Name, Email: u.Email}
			}
		}
		if r.ResolvedBy != nil {
			if u, err := s.users.GetByID(ctx, *r.ResolvedBy); err == nil { // o LEFT JOIN
				rr.ResolvedBy = &domain.ReportPerson{ID: u.ID, Name: u.Name, Email: u.Email}
			}
		}
		out = append(out, rr)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].ResolvedAt.Equal(out[j].ResolvedAt) {
			return out[i].ResolvedAt.After(out[j].ResolvedAt)
		}
		return out[i].ID.String() < out[j].ID.String()
	})
	return page(out, limit, offset), nil
}

// All é um atalho de teste: todas as denúncias, na ordem em que entraram.
func (s *Reports) All() []domain.Report {
	r, _ := s.snapshot()
	return r
}

func (s *Reports) MadeBy(_ context.Context, userID uuid.UUID, limit, offset int) ([]domain.MadeReport, error) {
	reports, _ := s.snapshot()
	out := []domain.MadeReport{}
	for _, r := range reports {
		if r.ReporterID != userID {
			continue
		}
		out = append(out, domain.MadeReport{
			ID: r.ID, ListingID: r.ListingID, ListingTitle: r.ListingTitle, Reason: r.Reason,
			Details: r.Details, Status: r.Status, CreatedAt: r.CreatedAt, ResolvedAt: r.ResolvedAt,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID.String() < out[j].ID.String()
	})
	return page(out, limit, offset), nil
}

func (s *Reports) UpheldAgainst(_ context.Context, userID uuid.UUID, limit, offset int) ([]domain.ReceivedReport, error) {
	reports, _ := s.snapshot()
	out := []domain.ReceivedReport{}
	for _, r := range reports {
		if r.Status != domain.ReportUpheld || r.ListingOwnerID == nil || *r.ListingOwnerID != userID || r.ResolvedAt == nil {
			continue
		}
		out = append(out, domain.ReceivedReport{
			ID: r.ID, ListingTitle: r.ListingTitle, Reason: r.Reason, CreatedAt: r.CreatedAt,
			Result: r.Status, ResolvedAt: *r.ResolvedAt,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].ResolvedAt.Equal(out[j].ResolvedAt) {
			return out[i].ResolvedAt.After(out[j].ResolvedAt)
		}
		return out[i].ID.String() < out[j].ID.String()
	})
	return page(out, limit, offset), nil
}

func (s *Reports) CountOpen(_ context.Context) (int, error) {
	s.listings.mu.Lock()
	defer s.listings.mu.Unlock()
	return s.listings.countOpenReports(), nil
}

// countOpenReports conta as abertas de anúncios que existem. Chamado com mu travado.
func (s *Listings) countOpenReports() int {
	n := 0
	for _, r := range s.reports {
		if r.Status == domain.ReportOpen && r.ListingID != nil {
			n++
		}
	}
	return n
}

// ArchiveOpen resolve e registra juntos, como o ReportRepo: sem denúncia aberta é
// repository.ErrNotFound; admin que não existe é repository.ErrInvalidReference (a FK de
// resolved_by); nos dois casos nada muda.
func (s *Reports) ArchiveOpen(ctx context.Context, a domain.AdminAction) error {
	adminOK := true
	if a.AdminID != nil {
		_, err := s.users.GetByID(ctx, *a.AdminID)
		adminOK = err == nil
	}
	s.listings.mu.Lock()
	defer s.listings.mu.Unlock()
	if a.TargetID == nil {
		return repository.ErrNotFound
	}
	var open []int
	for i, r := range s.listings.reports {
		if r.Status == domain.ReportOpen && r.ListingID != nil && *r.ListingID == *a.TargetID {
			open = append(open, i)
		}
	}
	if len(open) == 0 {
		return repository.ErrNotFound
	}
	if !adminOK {
		return repository.ErrInvalidReference
	}
	at := a.CreatedAt
	label := s.listings.reports[open[0]].ListingTitle
	if l, ok := s.listings.byID[*a.TargetID]; ok {
		label = l.Title
	}
	for _, i := range open {
		r := &s.listings.reports[i]
		r.Status, r.ResolvedAt, r.ResolvedBy, r.ResolutionNote = domain.ReportDismissed, &at, a.AdminID, a.Reason
	}
	a.TargetLabel = label
	a.AdminName, a.AdminEmail = nil, nil
	s.listings.adminLog = append(s.listings.adminLog, a)
	return nil
}

// firstPhoto é a URL da primeira foto, ou vazio sem fotos.
func firstPhoto(photos []string) string {
	if len(photos) == 0 {
		return ""
	}
	return photos[0]
}
