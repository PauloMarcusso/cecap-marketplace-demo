package memstore

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
)

// Listings espelha a semântica do repository.ListingRepo (filtros, ordem, paginação,
// ErrNotFound e o JOIN com neighborhoods para NeighborhoodName e NeighborhoodKind).
type Listings struct {
	mu    sync.Mutex
	users *Users
	byID  map[uuid.UUID]domain.Listing
	// adminLog são os registros gravados pelo RemoveByAdmin, junto com a remoção; o
	// AdminActions lê daqui (como o histórico e os anúncios moram no mesmo banco).
	adminLog []domain.AdminAction
	// reports são as denúncias (memstore.Reports lê e grava aqui), para a remoção pelo
	// admin resolvê-las junto, como na transação do repositório.
	reports []domain.Report
}

// errPeriodOnlyRent espelha a CHECK listings_price_period_only_rent do Postgres: todo
// aluguel tem período e só o aluguel tem.
var errPeriodOnlyRent = errors.New("memstore: viola listings_price_period_only_rent")

func checkPeriod(l domain.Listing) error {
	rent := l.Category == domain.CategoryRent ||
		(l.Category == domain.CategoryProperty && l.Purpose != nil && *l.Purpose == domain.PurposeRent)
	if rent != (l.Period != nil) {
		return errPeriodOnlyRent
	}
	if isProperty := l.Category == domain.CategoryProperty; isProperty != (l.Purpose != nil && l.PropertyType != nil) ||
		(!isProperty && (l.Purpose != nil || l.PropertyType != nil)) {
		return errPropertyFields
	}
	return nil
}

// errPropertyFields espelha a CHECK listings_property_fields: Imóveis exige finalidade e
// tipo, e as outras categorias não têm nenhum dos dois.
var errPropertyFields = errors.New("memstore: viola listings_property_fields")

func NewListings(users *Users) *Listings {
	l := &Listings{users: users, byID: map[uuid.UUID]domain.Listing{}}
	users.mu.Lock()
	users.listings = l
	users.mu.Unlock()
	return l
}

func (s *Listings) Create(_ context.Context, l domain.Listing) error {
	if err := checkPeriod(l); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[l.ID] = cloneListing(l)
	return nil
}

func (s *Listings) List(ctx context.Context, f repository.ListingFilter) ([]domain.Listing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := []domain.Listing{}
	for _, l := range s.byID {
		if f.Status != "" && l.Status != f.Status {
			continue
		}
		if f.Category != "" && l.Category != f.Category {
			continue
		}
		if f.Purpose != "" && (l.Purpose == nil || *l.Purpose != f.Purpose) {
			continue
		}
		if f.PropertyType != "" && (l.PropertyType == nil || *l.PropertyType != f.PropertyType) {
			continue
		}
		if f.UserID != nil && l.UserID != *f.UserID {
			continue
		}
		if len(f.NeighborhoodIDs) > 0 && (l.NeighborhoodID == nil || !slices.Contains(f.NeighborhoodIDs, *l.NeighborhoodID)) {
			continue
		}
		if !matchesWords(l, f.Words) {
			continue
		}
		if f.HideSuspendedOwners && s.users.isSuspended(l.UserID) {
			continue
		}
		result = append(result, l)
	}
	first := func(l domain.Listing) bool {
		return f.NeighborhoodFirst != nil && l.NeighborhoodID != nil && *l.NeighborhoodID == *f.NeighborhoodFirst
	}
	sort.Slice(result, func(i, j int) bool {
		if fi, fj := first(result[i]), first(result[j]); fi != fj {
			return fi
		}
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
		result[i] = s.withHood(ctx, cloneListing(result[i]))
	}
	return result, nil
}

func (s *Listings) GetByID(ctx context.Context, id uuid.UUID) (domain.Listing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.byID[id]
	if !ok {
		return domain.Listing{}, repository.ErrNotFound
	}
	return s.withHood(ctx, cloneListing(l)), nil
}

func (s *Listings) SellerOf(_ context.Context, userID uuid.UUID) (domain.ListingSeller, error) {
	u, ok := s.users.peek(userID)
	if !ok {
		return domain.ListingSeller{}, repository.ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, l := range s.byID {
		if l.UserID == userID && l.Status == domain.ListingActive {
			n++
		}
	}
	return domain.ListingSeller{
		FirstName: domain.FirstName(u.Name), MemberSince: u.CreatedAt.UTC().Format("2006-01"), ActiveListings: n,
	}, nil
}

func (s *Listings) Update(_ context.Context, l domain.Listing) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.byID[l.ID]; !ok {
		return repository.ErrNotFound
	}
	if err := checkPeriod(l); err != nil {
		return err
	}
	s.byID[l.ID] = cloneListing(l)
	return nil
}

// UpdateStatus troca só status e prazo, como o UPDATE do repositório.
func (s *Listings) UpdateStatus(_ context.Context, l domain.Listing, from domain.ListingStatus) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.byID[l.ID]
	if !ok {
		return repository.ErrNotFound
	}
	if cur.Status != from {
		return repository.ErrStatusChanged
	}
	cur.Status, cur.ExpiresAt, cur.ExpiryNotifiedAt = l.Status, l.ExpiresAt, l.ExpiryNotifiedAt
	s.byID[l.ID] = cur
	return nil
}

