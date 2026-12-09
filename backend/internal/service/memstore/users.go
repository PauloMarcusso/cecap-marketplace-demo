package memstore

import (
	"context"
	"sync"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
)

type Users struct {
	mu    sync.Mutex
	byID  map[uuid.UUID]domain.User
	hoods *Neighborhoods // nil = sem bairros: os anúncios ficam sem nome de bairro
	links *Links         // ligado pelo NewLinks; a troca de senha apaga os links de redefinição
	// listings é ligado pelo NewListings: o histórico do admin mora lá, e a suspensão grava
	// o registro dela nele.
	listings *Listings
	// highlights é ligado pelo NewHighlights; a exclusão de conta apaga os destaques.
	highlights *Highlights
}

func NewUsers() *Users { return &Users{byID: map[uuid.UUID]domain.User{}} }

// NewUsersIn liga os usuários aos bairros, para os anúncios trazerem o nome do bairro
// (o LEFT JOIN do repositório).
func NewUsersIn(n *Neighborhoods) *Users {
	return &Users{byID: map[uuid.UUID]domain.User{}, hoods: n}
}

func (s *Users) Create(_ context.Context, u domain.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.byID {
		if existing.Email == u.Email {
			return repository.ErrDuplicate
		}
	}
	s.byID[u.ID] = u
	return nil
}

func (s *Users) GetByEmail(_ context.Context, email string) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.byID {
		if u.Email == email {
			return s.withHood(u), nil
		}
	}
	return domain.User{}, repository.ErrNotFound
}

func (s *Users) GetByID(_ context.Context, id uuid.UUID) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.byID[id]
	if !ok {
		return domain.User{}, repository.ErrNotFound
	}
	return s.withHood(u), nil
}

func (s *Users) AccountState(_ context.Context, id uuid.UUID) (domain.AccountState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.byID[id]
	if !ok {
		return domain.AccountState{}, repository.ErrNotFound
	}
	return domain.AccountState{IsAdmin: u.IsAdmin, SuspendedAt: u.SuspendedAt}, nil
}

// withHood faz o papel do LEFT JOIN com neighborhoods do repositório.
func (s *Users) withHood(u domain.User) domain.User {
	u.NeighborhoodName, u.NeighborhoodKind = nil, nil
	if u.NeighborhoodID != nil && s.hoods != nil {
		if h, ok := s.hoods.byID(*u.NeighborhoodID); ok {
			name, kind := h.Name, h.Kind
			u.NeighborhoodName, u.NeighborhoodKind = &name, &kind
		}
	}
	return u
}

func (s *Users) ConfirmEmail(_ context.Context, id uuid.UUID, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.byID[id]
	if !ok {
		return repository.ErrNotFound
	}
	if u.EmailConfirmedAt == nil {
		u.EmailConfirmedAt = &at
		s.byID[id] = u
	}
	return nil
}

// UpdateProfile grava só nome, telefone, WhatsApp e complemento.
func (s *Users) UpdateProfile(_ context.Context, u domain.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.byID[u.ID]
	if !ok {
		return repository.ErrNotFound
	}
	cur.Name, cur.Phone, cur.WhatsApp, cur.Complement = u.Name, u.Phone, u.WhatsApp, u.Complement
	s.byID[u.ID] = cur
	return nil
}

// ChangePassword grava a senha e apaga os links de redefinição pendentes, como o
// repository.UserRepo. A trava dos links vem depois da dos usuários ser solta, na mesma
// ordem do Links.ConsumePasswordReset (links, depois usuários) sem nunca segurar as duas.
func (s *Users) ChangePassword(_ context.Context, id uuid.UUID, passwordHash string, at time.Time) error {
	if err := s.setPassword(id, passwordHash, at); err != nil {
		return err
	}
	s.mu.Lock()
	links := s.links
	s.mu.Unlock()
	if links != nil {
		links.dropUnused(id, domain.LinkPasswordReset)
		links.dropUnused(id, domain.LinkEmailChange)
	}
	return nil
}

