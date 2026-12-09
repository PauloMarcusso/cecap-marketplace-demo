package service_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (f *listingFixture) ownerNamed(t *testing.T, name string, created time.Time) uuid.UUID {
	t.Helper()
	id := f.userWith(t, hoodCecap, func(u *domain.User) {
		u.Name, u.CreatedAt, u.EmailConfirmedAt = name, created, &t0
		u.Email, u.Street, u.CEP = "ana.secreta."+u.ID.String()+"@x.com", "Rua Secreta", "07000000"
	})
	return id
}

func TestGet_OwnerFirstName(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	for name, want := range map[string]string{
		"Ana Paula Souza":  "Ana",
		"  Beatriz  Lima ": "Beatriz",
		"Madonna":          "Madonna",
	} {
		owner := f.ownerNamed(t, name, time.Date(2025, 3, 9, 10, 0, 0, 0, time.UTC))
		l, err := f.svc.Create(ctx, owner, saleInput())
		require.NoError(t, err)

		got, err := f.svc.Get(ctx, l.ID, nil)

		require.NoError(t, err)
		require.NotNil(t, got.Owner)
		assert.Equal(t, want, got.Owner.FirstName, name)
		assert.Equal(t, "2025-03", got.Owner.MemberSince)
	}
}

func TestGet_OwnerActiveListingsIgnoresOtherStatuses(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.ownerNamed(t, "Ana Souza", t0)
	other := f.ownerNamed(t, "Outra Pessoa", t0)
	var ls []domain.Listing
	for i := 0; i < 5; i++ {
		l, err := f.svc.Create(ctx, owner, saleInput())
		require.NoError(t, err)
		ls = append(ls, l)
	}
	_, err := f.svc.Create(ctx, other, saleInput())
	require.NoError(t, err)
	_, err = f.svc.SetStatus(ctx, owner, ls[1].ID, domain.ListingPaused)
	require.NoError(t, err)
	_, err = f.svc.SetStatus(ctx, owner, ls[2].ID, domain.ListingSold)
	require.NoError(t, err)
	ls[3].Status = domain.ListingExpired
	require.NoError(t, f.listings.Update(ctx, ls[3]))

	got, err := f.svc.Get(ctx, ls[0].ID, nil)

	require.NoError(t, err)
	assert.Equal(t, 2, got.Owner.ActiveListings, "este e o quinto; pausado, vendido e expirado não contam")
}

func TestGet_OwnerJSONHasNothingElse(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.ownerNamed(t, "Ana Paula Souza", t0)
	l, err := f.svc.Create(ctx, owner, saleInput())
	require.NoError(t, err)

	got, err := f.svc.Get(ctx, l.ID, nil)
	require.NoError(t, err)
	raw, err := json.Marshal(got)
	require.NoError(t, err)

	var m map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &m))
	assert.JSONEq(t, `{"first_name":"Ana","member_since":"2026-08","active_listings":1}`, string(m["owner"]))
	for _, secret := range []string{"ana.secreta", "Rua Secreta", "07000000", "Paula", "Souza", "11988880000"} {
		assert.NotContains(t, string(raw), secret)
	}
}

func TestFeedAndAdminList_DoNotCarryTheDetailOwner(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.ownerNamed(t, "Ana Paula Souza", t0)
	admin := f.adminUser(t)
	_, err := f.svc.Create(ctx, owner, saleInput())
	require.NoError(t, err)

	feed, err := f.svc.Feed(ctx, "", "", "", 1, nil)
	require.NoError(t, err)
	require.NotEmpty(t, feed.Items)
	raw, err := json.Marshal(feed)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), `"owner"`)
	assert.NotContains(t, string(raw), "first_name")

	adm, err := f.svc.AdminList(ctx, admin, service.AdminListingQuery{})
	require.NoError(t, err)
	require.NotEmpty(t, adm.Items)
	raw, err = json.Marshal(adm)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "first_name")
}