// UpdateDetails troca só os campos editáveis, como o UPDATE do repositório.
func (s *Listings) UpdateDetails(_ context.Context, l domain.Listing) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.byID[l.ID]
	if !ok {
		return repository.ErrNotFound
	}
	cur.Title, cur.Description, cur.Price, cur.Category, cur.Period = l.Title, l.Description, l.Price, l.Category, l.Period
	cur.Purpose, cur.PropertyType = l.Purpose, l.PropertyType
	cur.ContactPhone, cur.ContactWhatsApp, cur.ContactVisibility = l.ContactPhone, l.ContactWhatsApp, l.ContactVisibility
	if err := checkPeriod(cur); err != nil {
		return err
	}
	s.byID[l.ID] = cur
	return nil
}

// MoveToOwnerNeighborhood liga o anúncio ao bairro atual do dono, como o UPDATE do repositório.
func (s *Listings) MoveToOwnerNeighborhood(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.byID[id]
	if !ok {
		return repository.ErrNotFound
	}
	owner, ok := s.users.hoodOf(l.UserID)
	if !ok {
		return repository.ErrNotFound
	}
	l.NeighborhoodID = &owner
	s.byID[id] = l
	return nil
}

func (s *Listings) RemovePhoto(_ context.Context, id uuid.UUID, url string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.byID[id]
	if !ok || !slices.Contains(l.Photos, url) {
		return false, nil
	}
	l.Photos = slices.DeleteFunc(slices.Clone(l.Photos), func(p string) bool { return p == url })
	s.byID[id] = l
	return true, nil
}

func (s *Listings) AppendPhotos(_ context.Context, id uuid.UUID, urls []string, max int) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.byID[id]
	if !ok || len(l.Photos)+len(urls) > max {
		return false, nil
	}
	l.Photos = append(slices.Clone(l.Photos), urls...)
	s.byID[id] = l
	return true, nil
}

func (s *Listings) ReplacePhoto(_ context.Context, id uuid.UUID, old, url string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.byID[id]
	i := slices.Index(l.Photos, old)
	if !ok || i < 0 {
		return false, nil
	}
	l.Photos = slices.Clone(l.Photos)
	l.Photos[i] = url
	s.byID[id] = l
	return true, nil
}

func (s *Listings) Delete(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.byID[id]; !ok {
		return repository.ErrNotFound
	}
	delete(s.byID, id)
	// Como no Postgres: as abertas viram apagado_pelo_dono e todas ficam soltas.
	now := time.Now()
	for i := range s.reports {
		if r := &s.reports[i]; r.ListingID != nil && *r.ListingID == id && r.Status == domain.ReportOpen {
			r.Status, r.ResolvedAt = domain.ReportOwnerDeleted, &now
		}
	}
	s.detachReports(id)
	return nil
}

// detachReports espelha o ON DELETE SET NULL de listing_reports.listing_id. Chamado com
// s.mu travado.
func (s *Listings) detachReports(id uuid.UUID) {
	for i := range s.reports {
		if r := &s.reports[i]; r.ListingID != nil && *r.ListingID == id {
			r.ListingID = nil
		}
	}
}

// dropUserData apaga os anúncios do usuário e solta o resto que o cita, como o banco ao
// apagar a conta, e devolve as fotos dos anúncios. Chamado com s.mu travado.
func (s *Listings) dropUserData(userID uuid.UUID) []string {
	photos := []string{}
	mine := map[uuid.UUID]bool{}
	for lid, l := range s.byID {
		if l.UserID == userID {
			mine[lid] = true
			photos = append(photos, l.Photos...)
			delete(s.byID, lid)
		}
	}
	now := time.Now()
	kept := s.reports[:0]
	for _, r := range s.reports {
		if r.ReporterID == userID {
			continue // CASCADE: as denúncias que ela fez somem
		}
		if r.ListingID != nil && mine[*r.ListingID] {
			if r.Status == domain.ReportOpen {
				r.Status, r.ResolvedAt = domain.ReportOwnerDeleted, &now
			}
			r.ListingID = nil
		}
		if r.ListingOwnerID != nil && *r.ListingOwnerID == userID {
			r.ListingOwnerID = nil
		}
		if r.ResolvedBy != nil && *r.ResolvedBy == userID {
			r.ResolvedBy = nil
		}
		kept = append(kept, r)
	}
	s.reports = kept
	for i := range s.adminLog {
		a := &s.adminLog[i]
		if a.AdminID != nil && *a.AdminID == userID {
			a.AdminID = nil
		}
		if a.TargetID != nil && ((a.TargetType == domain.TargetUser && *a.TargetID == userID) ||
			(a.TargetType == domain.TargetListing && mine[*a.TargetID])) {
			a.TargetID = nil
			if a.TargetType == domain.TargetUser {
				a.TargetLabel = "Conta apagada"
			}
		}
	}
	return photos
}

