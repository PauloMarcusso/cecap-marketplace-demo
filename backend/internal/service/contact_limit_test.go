package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/ratelimit"
	"example.com/cecap-marketplace/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// limitedFixture monta o service com o limite de contatos em 3 por janela e relógio próprio.
func limitedFixture(t *testing.T) (*listingFixture, *time.Time) {
	t.Helper()
	f := newListingFixture(t)
	clock := t0
	lim := ratelimit.NewDistinct(3, ratelimit.ContactViewWindow)
	lim.Now = func() time.Time { return clock }
	f.svc = service.NewListingService(service.ListingDeps{
		Listings: f.listings, Users: f.users, Borders: f.hoods, Files: f.files, Notifier: f.mailer,
		AppURL: "http://app.test", ContactViews: lim,
	})
	f.svc.Now = func() time.Time { return clock }
	return f, &clock
}

func (f *listingFixture) registeredListing(t *testing.T, owner uuid.UUID) domain.Listing {
	t.Helper()
	in := saleInput()
	in.ContactVisibility = domain.ContactRegistered
	l, err := f.svc.Create(context.Background(), owner, in)
	require.NoError(t, err)
	return l
}

// registeredListings cria n anúncios "Todos" de donos diferentes.
func (f *listingFixture) registeredListings(t *testing.T, n int) []domain.Listing {
	t.Helper()
	var out []domain.Listing
	for i := 0; i < n; i++ {
		out = append(out, f.registeredListing(t, f.user(t)))
	}
	return out
}

func TestGet_ContactLimitHidesFourthDistinctListing(t *testing.T) {
	f, _ := limitedFixture(t)
	ctx := context.Background()
	ls := f.registeredListings(t, 4)
	viewer := f.user(t)

	for i := 0; i < 3; i++ {
		got, err := f.svc.Get(ctx, ls[i].ID, &viewer)
		require.NoError(t, err)
		require.NotNil(t, got.ContactWhatsApp, "anúncio %d", i+1)
	}
	got, err := f.svc.Get(ctx, ls[3].ID, &viewer)

	require.NoError(t, err)
	assert.Nil(t, got.ContactPhone)
	assert.Nil(t, got.ContactWhatsApp)
	assert.Equal(t, domain.HiddenContactLimit, got.ContactHiddenReason)

	// os demais campos ficam iguais aos da versão liberada, aberta por outra conta com cota
	other := f.user(t)
	open, err := f.svc.Get(ctx, ls[3].ID, &other)
	require.NoError(t, err)
	require.NotNil(t, open.ContactWhatsApp)
	open.ContactPhone, open.ContactWhatsApp, open.ContactHiddenReason = nil, nil, got.ContactHiddenReason
	assert.Equal(t, open, got, "só contato e motivo mudam")

	// com a cota cheia, os 3 já abertos seguem mostrando o contato, quantas vezes forem
	for round := 0; round < 3; round++ {
		for i := 0; i < 3; i++ {
			got, err := f.svc.Get(ctx, ls[i].ID, &viewer)
			require.NoError(t, err)
			assert.NotNil(t, got.ContactWhatsApp, "reabertura do anúncio %d", i+1)
			assert.Empty(t, got.ContactHiddenReason)
		}
	}
	// e o 4º continua oculto
	got, err = f.svc.Get(ctx, ls[3].ID, &viewer)
	require.NoError(t, err)
	assert.Equal(t, domain.HiddenContactLimit, got.ContactHiddenReason)
}

func TestGet_ReopeningSameListingNeverSpends(t *testing.T) {
	f, _ := limitedFixture(t)
	ctx := context.Background()
	ls := f.registeredListings(t, 3)
	viewer := f.user(t)
	for i := 0; i < 30; i++ {
		got, err := f.svc.Get(ctx, ls[0].ID, &viewer)
		require.NoError(t, err)
		require.NotNil(t, got.ContactWhatsApp, "abertura %d", i+1)
	}
	for i := 1; i < 3; i++ {
		got, err := f.svc.Get(ctx, ls[i].ID, &viewer)
		require.NoError(t, err)
		assert.NotNil(t, got.ContactWhatsApp, "anúncio %d ainda tem vaga", i+1)
	}
}

func TestGet_ContactLimitIsPerAccount(t *testing.T) {
	f, _ := limitedFixture(t)
	ctx := context.Background()
	ls := f.registeredListings(t, 4)
	a, b := f.user(t), f.user(t)
	for i := 0; i < 4; i++ {
		_, err := f.svc.Get(ctx, ls[i].ID, &a)
		require.NoError(t, err)
	}
	got, err := f.svc.Get(ctx, ls[3].ID, &b)
	require.NoError(t, err)
	assert.NotNil(t, got.ContactWhatsApp)
}

func TestGet_OwnerDoesNotSpendContactLimit(t *testing.T) {
	f, _ := limitedFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l := f.registeredListing(t, owner)
	for i := 0; i < 10; i++ {
		got, err := f.svc.Get(ctx, l.ID, &owner)
		require.NoError(t, err)
		assert.NotNil(t, got.ContactWhatsApp)
		assert.Empty(t, got.ContactHiddenReason)
	}
	// e as aberturas do dono não gastaram a cota dele em anúncios de outros
	for _, other := range f.registeredListings(t, 3) {
		got, err := f.svc.Get(ctx, other.ID, &owner)
		require.NoError(t, err)
		assert.NotNil(t, got.ContactWhatsApp)
	}
}

