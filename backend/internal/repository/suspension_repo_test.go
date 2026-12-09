package repository_test

import (
	"context"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/testutil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func userAction(kind domain.AdminActionKind, admin, target uuid.UUID, reason string, at time.Time) domain.AdminAction {
	return domain.AdminAction{
		ID: uuid.New(), AdminID: &admin, Action: kind, TargetType: domain.TargetUser,
		TargetID: &target, Reason: reason, CreatedAt: at,
	}
}

// Critério 3: suspender grava a data e o motivo na conta e o registro do admin (com nome e
// e-mail como retrato) juntos; reativar limpa a suspensão e grava o próprio registro, e o
// da suspensão fica (é por ele que se contam as suspensões anteriores).
func TestUserRepo_SuspendAndReactivate(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	actions := repository.NewAdminActionRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	target := testutil.SeedUser(t, pool)
	at := time.Now().Truncate(time.Microsecond)

	require.NoError(t, users.Suspend(ctx, userAction(domain.ActionSuspendUser, admin, target, "Golpe", at)))

	u, err := users.GetByID(ctx, target)
	require.NoError(t, err)
	require.NotNil(t, u.SuspendedAt)
	assert.True(t, at.Equal(*u.SuspendedAt))
	assert.Equal(t, "Golpe", u.SuspensionReason)
	byEmail, err := users.GetByEmail(ctx, u.Email)
	require.NoError(t, err)
	assert.NotNil(t, byEmail.SuspendedAt, "o login lê a suspensão pelo e-mail")

	err = users.Suspend(ctx, userAction(domain.ActionSuspendUser, admin, target, "de novo", at))
	assert.ErrorIs(t, err, repository.ErrConflict, "já suspensa")

	require.NoError(t, users.Reactivate(ctx, userAction(domain.ActionReactivateUser, admin, target, "", at.Add(time.Minute))))
	u, err = users.GetByID(ctx, target)
	require.NoError(t, err)
	assert.Nil(t, u.SuspendedAt)
	assert.Empty(t, u.SuspensionReason)
	err = users.Reactivate(ctx, userAction(domain.ActionReactivateUser, admin, target, "", at))
	assert.ErrorIs(t, err, repository.ErrConflict, "não está suspensa")

	got, err := actions.List(ctx, repository.AdminActionFilter{AdminID: &admin})
	require.NoError(t, err)
	require.Len(t, got, 2, "as recusas não gravam")
	assert.Equal(t, domain.ActionReactivateUser, got[0].Action)
	assert.Equal(t, domain.ActionSuspendUser, got[1].Action)
	assert.Equal(t, "Golpe", got[1].Reason)
	assert.Equal(t, domain.TargetUser, got[1].TargetType)
	require.NotNil(t, got[1].TargetID)
	assert.Equal(t, target, *got[1].TargetID)
	assert.Equal(t, "Usuário Teste (test_"+target.String()+"@test.com)", got[1].TargetLabel)
}

// Alvo que não existe é ErrNotFound; admin que não existe é ErrInvalidReference e nada muda.
func TestUserRepo_SuspendMissingUserOrAdmin(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	target := testutil.SeedUser(t, pool)
	at := time.Now()

	err := users.Suspend(ctx, userAction(domain.ActionSuspendUser, admin, uuid.New(), "x", at))
	assert.ErrorIs(t, err, repository.ErrNotFound)
	err = users.Reactivate(ctx, userAction(domain.ActionReactivateUser, admin, uuid.New(), "x", at))
	assert.ErrorIs(t, err, repository.ErrNotFound)

	err = users.Suspend(ctx, userAction(domain.ActionSuspendUser, uuid.New(), target, "x", at))
	assert.ErrorIs(t, err, repository.ErrInvalidReference)
	u, err := users.GetByID(ctx, target)
	require.NoError(t, err)
	assert.Nil(t, u.SuspendedAt, "o registro falhou: a suspensão foi desfeita")
	assert.Equal(t, 0, countActions(t, pool, admin))
}

// A checagem de admin é refeita sob a trava da linha: quem virou admin depois da leitura do
// service não é suspenso.
func TestUserRepo_SuspendRefusesAdminTarget(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	target := testutil.SeedUser(t, pool)
	_, err := pool.Exec(ctx, `UPDATE users SET is_admin = true WHERE id = $1`, target)
	require.NoError(t, err)

	err = users.Suspend(ctx, userAction(domain.ActionSuspendUser, admin, target, "x", time.Now()))
	assert.ErrorIs(t, err, repository.ErrTargetIsAdmin)
	u, err := users.GetByID(ctx, target)
	require.NoError(t, err)
	assert.Nil(t, u.SuspendedAt)
	assert.Equal(t, 0, countActions(t, pool, admin))
}

// Critério 4: com HideSuspendedOwners, os anúncios de conta suspensa saem da lista; o
// GetByID continua achando o anúncio e diz que o dono está suspenso (o service devolve 404
// no detalhe). Nada muda nos anúncios, e ao reativar eles voltam.
func TestListingRepo_HidesSuspendedOwners(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	listings := repository.NewListingRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	owner := testutil.SeedUser(t, pool)
	other := testutil.SeedUser(t, pool)
	hood := newHood(t, pool)
	base := time.Now().Truncate(time.Microsecond)
	mk := func(user uuid.UUID, title string, age time.Duration) domain.Listing {
		l := testutil.NewListing(user, title)
		l.NeighborhoodID, l.CreatedAt = &hood, base.Add(-age)
		require.NoError(t, listings.Create(ctx, l))
		return l
	}
	hidden := mk(owner, "Bicicleta do suspenso", time.Minute)
	visible := mk(other, "Bicicleta do vizinho", 2*time.Minute)

	ids := func(f repository.ListingFilter) []uuid.UUID {
		t.Helper()
		f.NeighborhoodIDs = []uuid.UUID{hood}
		got, err := listings.List(ctx, f)
		require.NoError(t, err)
		out := []uuid.UUID{}
		for _, l := range got {
			out = append(out, l.ID)
		}
		return out
	}

	require.NoError(t, users.Suspend(ctx, userAction(domain.ActionSuspendUser, admin, owner, "Golpe", base)))

	assert.Equal(t, []uuid.UUID{visible.ID}, ids(repository.ListingFilter{HideSuspendedOwners: true, Status: domain.ListingActive}))
	assert.Equal(t, []uuid.UUID{visible.ID}, ids(repository.ListingFilter{HideSuspendedOwners: true, Words: []string{"bicicleta"}}))
	assert.Equal(t, []uuid.UUID{hidden.ID, visible.ID}, ids(repository.ListingFilter{}), "sem o filtro (admin, Meus anúncios), aparecem")

	got, err := listings.GetByID(ctx, hidden.ID)
	require.NoError(t, err)
	assert.True(t, got.OwnerSuspended)
	assert.Equal(t, domain.ListingActive, got.Status, "não muda de status")
	got, err = listings.GetByID(ctx, visible.ID)
	require.NoError(t, err)
	assert.False(t, got.OwnerSuspended)

	require.NoError(t, users.Reactivate(ctx, userAction(domain.ActionReactivateUser, admin, owner, "", base)))
	assert.Equal(t, []uuid.UUID{hidden.ID, visible.ID}, ids(repository.ListingFilter{HideSuspendedOwners: true}))
	got, err = listings.GetByID(ctx, hidden.ID)
	require.NoError(t, err)
	assert.False(t, got.OwnerSuspended)
}

// A visão geral conta os usuários suspensos.
func TestAdminOverviewRepo_CountsSuspended(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewAdminOverviewRepo(pool)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	since := time.Now().Add(-time.Hour)
	before, err := repo.Overview(ctx, since, time.Now())
	require.NoError(t, err)

	admin := testutil.SeedUser(t, pool)
	require.NoError(t, users.Suspend(ctx, userAction(domain.ActionSuspendUser, admin, testutil.SeedUser(t, pool), "x", time.Now())))

	after, err := repo.Overview(ctx, since, time.Now())
	require.NoError(t, err)
	assert.Equal(t, 1, after.Users.Suspended-before.Users.Suspended)
}

// A leitura de cada requisição (AccountState) traz só is_admin e suspended_at, de uma
// consulta em users sem JOIN, e vale na chamada seguinte a promover, suspender e reativar.
func TestUserRepo_AccountState(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	id := testutil.SeedUser(t, pool)

	st, err := users.AccountState(ctx, id)
	require.NoError(t, err)
	assert.False(t, st.IsAdmin)
	assert.Nil(t, st.SuspendedAt)

	_, err = pool.Exec(ctx, `UPDATE users SET is_admin = true, suspended_at = now() WHERE id = $1`, id)
	require.NoError(t, err)
	st, err = users.AccountState(ctx, id)
	require.NoError(t, err)
	assert.True(t, st.IsAdmin)
	assert.NotNil(t, st.SuspendedAt)

	_, err = users.AccountState(ctx, uuid.New())
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

// Com a tabela neighborhoods trancada por outra transação, qualquer JOIN nela travaria:
// AccountState precisa responder mesmo assim, porque lê só users.
func TestUserRepo_AccountState_NaoToca_Neighborhoods(t *testing.T) {
	pool := testutil.FreshPool(t)
	users := repository.NewUserRepo(pool)
	id := testutil.SeedUser(t, pool)

	tx, err := pool.Begin(context.Background())
	require.NoError(t, err)
	defer tx.Rollback(context.Background())
	_, err = tx.Exec(context.Background(), `SET LOCAL lock_timeout = '2s'`)
	require.NoError(t, err)
	_, err = tx.Exec(context.Background(), `LOCK TABLE neighborhoods IN ACCESS EXCLUSIVE MODE`)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err = users.AccountState(ctx, id)
	require.NoError(t, err, "AccountState não pode depender de neighborhoods")
}
