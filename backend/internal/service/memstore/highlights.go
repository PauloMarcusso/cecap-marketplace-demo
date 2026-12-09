package memstore

import (
	"context"
	"slices"
	"sort"
	"sync"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
)

// Highlights espelha o repository.HighlightRepo (unicidade da revisão, ErrStatusChanged,
// o apagar só do que nunca foi ao ar, o JOIN com neighborhoods).
type Highlights struct {
	mu    sync.Mutex
	users *Users
	hoods *Neighborhoods
	byID  map[uuid.UUID]domain.Highlight
	// log é onde as ações do admin entram no histórico (que mora nos anúncios); sem ele,
	// as ações do admin falham.
	log    *Listings
	notice domain.HighlightPriceNotice
}

func NewHighlights(users *Users, hoods *Neighborhoods) *Highlights {
	s := &Highlights{users: users, hoods: hoods, byID: map[uuid.UUID]domain.Highlight{},
		notice: domain.HighlightPriceNotice{Mode: domain.PriceFree, Text: "Por enquanto, divulgar no bairro é gratuito."}}
	if users != nil {
		users.mu.Lock()
		users.highlights = s // a exclusão de conta leva os destaques
		users.mu.Unlock()
	}
	return s
}

// WithAdminLog liga as ações do admin ao histórico gravado nos anúncios (o que
// memstore.AdminActions lê).
func (s *Highlights) WithAdminLog(l *Listings) *Highlights {
	s.log = l
	return s
}

func (s *Highlights) Create(ctx context.Context, h domain.Highlight) error {
	if _, err := s.users.GetByID(ctx, h.UserID); err != nil {
		return repository.ErrInvalidReference
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hoods != nil {
		if _, ok := s.hoods.byID(h.NeighborhoodID); !ok {
			return repository.ErrInvalidReference
		}
	}
	if h.RevisionOf != nil {
		parent, ok := s.byID[*h.RevisionOf]
		if !ok {
			return repository.ErrInvalidReference
		}
		if parent.Status != domain.HighlightApproved {
			return repository.ErrStatusChanged
		}
		for _, o := range s.byID {
			if o.RevisionOf != nil && *o.RevisionOf == *h.RevisionOf {
				return repository.ErrDuplicate
			}
		}
	}
	h.Revision = nil
	h.Photos = slices.Clone(h.Photos)
	if h.Photos == nil {
		h.Photos = []string{}
	}
	s.byID[h.ID] = h
	return nil
}

// view faz o papel do LEFT JOIN com neighborhoods e do carregamento da revisão. Chamado
// com s.mu travado.
func (s *Highlights) view(h domain.Highlight) domain.Highlight {
	h.NeighborhoodName, h.NeighborhoodKind = nil, nil
	if s.hoods != nil {
		if n, ok := s.hoods.byID(h.NeighborhoodID); ok {
			name, kind := n.Name, n.Kind
			h.NeighborhoodName, h.NeighborhoodKind = &name, &kind
		}
	}
	h.Photos = slices.Clone(h.Photos)
	h.Revision = nil
	if h.RevisionOf == nil {
		for _, o := range s.byID {
			if o.RevisionOf != nil && *o.RevisionOf == h.ID {
				r := s.view(o)
				h.Revision = &r
			}
		}
	}
	return h
}

func (s *Highlights) GetByID(_ context.Context, id uuid.UUID) (domain.Highlight, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.byID[id]
	if !ok {
		return domain.Highlight{}, repository.ErrNotFound
	}
	return s.view(h), nil
}

func (s *Highlights) ListByOwner(_ context.Context, ownerID uuid.UUID) ([]domain.Highlight, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []domain.Highlight{}
	for _, h := range s.byID {
		if h.UserID == ownerID && h.RevisionOf == nil {
			out = append(out, s.view(h))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID.String() < out[j].ID.String()
	})
	return out, nil
}

func (s *Highlights) Update(_ context.Context, h domain.Highlight, from domain.HighlightStatus) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.byID[h.ID]
	if !ok {
		return repository.ErrNotFound
	}
	if cur.Status != from {
		return repository.ErrStatusChanged
	}
	cur.Status, cur.Title, cur.Summary, cur.Location = h.Status, h.Title, h.Summary, h.Location
	cur.TicketPrice, cur.Description, cur.LinkURL = h.TicketPrice, h.Description, h.LinkURL
	cur.StartsAt, cur.EndsAt, cur.ShowFrom = h.StartsAt, h.EndsAt, h.ShowFrom
	cur.NeighborhoodID = h.NeighborhoodID
	cur.RulesAcceptedAt, cur.RulesVersion = h.RulesAcceptedAt, h.RulesVersion
	cur.SubmittedAt, cur.RejectionReason, cur.UpdatedAt = h.SubmittedAt, h.RejectionReason, h.UpdatedAt
	s.byID[h.ID] = cur
	return nil
}