// RemoveByAdmin apaga o anúncio e grava o registro juntos, como o ListingRepo: admin que
// não existe é repository.ErrInvalidReference (a FK) e nada muda.
func (s *Listings) RemoveByAdmin(ctx context.Context, a domain.AdminAction) error {
	if a.AdminID != nil {
		if _, err := s.users.GetByID(ctx, *a.AdminID); err != nil {
			return repository.ErrInvalidReference
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if a.TargetID == nil {
		return repository.ErrNotFound
	}
	l, ok := s.byID[*a.TargetID]
	if !ok {
		return repository.ErrNotFound
	}
	delete(s.byID, l.ID)
	at := a.CreatedAt
	for i := range s.reports {
		r := &s.reports[i]
		if r.ListingID != nil && *r.ListingID == l.ID && r.Status == domain.ReportOpen {
			r.Status, r.ResolvedAt, r.ResolvedBy, r.ResolutionNote = domain.ReportUpheld, &at, a.AdminID, a.Reason
		}
	}
	s.detachReports(l.ID)
	a.TargetLabel = l.Title
	a.AdminName, a.AdminEmail = nil, nil
	s.adminLog = append(s.adminLog, a)
	return nil
}

func (s *Listings) ExpireOld(_ context.Context, now time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	for id, l := range s.byID {
		if l.Status == domain.ListingActive && l.ExpiresAt.Before(now) {
			l.Status = domain.ListingExpired
			s.byID[id] = l
			n++
		}
	}
	return n, nil
}

func (s *Listings) ExpiringBetween(ctx context.Context, from, to time.Time) ([]domain.Listing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := []domain.Listing{}
	for _, l := range s.byID {
		if l.Status == domain.ListingActive && l.ExpiryNotifiedAt == nil &&
			l.ExpiresAt.After(from) && !l.ExpiresAt.After(to) {
			result = append(result, s.withHood(ctx, cloneListing(l)))
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ExpiresAt.Before(result[j].ExpiresAt) })
	return result, nil
}

func (s *Listings) MarkExpiryNotified(_ context.Context, id uuid.UUID, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.byID[id]
	if !ok {
		return repository.ErrNotFound
	}
	l.ExpiryNotifiedAt = &at
	s.byID[id] = l
	return nil
}

// withHood faz o papel do LEFT JOIN com neighborhoods no SQL. Os bairros vêm do
// memstore.Users (NewUsersIn); sem eles, o nome fica vazio.
func (s *Listings) withHood(_ context.Context, l domain.Listing) domain.Listing {
	l.OwnerSuspended = s.users.isSuspended(l.UserID) // o LEFT JOIN com users
	l.NeighborhoodName, l.NeighborhoodKind = nil, nil
	if l.NeighborhoodID != nil && s.users.hoods != nil {
		if h, ok := s.users.hoods.byID(*l.NeighborhoodID); ok {
			name := h.Name
			kind := h.Kind
			l.NeighborhoodName, l.NeighborhoodKind = &name, &kind
		}
	}
	return l
}

// cloneListing copia o slice de fotos (nunca nil, como a coluna NOT NULL do SQL),
// para que quem recebe o valor não altere o estado guardado.
func cloneListing(l domain.Listing) domain.Listing {
	l.Photos = append([]string{}, l.Photos...)
	return l
}

// matchesWords imita a busca do repositório: cada palavra aparece no título ou na
// descrição, sem acento e sem caixa. Usa o fold dos bairros, que só conhece os acentos do
// português; o unaccent do Postgres vai além (ñ, ß, æ, ligaduras). Para esses casos, vale
// o teste de repositório contra Postgres.
func matchesWords(l domain.Listing, words []string) bool {
	text := fold(l.Title + " " + l.Description)
	for _, w := range words {
		if !strings.Contains(text, fold(w)) {
			return false
		}
	}
	return true
}
