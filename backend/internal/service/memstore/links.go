package memstore

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
)

// Links espelha o repository.LinkRepo: Replace confere o intervalo e troca o link sob a
// mesma trava; ConsumeEmailConfirmation gasta o link e confirma o dono juntos;
// ConsumePasswordReset troca a senha e apaga os links de redefinição do dono juntos.
type Links struct {
	mu    sync.Mutex
	users *Users
	links []domain.OneTimeLink
}

// NewLinks precisa dos usuários para confirmar o e-mail ao consumir o link.
func NewLinks(users *Users) *Links {
	l := &Links{users: users}
	users.mu.Lock()
	users.links = l
	users.mu.Unlock()
	return l
}

// dropUnused apaga os links ainda não usados do usuário e tipo.
func (s *Links) dropUnused(userID uuid.UUID, kind domain.LinkKind) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.links[:0]
	for _, l := range s.links {
		if l.UserID == userID && l.Kind == kind && l.UsedAt == nil {
			continue
		}
		kept = append(kept, l)
	}
	s.links = kept
}

// dropAll apaga todos os links do usuário (o ON DELETE CASCADE de one_time_links).
func (s *Links) dropAll(userID uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.links[:0]
	for _, l := range s.links {
		if l.UserID != userID {
			kept = append(kept, l)
		}
	}
	s.links = kept
}

func (s *Links) Replace(ctx context.Context, l domain.OneTimeLink, minGap time.Duration) error {
	return s.replace(ctx, l, minGap, nil)
}

// ReplaceByAdmin é o Replace com o registro do admin, como o repository.LinkRepo: as
// recusas vêm antes de mudar qualquer coisa, inclusive a do admin que não existe (a FK).
func (s *Links) ReplaceByAdmin(ctx context.Context, l domain.OneTimeLink, minGap time.Duration, a domain.AdminAction) error {
	var label string
	err := s.replace(ctx, l, minGap, func(u domain.User) error {
		if a.AdminID != nil {
			if _, err := s.users.GetByID(ctx, *a.AdminID); err != nil {
				return repository.ErrInvalidReference
			}
		}
		label = repository.UserLabel(u.Name, u.Email)
		return nil
	})
	if err != nil {
		return err
	}
	a.TargetLabel = label
	s.users.mu.Lock()
	listings := s.users.listings
	s.users.mu.Unlock()
	listings.log(a) // depois de soltar a trava dos links: a ordem do memstore é anúncios, depois o resto
	return nil
}

// DiscardAdminResend espelha o repository.LinkRepo: apaga o link não usado e registra a ação.
func (s *Links) DiscardAdminResend(ctx context.Context, linkID uuid.UUID, a domain.AdminAction) error {
	if a.TargetID == nil {
		return repository.ErrNotFound
	}
	u, err := s.users.GetByID(ctx, *a.TargetID)
	if err != nil {
		return err
	}
	s.mu.Lock()
	kept := s.links[:0]
	for _, l := range s.links {
		if l.ID == linkID && l.UsedAt == nil {
			continue
		}
		kept = append(kept, l)
	}
	s.links = kept
	s.mu.Unlock()
	a.TargetLabel = repository.UserLabel(u.Name, u.Email)
	s.users.mu.Lock()
	listings := s.users.listings
	s.users.mu.Unlock()
	listings.log(a)
	return nil
}

// replace troca o link sob a trava; check (opcional) roda depois das recusas do Replace e
// antes de mudar qualquer coisa.
func (s *Links) replace(ctx context.Context, l domain.OneTimeLink, minGap time.Duration, check func(domain.User) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, err := s.users.GetByID(ctx, l.UserID)
	if err != nil {
		return err
	}
	if l.Kind == domain.LinkEmailConfirmation && u.EmailConfirmedAt != nil {
		return repository.ErrAlreadyConfirmed
	}
	if minGap > 0 {
		for _, old := range s.links {
			if old.UserID == l.UserID && old.Kind == l.Kind && old.CreatedAt.After(l.CreatedAt.Add(-minGap)) {
				return repository.ErrConflict
			}
		}
	}
	if check != nil {
		if err := check(u); err != nil {
			return err
		}
	}
	kept := s.links[:0]
	for _, old := range s.links {
		if old.UserID == l.UserID && old.Kind == l.Kind && old.UsedAt == nil {
			continue
		}
		kept = append(kept, old)
	}
	s.links = append(kept, l)
	return nil
}

func (s *Links) ConsumeEmailConfirmation(ctx context.Context, tokenHash string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, l := range s.links {
		if l.Kind == domain.LinkEmailConfirmation && l.TokenHash == tokenHash && l.UsedAt == nil && now.Before(l.ExpiresAt) {
			if err := s.users.ConfirmEmail(ctx, l.UserID, now); err != nil {
				return err // link continua válido, como no rollback do Postgres
			}
			used := now
			s.links[i].UsedAt = &used
			return nil
		}
	}
	return repository.ErrNotFound
}

// ConsumeEmailChange espelha o repository.LinkRepo: troca o e-mail do dono (já confirmado) e
// apaga os links dele de troca, de confirmação e de redefinição, ou não muda nada.
func (s *Links) ConsumeEmailChange(_ context.Context, tokenHash string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.links {
		if l.Kind == domain.LinkEmailChange && l.TokenHash == tokenHash && l.UsedAt == nil && now.Before(l.ExpiresAt) {
			if err := s.users.setEmail(l.UserID, l.NewEmail, now); err != nil {
				return err
			}
			kept := s.links[:0]
			for _, old := range s.links {
				if old.UserID != l.UserID { // os links do usuário são só desses três tipos
					kept = append(kept, old)
				}
			}
			s.links = kept
			return nil
		}
	}
	return repository.ErrNotFound
}

func (s *Links) ConsumePasswordReset(_ context.Context, tokenHash, passwordHash string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.links {
		if l.Kind == domain.LinkPasswordReset && l.TokenHash == tokenHash && l.UsedAt == nil && now.Before(l.ExpiresAt) {
			if err := s.users.setPassword(l.UserID, passwordHash, now); err != nil {
				return err
			}
			kept := s.links[:0]
			for _, old := range s.links {
				if old.UserID == l.UserID && (old.Kind == domain.LinkPasswordReset || old.Kind == domain.LinkEmailChange) {
					continue
				}
				kept = append(kept, old)
			}
			s.links = kept
			return nil
		}
	}
	return repository.ErrNotFound
}

// DeleteExpired apaga os links vencidos (expires_at <= now), usados ou não.
func (s *Links) DeleteExpired(_ context.Context, now time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	kept := s.links[:0]
	for _, l := range s.links {
		if !l.ExpiresAt.After(now) {
			n++
			continue
		}
		kept = append(kept, l)
	}
	s.links = kept
	return n, nil
}

// All devolve uma cópia dos links guardados (para os testes conferirem o que foi gravado).
func (s *Links) All() []domain.OneTimeLink {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]domain.OneTimeLink(nil), s.links...)
}
