package memstore

import (
	"context"
	"errors"
	"math/rand"
	"slices"
	"sort"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
)

var errNoAdminLog = errors.New("memstore: Highlights sem histórico (WithAdminLog)")

func (s *Highlights) ListPending(_ context.Context) ([]domain.Highlight, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []domain.Highlight{}
	for _, h := range s.byID {
		if h.Status == domain.HighlightPending {
			out = append(out, s.view(h))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch {
		case a.SubmittedAt == nil && b.SubmittedAt != nil:
			return false
		case a.SubmittedAt != nil && b.SubmittedAt == nil:
			return true
		case a.SubmittedAt != nil && !a.SubmittedAt.Equal(*b.SubmittedAt):
			return a.SubmittedAt.Before(*b.SubmittedAt)
		case !a.CreatedAt.Equal(b.CreatedAt):
			return a.CreatedAt.Before(b.CreatedAt)
		}
		return a.ID.String() < b.ID.String()
	})
	return out, nil
}

func (s *Highlights) ListApproved(_ context.Context) ([]domain.Highlight, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []domain.Highlight{}
	for _, h := range s.byID {
		if h.Status == domain.HighlightApproved && h.RevisionOf == nil {
			out = append(out, s.view(h))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].LiveUntil, out[j].LiveUntil // aprovado sempre tem fim
		if a != nil && b != nil && !a.Equal(*b) {
			return a.Before(*b)
		}
		return out[i].ID.String() < out[j].ID.String()
	})
	return out, nil
}

// pendingTarget confere a situação do pedido id para aprovar ou recusar e que é a versão
// que o admin viu (seen), como o lockForAdmin e o pendingSeen do repositório. Chamado com
// s.mu travado.
func (s *Highlights) pendingTarget(id uuid.UUID, seen time.Time) (domain.Highlight, *domain.Highlight, error) {
	h, ok := s.byID[id]
	if !ok {
		return h, nil, repository.ErrNotFound
	}
	var parent *domain.Highlight
	if h.RevisionOf != nil {
		p, ok := s.byID[*h.RevisionOf]
		if !ok {
			return h, nil, repository.ErrNotFound
		}
		parent = &p
	}
	if h.Status != domain.HighlightPending || parent != nil && parent.Status != domain.HighlightApproved {
		return h, nil, repository.ErrStatusChanged
	}
	if !h.UpdatedAt.Equal(seen) {
		return h, nil, repository.ErrStatusChanged
	}
	return h, parent, nil
}

// record grava a no histórico, como o INSERT com a FK do admin. Chamado com s.mu travado.
func (s *Highlights) record(ctx context.Context, a domain.AdminAction) error {
	if s.log == nil {
		return errNoAdminLog
	}
	if a.AdminID != nil {
		if _, err := s.users.GetByID(ctx, *a.AdminID); err != nil {
			return repository.ErrInvalidReference
		}
	}
	s.log.mu.Lock()
	defer s.log.mu.Unlock()
	s.log.adminLog = append(s.log.adminLog, a)
	return nil
}

// checkSlots é a conferência de vaga do repositório, sobre os dados em memória. Chamado
// com s.mu travado.
func (s *Highlights) checkSlots(ctx context.Context, hood uuid.UUID, exclude []uuid.UUID, checkFrom, until time.Time, limit int) error {
	nbrs := []uuid.UUID{}
	if s.hoods != nil {
		var err error
		if nbrs, err = s.hoods.Neighbors(ctx, hood); err != nil {
			return err
		}
	}
	for _, id := range append([]uuid.UUID{hood}, nbrs...) {
		shown := []uuid.UUID{id}
		if s.hoods != nil {
			more, err := s.hoods.Neighbors(ctx, id)
			if err != nil {
				return err
			}
			shown = append(shown, more...)
		}
		var periods []domain.HighlightPeriod
		for _, h := range s.byID {
			if h.Status != domain.HighlightApproved || h.RevisionOf != nil || slices.Contains(exclude, h.ID) ||
				!slices.Contains(shown, h.NeighborhoodID) {
				continue
			}
			periods = append(periods, domain.HighlightPeriod{From: h.LiveFrom, Until: h.LiveUntil})
		}
		if domain.MaxConcurrent(periods, checkFrom, until) >= limit {
			n := domain.Neighborhood{ID: id}
			if s.hoods != nil {
				n, _ = s.hoods.byID(id)
			}
			return &repository.NoSlotError{Neighborhood: n}
		}
	}
	return nil
}