func TestGet_HiddenContactDoesNotSpendLimitAndKeepsReason(t *testing.T) {
	f, _ := limitedFixture(t)
	ctx := context.Background()
	viewer := f.userIn(t, hoodMiriam)
	unconfirmed := f.unconfirmedIn(t, hoodMiriam)
	regs := f.registeredListings(t, 4)
	reg := regs[0]
	nb, err := f.svc.Create(ctx, f.userIn(t, hoodBarros), neighborhoodOnlyInput())
	require.NoError(t, err)

	for i := 0; i < 6; i++ {
		got, err := f.svc.Get(ctx, reg.ID, nil)
		require.NoError(t, err)
		assert.Equal(t, domain.HiddenLoginRequired, got.ContactHiddenReason)
		got, err = f.svc.Get(ctx, reg.ID, &unconfirmed)
		require.NoError(t, err)
		assert.Equal(t, domain.HiddenEmailUnconfirmed, got.ContactHiddenReason)
		got, err = f.svc.Get(ctx, nb.ID, &viewer)
		require.NoError(t, err)
		assert.Equal(t, domain.HiddenNeighborhoodOnly, got.ContactHiddenReason)
	}
	// nada gasto: 3 anúncios diferentes ainda passam
	for i := 0; i < 3; i++ {
		got, err := f.svc.Get(ctx, regs[i].ID, &viewer)
		require.NoError(t, err)
		assert.NotNil(t, got.ContactWhatsApp)
	}
	// e-mail confirmado depois: a conta que só viu "email_unconfirmed" ainda tem as 3 inteiras
	require.NoError(t, f.users.ConfirmEmail(ctx, unconfirmed, t0))
	for i := 0; i < 3; i++ {
		got, err := f.svc.Get(ctx, regs[i].ID, &unconfirmed)
		require.NoError(t, err)
		require.NotNil(t, got.ContactWhatsApp, "anúncio %d", i+1)
	}
	got, err := f.svc.Get(ctx, regs[3].ID, &unconfirmed)
	require.NoError(t, err)
	assert.Equal(t, domain.HiddenContactLimit, got.ContactHiddenReason)
}

func TestGet_ContactLimitResetsAfterWindow(t *testing.T) {
	f, clock := limitedFixture(t)
	ctx := context.Background()
	ls := f.registeredListings(t, 4)
	viewer := f.user(t)
	for i := 0; i < 4; i++ {
		_, err := f.svc.Get(ctx, ls[i].ID, &viewer)
		require.NoError(t, err)
	}
	*clock = clock.Add(ratelimit.ContactViewWindow + time.Second)

	got, err := f.svc.Get(ctx, ls[3].ID, &viewer)

	require.NoError(t, err)
	assert.NotNil(t, got.ContactWhatsApp)
	assert.Empty(t, got.ContactHiddenReason)
}

func TestGet_ContactLimitWindowIs30Minutes(t *testing.T) {
	assert.Equal(t, 30*time.Minute, ratelimit.ContactViewWindow)
}

func TestGet_ContactLimitHoldsBeforeWindowEnds(t *testing.T) {
	f, clock := limitedFixture(t)
	ctx := context.Background()
	ls := f.registeredListings(t, 4)
	viewer := f.user(t)
	for i := 0; i < 4; i++ {
		_, err := f.svc.Get(ctx, ls[i].ID, &viewer)
		require.NoError(t, err)
	}
	*clock = clock.Add(29 * time.Minute)

	got, err := f.svc.Get(ctx, ls[3].ID, &viewer)

	require.NoError(t, err)
	assert.Equal(t, domain.HiddenContactLimit, got.ContactHiddenReason)
}

// sellerFailingStore faz SellerOf falhar enquanto fail for true.
type sellerFailingStore struct {
	service.ListingStore
	fail bool
}

func (s *sellerFailingStore) SellerOf(ctx context.Context, id uuid.UUID) (domain.ListingSeller, error) {
	if s.fail {
		return domain.ListingSeller{}, errors.New("falha lendo quem anuncia")
	}
	return s.ListingStore.SellerOf(ctx, id)
}

// Se a leitura de quem anuncia falha, o detalhe dá erro sem gastar vaga da cota de contatos.
func TestGet_SellerOfFailureDoesNotSpendContactSlot(t *testing.T) {
	f := newListingFixture(t)
	store := &sellerFailingStore{ListingStore: f.listings, fail: true}
	lim := ratelimit.NewDistinct(1, ratelimit.ContactViewWindow)
	f.svc = service.NewListingService(service.ListingDeps{
		Listings: store, Users: f.users, Borders: f.hoods, Files: f.files, Notifier: f.mailer,
		AppURL: "http://app.test", ContactViews: lim,
	})
	ctx := context.Background()
	ls := f.registeredListings(t, 2)
	viewer := f.user(t)

	_, err := f.svc.Get(ctx, ls[0].ID, &viewer)
	require.Error(t, err)

	store.fail = false
	got, err := f.svc.Get(ctx, ls[1].ID, &viewer)
	require.NoError(t, err)
	assert.Empty(t, got.ContactHiddenReason)
	assert.NotNil(t, got.ContactWhatsApp)
}