// setPassword grava a senha nova e a data da troca (o UPDATE do LinkRepo.ConsumePasswordReset).
func (s *Users) setPassword(id uuid.UUID, hash string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.byID[id]
	if !ok {
		return repository.ErrNotFound
	}
	u.PasswordHash, u.PasswordChangedAt = hash, &at
	s.byID[id] = u
	return nil
}

// setEmail troca o e-mail e o confirma (o UPDATE do LinkRepo.ConsumeEmailChange); e-mail de
// outra conta é repository.ErrDuplicate, como o índice único.
func (s *Users) setEmail(id uuid.UUID, email string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.byID[id]
	if !ok {
		return repository.ErrNotFound
	}
	for other, o := range s.byID {
		if other != id && o.Email == email {
			return repository.ErrDuplicate
		}
	}
	u.Email, u.EmailConfirmedAt = email, &at
	s.byID[id] = u
	return nil
}

// SetAdmin é um atalho de teste (em produção: UPDATE users SET is_admin = true).
func (s *Users) SetAdmin(id uuid.UUID, admin bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.byID[id]
	u.IsAdmin = admin
	s.byID[id] = u
}

// Edit é um atalho de teste para mudar um usuário já gravado (por exemplo, tirar um item
// do cadastro de uma conta antiga).
func (s *Users) Edit(id uuid.UUID, edit func(*domain.User)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.byID[id]
	edit(&u)
	s.byID[id] = u
}

// Owners devolve nome e e-mail dos usuários pedidos, como o repository.UserRepo.
func (s *Users) Owners(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.ListingOwner, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[uuid.UUID]domain.ListingOwner{}
	for _, id := range ids {
		if u, ok := s.byID[id]; ok {
			out[id] = domain.ListingOwner{Name: u.Name, Email: u.Email}
		}
	}
	return out, nil
}

// Suspend suspende a conta e grava o registro do admin, como o repository.UserRepo. A
// trava dos usuários é solta antes de gravar o registro (a ordem do memstore é anúncios,
// depois usuários); as checagens vêm antes de mudar qualquer coisa.
func (s *Users) Suspend(_ context.Context, a domain.AdminAction) error {
	return s.setSuspension(a, true)
}

// Reactivate tira a suspensão e grava o registro, como o repository.UserRepo.
func (s *Users) Reactivate(_ context.Context, a domain.AdminAction) error {
	return s.setSuspension(a, false)
}

func (s *Users) setSuspension(a domain.AdminAction, suspend bool) error {
	if a.TargetID == nil {
		return repository.ErrNotFound
	}
	s.mu.Lock()
	u, ok := s.byID[*a.TargetID]
	if !ok {
		s.mu.Unlock()
		return repository.ErrNotFound
	}
	if (u.SuspendedAt != nil) == suspend {
		s.mu.Unlock()
		return repository.ErrConflict
	}
	if suspend && u.IsAdmin {
		s.mu.Unlock()
		return repository.ErrTargetIsAdmin
	}
	if a.AdminID != nil {
		if _, ok := s.byID[*a.AdminID]; !ok {
			s.mu.Unlock()
			return repository.ErrInvalidReference // a FK de admin_actions.admin_id
		}
	}
	if suspend {
		at := a.CreatedAt
		u.SuspendedAt, u.SuspensionReason = &at, a.Reason
	} else {
		u.SuspendedAt, u.SuspensionReason = nil, ""
	}
	s.byID[u.ID] = u
	listings := s.listings
	s.mu.Unlock()

	a.TargetLabel = repository.UserLabel(u.Name, u.Email)
	if listings != nil {
		listings.mu.Lock()
		listings.adminLog = append(listings.adminLog, a)
		listings.mu.Unlock()
	}
	return nil
}

// peek lê a conta sem passar pela porta UserStore (o JOIN que o repositório faz).
func (s *Users) peek(id uuid.UUID) (domain.User, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.byID[id]
	return u, ok
}

// isSuspended diz se a conta está suspensa (o JOIN do anúncio com users). Conta que não
// existe não está.
func (s *Users) isSuspended(id uuid.UUID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.byID[id]
	return ok && u.SuspendedAt != nil
}