func (s *Highlights) Approve(ctx context.Context, a repository.HighlightApproval) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, parent, err := s.pendingTarget(a.ID, a.UpdatedAt)
	if err != nil {
		return err
	}
	from, until, check, err := a.Period(s.view(h))
	if err != nil {
		return err
	}
	exclude := []uuid.UUID{h.ID}
	if parent != nil {
		exclude = append(exclude, parent.ID)
	}
	if err := s.checkSlots(ctx, h.NeighborhoodID, exclude, check, until, a.Limit); err != nil {
		return err
	}
	action := a.Action
	action.TargetLabel = h.Title
	if err := s.record(ctx, action); err != nil {
		return err
	}
	at := a.Action.CreatedAt
	approved := h
	if parent != nil {
		approved = *parent
		approved.Title, approved.Summary, approved.Location, approved.TicketPrice = h.Title, h.Summary, h.Location, h.TicketPrice
		approved.Description, approved.LinkURL = h.Description, h.LinkURL
		approved.StartsAt, approved.EndsAt, approved.ShowFrom = h.StartsAt, h.EndsAt, h.ShowFrom
		approved.NeighborhoodID, approved.BannerPhoto, approved.Photos = h.NeighborhoodID, h.BannerPhoto, slices.Clone(h.Photos)
		approved.RulesAcceptedAt, approved.RulesVersion, approved.SubmittedAt = h.RulesAcceptedAt, h.RulesVersion, h.SubmittedAt
		delete(s.byID, h.ID)
	}
	approved.Status, approved.RejectionReason = domain.HighlightApproved, ""
	approved.ApprovedAt, approved.ApprovedBy, approved.LiveFrom, approved.LiveUntil = &at, a.Action.AdminID, &from, &until
	approved.UpdatedAt = at
	s.byID[approved.ID] = approved
	return nil
}

func (s *Highlights) Reject(ctx context.Context, id uuid.UUID, seen time.Time, a domain.AdminAction) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, _, err := s.pendingTarget(id, seen)
	if err != nil {
		return err
	}
	a.TargetLabel = h.Title
	if err := s.record(ctx, a); err != nil {
		return err
	}
	h.Status, h.RejectionReason, h.UpdatedAt = domain.HighlightRejected, a.Reason, a.CreatedAt
	s.byID[id] = h
	return nil
}

func (s *Highlights) Remove(ctx context.Context, id uuid.UUID, a domain.AdminAction) (*domain.Highlight, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.byID[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	if h.Status != domain.HighlightApproved || h.RevisionOf != nil {
		return nil, repository.ErrStatusChanged
	}
	if err := s.record(ctx, a); err != nil {
		return nil, err
	}
	at := a.CreatedAt
	h.Status, h.EndedAt, h.UpdatedAt = domain.HighlightRemoved, &at, at
	s.byID[id] = h
	var gone *domain.Highlight
	for k, o := range s.byID {
		if o.RevisionOf != nil && *o.RevisionOf == id {
			g := o
			gone = &g
			delete(s.byID, k)
		}
	}
	return gone, nil
}

func (s *Highlights) PriceNotice(context.Context) (domain.HighlightPriceNotice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.notice, nil
}

func (s *Highlights) SetPriceNotice(ctx context.Context, n domain.HighlightPriceNotice, a domain.AdminAction) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.record(ctx, a); err != nil {
		return err
	}
	s.notice = n
	return nil
}

func (s *Highlights) ListLive(ctx context.Context, now time.Time, hoods []uuid.UUID, limit int) ([]domain.Highlight, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []domain.Highlight{}
	for _, h := range s.byID {
		if !h.LiveAt(now) || (hoods != nil && !slices.Contains(hoods, h.NeighborhoodID)) {
			continue
		}
		if owner, err := s.users.GetByID(ctx, h.UserID); err != nil || owner.SuspendedAt != nil {
			continue
		}
		out = append(out, s.view(h))
	}
	rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	if limit < 0 {
		limit = 0
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