// photosEditable espelha a guarda de situação das fotos no repositório. Chamado com s.mu
// travado.
func photosEditable(h domain.Highlight) bool {
	switch h.Status {
	case domain.HighlightDraft, domain.HighlightPending, domain.HighlightRejected:
		return true
	}
	return false
}

func (s *Highlights) SetBanner(_ context.Context, id uuid.UUID, url string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.byID[id]
	if !ok {
		return repository.ErrNotFound
	}
	if !photosEditable(h) {
		return repository.ErrStatusChanged
	}
	h.BannerPhoto, h.UpdatedAt = &url, time.Now() // o updated_at = NOW() do repositório
	s.byID[id] = h
	return nil
}

func (s *Highlights) AppendPhotos(_ context.Context, id uuid.UUID, urls []string, max int) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.byID[id]
	if !ok {
		return false, repository.ErrNotFound
	}
	if !photosEditable(h) {
		return false, repository.ErrStatusChanged
	}
	if len(h.Photos)+len(urls) > max {
		return false, nil
	}
	h.Photos, h.UpdatedAt = append(slices.Clone(h.Photos), urls...), time.Now()
	s.byID[id] = h
	return true, nil
}

func (s *Highlights) RemovePhoto(_ context.Context, id uuid.UUID, url string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.byID[id]
	if !ok {
		return false, repository.ErrNotFound
	}
	if !photosEditable(h) {
		return false, repository.ErrStatusChanged
	}
	i := slices.Index(h.Photos, url)
	if i < 0 {
		return false, nil
	}
	h.Photos, h.UpdatedAt = slices.Delete(slices.Clone(h.Photos), i, i+1), time.Now()
	s.byID[id] = h
	return true, nil
}

func (s *Highlights) End(_ context.Context, id uuid.UUID, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.byID[id]
	if !ok {
		return repository.ErrNotFound
	}
	if h.Status.Final() {
		return repository.ErrStatusChanged
	}
	h.Status, h.EndedAt, h.UpdatedAt = domain.HighlightEnded, &at, at
	s.byID[id] = h
	s.dropRevisionOf(id)
	return nil
}

func (s *Highlights) Delete(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.byID[id]
	if !ok {
		return repository.ErrNotFound
	}
	if h.WentLive() {
		return repository.ErrConflict
	}
	delete(s.byID, id)
	s.dropRevisionOf(id) // o ON DELETE CASCADE
	return nil
}

func (s *Highlights) dropRevisionOf(id uuid.UUID) {
	for k, o := range s.byID {
		if o.RevisionOf != nil && *o.RevisionOf == id {
			delete(s.byID, k)
		}
	}
}

// EndExpired espelha o HighlightRepo.EndExpired: encerra os aprovados com live_until <= now,
// descarta a revisão de cada um e devolve os arquivos que só as revisões usavam.
func (s *Highlights) EndExpired(_ context.Context, now time.Time) (int64, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	files := []string{}
	for id, h := range s.byID {
		if h.RevisionOf != nil || h.Status != domain.HighlightApproved || h.LiveUntil == nil || h.LiveUntil.After(now) {
			continue
		}
		kept := map[string]bool{}
		if h.BannerPhoto != nil {
			kept[*h.BannerPhoto] = true
		}
		for _, p := range h.Photos {
			kept[p] = true
		}
		for rid, r := range s.byID {
			if r.RevisionOf == nil || *r.RevisionOf != id {
				continue
			}
			if r.BannerPhoto != nil && !kept[*r.BannerPhoto] {
				files = append(files, *r.BannerPhoto)
			}
			for _, p := range r.Photos {
				if !kept[p] {
					files = append(files, p)
				}
			}
			delete(s.byID, rid)
		}
		at := now
		h.Status, h.EndedAt, h.UpdatedAt = domain.HighlightEnded, &at, now
		s.byID[id] = h
		n++
	}
	return n, files, nil
}

// dropUserData apaga os destaques da conta (e as revisões), como o ON DELETE CASCADE, e
// devolve os arquivos deles. O histórico do admin sobre eles perde só o target_id (o título
// fica), como no UserRepo.Delete.
func (s *Highlights) dropUserData(userID uuid.UUID) []string {
	s.mu.Lock()
	files := []string{}
	gone := map[uuid.UUID]bool{}
	for id, h := range s.byID {
		if h.UserID != userID {
			continue
		}
		gone[id] = true
		if h.BannerPhoto != nil {
			files = append(files, *h.BannerPhoto)
		}
		files = append(files, h.Photos...)
		delete(s.byID, id)
	}
	s.mu.Unlock()
	if s.log != nil && len(gone) > 0 {
		s.log.mu.Lock()
		for i := range s.log.adminLog {
			a := &s.log.adminLog[i]
			if a.TargetType == domain.TargetHighlight && a.TargetID != nil && gone[*a.TargetID] {
				a.TargetID = nil
			}
		}
		s.log.mu.Unlock()
	}
	return files
}