// Delete apaga a conta e o que é dela, como o repository.UserRepo.Delete: anúncios (com as
// fotos devolvidas), links, denúncias feitas por ela; as denúncias dos outros sobre os
// anúncios dela ficam soltas (as abertas viram apagado_pelo_dono) e o histórico do admin
// perde só o target_id e o admin_id. A ordem das travas é a do memstore: anúncios, depois
// usuários.
func (s *Users) Delete(_ context.Context, id uuid.UUID) ([]string, error) {
	s.mu.Lock()
	listings, links, highlights := s.listings, s.links, s.highlights
	s.mu.Unlock()
	photos, err := func() ([]string, error) {
		if listings != nil {
			listings.mu.Lock()
			defer listings.mu.Unlock()
		}
		return s.deleteLocked(id, listings)
	}()
	if err != nil {
		return nil, err
	}
	// Fora das travas dos usuários e dos anúncios: os links seguram a deles e depois chamam
	// os usuários, e o histórico dos destaques mora nos anúncios.
	if links != nil {
		links.dropAll(id)
	}
	if highlights != nil {
		photos = append(photos, highlights.dropUserData(id)...)
	}
	return photos, nil
}

func (s *Users) deleteLocked(id uuid.UUID, listings *Listings) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.byID[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	if u.IsAdmin {
		admins := 0
		for _, o := range s.byID {
			if o.IsAdmin {
				admins++
			}
		}
		if admins <= 1 {
			return nil, repository.ErrLastAdmin
		}
	}
	photos := []string{}
	if listings != nil {
		photos = listings.dropUserData(id)
	}
	delete(s.byID, id)
	return photos, nil
}

// hoodOf é o bairro atual do usuário (false se não existe ou não tem bairro).
func (s *Users) hoodOf(id uuid.UUID) (uuid.UUID, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.byID[id]
	if !ok || u.NeighborhoodID == nil {
		return uuid.Nil, false
	}
	return *u.NeighborhoodID, true
}

// ChangeNeighborhood espelha o repository.UserRepo.ChangeNeighborhood: as checagens vêm
// antes de mudar qualquer coisa, e a ordem das travas é a do memstore (anúncios, depois
// usuários).
func (s *Users) ChangeNeighborhood(_ context.Context, c repository.NeighborhoodChange) error {
	s.mu.Lock()
	listings := s.listings
	s.mu.Unlock()
	if listings != nil {
		listings.mu.Lock()
		defer listings.mu.Unlock()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.byID[c.UserID]
	if !ok {
		return repository.ErrNotFound
	}
	if c.Action != nil && c.Action.AdminID != nil {
		if _, ok := s.byID[*c.Action.AdminID]; !ok {
			return repository.ErrInvalidReference
		}
	}
	moved := u.NeighborhoodID == nil || *u.NeighborhoodID != c.NeighborhoodID
	if moved && c.Cooldown > 0 && u.NeighborhoodChangedAt != nil && c.At.Before(u.NeighborhoodChangedAt.Add(c.Cooldown)) {
		return &repository.CooldownError{Until: u.NeighborhoodChangedAt.Add(c.Cooldown)}
	}
	u.CEP, u.Street, u.Number = c.CEP, c.Street, c.Number
	u.Neighborhood, u.City, u.State = c.Neighborhood, c.City, c.State
	id := c.NeighborhoodID
	u.NeighborhoodID = &id
	if moved {
		u.Complement = ""
	}
	if moved && c.Cooldown > 0 {
		at := c.At
		u.NeighborhoodChangedAt = &at
	}
	s.byID[u.ID] = u
	if listings != nil {
		if moved && c.MoveListings != nil && *c.MoveListings {
			for lid, l := range listings.byID {
				if l.UserID == c.UserID {
					l.NeighborhoodID = &id
					listings.byID[lid] = l
				}
			}
		}
		if c.Action != nil {
			a := *c.Action
			a.TargetLabel = repository.UserLabel(u.Name, u.Email)
			listings.adminLog = append(listings.adminLog, a)
		}
	}
	return nil
}
