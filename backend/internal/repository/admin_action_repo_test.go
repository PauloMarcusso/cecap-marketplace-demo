package repository_test

import (
	"context"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/testutil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func removal(admin, listing uuid.UUID, reason string, at time.Time) domain.AdminAction {
	return domain.AdminAction{
		ID: uuid.New(), AdminID: &admin, Action: domain.ActionRemoveListing,
		TargetType: domain.TargetListing, TargetID: &listing, Reason: reason, CreatedAt: at,
	}
}

func countActions(t *testing.T, pool *pgxpool.Pool, admin uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT count(*) FROM admin_actions WHERE admin_id = $1`, admin).Scan(&n))
	return n
}

// A remoção apaga o anúncio e grava o registro com o título como retrato, no mesmo comando.
func TestListingRepo_RemoveByAdmin_DeletesAndRecords(t *testing.T) {
	pool := testutil.Pool(t)
	listings := repository.NewListingRepo(pool)
	actions := repository.NewAdminActionRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	l := testutil.NewListing(testutil.SeedUser(t, pool), "Bicicleta aro 29")
	require.NoError(t, listings.Create(ctx, l))
	at := time.Now().Truncate(time.Microsecond)

	require.NoError(t, listings.RemoveByAdmin(ctx, removal(admin, l.ID, "Golpe", at)))

	_, err := listings.GetByID(ctx, l.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	got, err := actions.List(ctx, repository.AdminActionFilter{AdminID: &admin})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, domain.ActionRemoveListing, got[0].Action)
	assert.Equal(t, domain.TargetListing, got[0].TargetType)
	require.NotNil(t, got[0].TargetID)
	assert.Equal(t, l.ID, *got[0].TargetID)
	assert.Equal(t, "Golpe", got[0].Reason)
	assert.Equal(t, "Bicicleta aro 29", got[0].TargetLabel)
	assert.True(t, at.Equal(got[0].CreatedAt))
	require.NotNil(t, got[0].AdminName)
	assert.Equal(t, "Usuário Teste", *got[0].AdminName)
	require.NotNil(t, got[0].AdminEmail)
	assert.Equal(t, "test_"+admin.String()+"@test.com", *got[0].AdminEmail)

	// Anúncio que já não existe: nada é gravado.
	err = listings.RemoveByAdmin(ctx, removal(admin, l.ID, "De novo", at))
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.Equal(t, 1, countActions(t, pool, admin))
}

// Se o registro não pode ser gravado (admin inexistente), o anúncio também fica.
func TestListingRepo_RemoveByAdmin_FailedRecordKeepsListing(t *testing.T) {
	pool := testutil.Pool(t)
	listings := repository.NewListingRepo(pool)
	ctx := context.Background()
	l := testutil.NewListing(testutil.SeedUser(t, pool), "Mesa de jantar")
	require.NoError(t, listings.Create(ctx, l))

	err := listings.RemoveByAdmin(ctx, removal(uuid.New(), l.ID, "Golpe", time.Now()))

	assert.ErrorIs(t, err, repository.ErrInvalidReference)
	_, err = listings.GetByID(ctx, l.ID)
	assert.NoError(t, err, "sem o registro, o anúncio continua")
}

func TestAdminActionRepo_ListFilters(t *testing.T) {
	pool := testutil.Pool(t)
	listings := repository.NewListingRepo(pool)
	actions := repository.NewAdminActionRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	other := testutil.SeedUser(t, pool)
	owner := testutil.SeedUser(t, pool)
	base := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	remove := func(by uuid.UUID, title string, at time.Time) uuid.UUID {
		l := testutil.NewListing(owner, title)
		require.NoError(t, listings.Create(ctx, l))
		a := removal(by, l.ID, "motivo", at)
		require.NoError(t, listings.RemoveByAdmin(ctx, a))
		return a.ID
	}
	old := remove(admin, "Velho", base.Add(-48*time.Hour))
	mid := remove(admin, "Meio", base)
	recent := remove(admin, "Novo", base.Add(48*time.Hour))
	remove(other, "De outro admin", base)

	ids := func(f repository.AdminActionFilter) []uuid.UUID {
		t.Helper()
		got, err := actions.List(ctx, f)
		require.NoError(t, err)
		out := []uuid.UUID{}
		for _, a := range got {
			out = append(out, a.ID)
		}
		return out
	}

	assert.Equal(t, []uuid.UUID{recent, mid, old}, ids(repository.AdminActionFilter{AdminID: &admin}),
		"mais novos primeiro, só do admin pedido")
	from, to := base.Add(-time.Hour), base.Add(time.Hour)
	assert.Equal(t, []uuid.UUID{mid}, ids(repository.AdminActionFilter{AdminID: &admin, From: &from, To: &to}))
	assert.Equal(t, []uuid.UUID{recent, mid}, ids(repository.AdminActionFilter{AdminID: &admin, From: &from}))
	assert.Equal(t, []uuid.UUID{mid, old}, ids(repository.AdminActionFilter{AdminID: &admin, To: &to}))
	assert.Equal(t, []uuid.UUID{mid}, ids(repository.AdminActionFilter{AdminID: &admin, To: &to, Limit: 1}))
	assert.Equal(t, []uuid.UUID{old}, ids(repository.AdminActionFilter{AdminID: &admin, To: &to, Limit: 1, Offset: 1}))
	assert.Equal(t, []uuid.UUID{recent, mid, old},
		ids(repository.AdminActionFilter{AdminID: &admin, Action: domain.ActionRemoveListing}))
	assert.Empty(t, ids(repository.AdminActionFilter{AdminID: &admin, Action: "suspend_user"}))
}

// Apagar a conta do admin (história futura) deixa o registro, sem o vínculo.
func TestAdminActionRepo_AdminDeletedKeepsRecord(t *testing.T) {
	pool := testutil.Pool(t)
	listings := repository.NewListingRepo(pool)
	actions := repository.NewAdminActionRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	l := testutil.NewListing(testutil.SeedUser(t, pool), "Guarda-roupa")
	require.NoError(t, listings.Create(ctx, l))
	a := removal(admin, l.ID, "Golpe", time.Now())
	require.NoError(t, listings.RemoveByAdmin(ctx, a))

	_, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, admin)
	require.NoError(t, err)

	got, err := actions.List(ctx, repository.AdminActionFilter{})
	require.NoError(t, err)
	var found *domain.AdminAction
	for i := range got {
		if got[i].ID == a.ID {
			found = &got[i]
		}
	}
	require.NotNil(t, found, "o registro fica depois que o admin some")
	assert.Nil(t, found.AdminID)
	assert.Nil(t, found.AdminName)
	assert.Nil(t, found.AdminEmail)
	assert.Equal(t, "Guarda-roupa", found.TargetLabel)
}
