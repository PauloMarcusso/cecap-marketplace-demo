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

const day = 24 * time.Hour

// hoodsFor cria dois bairros novos na mesma cidade.
func hoodsFor(t *testing.T, pool *pgxpool.Pool) (a, b uuid.UUID) {
	t.Helper()
	ids := newHoods(t, repository.NewNeighborhoodRepo(pool), "Bairro A", "Bairro B")
	return ids[0], ids[1]
}

func userIn(t *testing.T, pool *pgxpool.Pool, hood uuid.UUID) uuid.UUID {
	t.Helper()
	id := testutil.SeedUser(t, pool)
	_, err := pool.Exec(context.Background(), `UPDATE users SET neighborhood_id = $2 WHERE id = $1`, id, hood)
	require.NoError(t, err)
	return id
}

func listingIn(t *testing.T, pool *pgxpool.Pool, owner, hood uuid.UUID, status domain.ListingStatus) uuid.UUID {
	t.Helper()
	l := testutil.NewListing(owner, "Anúncio "+string(status))
	l.NeighborhoodID, l.Status = &hood, status
	require.NoError(t, repository.NewListingRepo(pool).Create(context.Background(), l))
	return l.ID
}

func hoodOfListing(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) uuid.UUID {
	t.Helper()
	var h uuid.UUID
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT neighborhood_id FROM listings WHERE id = $1`, id).Scan(&h))
	return h
}

func change(user, hood uuid.UUID, at time.Time, move *bool) repository.NeighborhoodChange {
	return repository.NeighborhoodChange{
		UserID: user, CEP: "07190050", Street: "Rua Nova", Number: "20", Neighborhood: "Bairro", City: "Guarulhos",
		State: "SP", NeighborhoodID: hood, At: at, Cooldown: 30 * day, MoveListings: move,
	}
}

func yes() *bool { b := true; return &b }
func no() *bool  { b := false; return &b }

// Critérios 1 e 4: troca o bairro e o endereço e leva todos os anúncios, em qualquer
// status, só os dela; a data da troca fica na conta.
func TestUserRepo_ChangeNeighborhood_MovesAllListings(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	a, b := hoodsFor(t, pool)
	user, other := userIn(t, pool, a), userIn(t, pool, a)
	var mine []uuid.UUID
	for _, st := range []domain.ListingStatus{domain.ListingActive, domain.ListingPaused, domain.ListingSold, domain.ListingExpired} {
		mine = append(mine, listingIn(t, pool, user, a, st))
	}
	others := listingIn(t, pool, other, a, domain.ListingActive)
	at := time.Now().Truncate(time.Microsecond)

	require.NoError(t, users.ChangeNeighborhood(ctx, change(user, b, at, yes())))

	u, err := users.GetByID(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, b, *u.NeighborhoodID)
	assert.Equal(t, "Rua Nova", u.Street)
	assert.Equal(t, "07190050", u.CEP)
	require.NotNil(t, u.NeighborhoodChangedAt)
	assert.True(t, at.Equal(*u.NeighborhoodChangedAt))
	for _, id := range mine {
		assert.Equal(t, b, hoodOfListing(t, pool, id))
	}
	assert.Equal(t, a, hoodOfListing(t, pool, others))
}

func TestUserRepo_ChangeNeighborhood_LeavesListings(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	a, b := hoodsFor(t, pool)
	user := userIn(t, pool, a)
	l := listingIn(t, pool, user, a, domain.ListingActive)

	require.NoError(t, users.ChangeNeighborhood(context.Background(), change(user, b, time.Now(), no())))

	assert.Equal(t, a, hoodOfListing(t, pool, l))
}

// Sem escolha (nil) e com anúncios, o bairro muda e os anúncios ficam onde estão.
func TestUserRepo_ChangeNeighborhood_NoChoiceLeavesListings(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	a, b := hoodsFor(t, pool)
	user := userIn(t, pool, a)
	l := listingIn(t, pool, user, a, domain.ListingPaused)

	err := users.ChangeNeighborhood(ctx, change(user, b, time.Now(), nil))

	require.NoError(t, err)
	u, err := users.GetByID(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, b, *u.NeighborhoodID)
	assert.NotNil(t, u.NeighborhoodChangedAt)
	assert.Equal(t, a, hoodOfListing(t, pool, l))

	noListings := userIn(t, pool, a)
	assert.NoError(t, users.ChangeNeighborhood(ctx, change(noListings, b, time.Now(), nil)), "sem anúncios, não há o que escolher")
}

// Atomicidade: se o registro do admin falha (admin que não existe), nem o bairro da conta
// nem os anúncios mudam.
func TestUserRepo_ChangeNeighborhood_IsAtomic(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	a, b := hoodsFor(t, pool)
	user := userIn(t, pool, a)
	l := listingIn(t, pool, user, a, domain.ListingActive)
	ghost := uuid.New()
	c := change(user, b, time.Now(), yes())
	c.Cooldown = 0
	c.Action = &domain.AdminAction{
		ID: uuid.New(), AdminID: &ghost, Action: domain.ActionChangeUserNeighborhood, TargetType: domain.TargetUser,
		TargetID: &user, CreatedAt: time.Now(),
	}

	err := users.ChangeNeighborhood(ctx, c)

	assert.ErrorIs(t, err, repository.ErrInvalidReference)
	u, err := users.GetByID(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, a, *u.NeighborhoodID)
	assert.Equal(t, a, hoodOfListing(t, pool, l), "os anúncios voltaram junto")

	assert.ErrorIs(t, users.ChangeNeighborhood(ctx, change(uuid.New(), b, time.Now(), no())), repository.ErrNotFound)
}

// Critério 3: prazo de 30 dias; o mesmo bairro não conta nem reinicia.
func TestUserRepo_ChangeNeighborhood_Cooldown(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	a, b := hoodsFor(t, pool)
	user := userIn(t, pool, a)
	t0 := time.Now().Truncate(time.Microsecond)
	require.NoError(t, users.ChangeNeighborhood(ctx, change(user, b, t0, nil)))

	err := users.ChangeNeighborhood(ctx, change(user, a, t0.Add(10*day), nil))
	var cd *repository.CooldownError
	require.ErrorAs(t, err, &cd)
	assert.True(t, t0.Add(30*day).Equal(cd.Until))
	u, err := users.GetByID(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, b, *u.NeighborhoodID, "recusada, nada mudou")

	require.NoError(t, users.ChangeNeighborhood(ctx, change(user, b, t0.Add(10*day), nil)), "mesmo bairro, sem prazo")
	u, err = users.GetByID(ctx, user)
	require.NoError(t, err)
	assert.True(t, t0.Equal(*u.NeighborhoodChangedAt), "e não reinicia o prazo")

	require.NoError(t, users.ChangeNeighborhood(ctx, change(user, a, t0.Add(30*day), nil)), "no dia 30 já vale")
}

// Critério 9: a correção do admin ignora o prazo, não mexe nele nem nos anúncios, e grava o
// histórico junto com "Nome (e-mail)" como retrato.
func TestUserRepo_ChangeNeighborhood_AdminCorrection(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	a, b := hoodsFor(t, pool)
	admin := testutil.SeedUser(t, pool)
	user := userIn(t, pool, a)
	l := listingIn(t, pool, user, a, domain.ListingActive)
	t0 := time.Now().Truncate(time.Microsecond)
	_, err := pool.Exec(ctx, `UPDATE users SET neighborhood_changed_at = $2 WHERE id = $1`, user, t0)
	require.NoError(t, err)
	c := change(user, b, t0.Add(day), no())
	c.Cooldown = 0
	c.Action = &domain.AdminAction{
		ID: uuid.New(), AdminID: &admin, Action: domain.ActionChangeUserNeighborhood, TargetType: domain.TargetUser,
		TargetID: &user, Reason: "CEP errado", CreatedAt: t0.Add(day),
	}

	require.NoError(t, users.ChangeNeighborhood(ctx, c))

	u, err := users.GetByID(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, b, *u.NeighborhoodID)
	assert.True(t, t0.Equal(*u.NeighborhoodChangedAt), "o prazo da pessoa não muda")
	assert.Equal(t, a, hoodOfListing(t, pool, l))
	var action, label, reason string
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT action, target_label, reason FROM admin_actions WHERE admin_id = $1`, admin).Scan(&action, &label, &reason))
	assert.Equal(t, "change_user_neighborhood", action)
	assert.Equal(t, repository.UserLabel(u.Name, u.Email), label)
	assert.Equal(t, "CEP errado", reason)
}

// Critério 6: o anúncio vai para o bairro que o dono tem no banco, sem outra mudança.
func TestListingRepo_MoveToOwnerNeighborhood(t *testing.T) {
	pool := testutil.Pool(t)
	listings := repository.NewListingRepo(pool)
	ctx := context.Background()
	a, b := hoodsFor(t, pool)
	owner := userIn(t, pool, b)
	id := listingIn(t, pool, owner, a, domain.ListingSold)
	before, err := listings.GetByID(ctx, id)
	require.NoError(t, err)

	require.NoError(t, listings.MoveToOwnerNeighborhood(ctx, id))

	after, err := listings.GetByID(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, b, *after.NeighborhoodID)
	assert.Equal(t, before.Status, after.Status)
	assert.True(t, before.ExpiresAt.Equal(after.ExpiresAt))
	assert.ErrorIs(t, listings.MoveToOwnerNeighborhood(ctx, uuid.New()), repository.ErrNotFound)

	noHood := testutil.SeedUser(t, pool)
	orphan := listingIn(t, pool, noHood, a, domain.ListingActive)
	assert.ErrorIs(t, listings.MoveToOwnerNeighborhood(ctx, orphan), repository.ErrNotFound, "dono sem bairro: não move")
	assert.Equal(t, a, hoodOfListing(t, pool, orphan))
}

// Troca de bairro limpa o complemento do endereço antigo; no mesmo bairro ele fica.
func TestUserRepo_ChangeNeighborhood_ClearsComplementOnlyWhenNeighborhoodChanges(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	a, b := hoodsFor(t, pool)
	user := userIn(t, pool, a)
	_, err := pool.Exec(ctx, `UPDATE users SET complement = 'Bloco 3' WHERE id = $1`, user)
	require.NoError(t, err)

	require.NoError(t, users.ChangeNeighborhood(ctx, change(user, a, time.Now(), nil)))
	u, err := users.GetByID(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, "Bloco 3", u.Complement, "mesmo bairro: mantém")

	require.NoError(t, users.ChangeNeighborhood(ctx, change(user, b, time.Now(), nil)))
	u, err = users.GetByID(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, "", u.Complement, "bairro novo: limpa")

	// Correção do admin, também.
	_, err = pool.Exec(ctx, `UPDATE users SET complement = 'Casa 2' WHERE id = $1`, user)
	require.NoError(t, err)
	c := change(user, a, time.Now(), no())
	c.Cooldown = 0
	require.NoError(t, users.ChangeNeighborhood(ctx, c))
	u, err = users.GetByID(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, "", u.Complement)
}

// Corrida com "Levar": um anúncio gravado ao mesmo tempo, com a FK já segurando a conta,
// só termina depois da troca esperar o commit dele; o movimento roda depois da trava da
// conta e o pega.
func TestUserRepo_ChangeNeighborhood_MoveCatchesListingCreatedMeanwhile(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	a, b := hoodsFor(t, pool)
	user := userIn(t, pool, a)

	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	late := uuid.New()
	_, err = tx.Exec(ctx, `
		INSERT INTO listings (id, user_id, title, category, photos, contact_visibility, status, expires_at, created_at, neighborhood_id)
		VALUES ($1, $2, 'Chegou no meio', 'giveaway', '{}', 'registered', 'active', NOW() + interval '30 days', NOW(), $3)`,
		late, user, a)
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() { done <- users.ChangeNeighborhood(ctx, change(user, b, time.Now(), yes())) }()
	select {
	case err := <-done:
		t.Fatalf("a troca devia esperar o anúncio em andamento, terminou com %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	require.NoError(t, tx.Commit(ctx))
	require.NoError(t, <-done)

	assert.Equal(t, b, hoodOfListing(t, pool, late))
}

// A ordem de travas é a do Delete (admins, anúncios, conta): trocar o bairro de um admin
// ao mesmo tempo que ele se apaga não dá deadlock; um dos dois vence.
func TestUserRepo_ChangeNeighborhood_NoDeadlockWithDelete(t *testing.T) {
	pool := testutil.FreshPool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	a, b := hoodsFor(t, pool)
	keep := userIn(t, pool, a)
	_, err := pool.Exec(ctx, `UPDATE users SET is_admin = true WHERE id = $1`, keep)
	require.NoError(t, err)
	for i := 0; i < 15; i++ {
		target := userIn(t, pool, a)
		_, err := pool.Exec(ctx, `UPDATE users SET is_admin = true WHERE id = $1`, target)
		require.NoError(t, err)
		listingIn(t, pool, target, a, domain.ListingActive)
		errs := make(chan error, 2)
		go func() { errs <- users.ChangeNeighborhood(ctx, change(target, b, time.Now(), yes())) }()
		go func() { _, err := users.Delete(ctx, target); errs <- err }()
		for j := 0; j < 2; j++ {
			if err := <-errs; err != nil {
				assert.ErrorIs(t, err, repository.ErrNotFound, "só 'a conta já foi apagada' é aceitável")
			}
		}
	}
}

// Correção do admin dentro do mesmo bairro: rua e número saem vazios, então o complemento
// sai junto, em vez de ficar sem o endereço a que pertencia.
func TestUserRepo_ChangeNeighborhood_AdminCorrectionSameNeighborhoodClearsComplement(t *testing.T) {
	pool := testutil.Pool(t)
	users := repository.NewUserRepo(pool)
	ctx := context.Background()
	a, _ := hoodsFor(t, pool)
	user := userIn(t, pool, a)
	_, err := pool.Exec(ctx, `UPDATE users SET street = 'Rua Velha', number = '5', complement = 'Casa 2' WHERE id = $1`, user)
	require.NoError(t, err)
	c := change(user, a, time.Now(), nil)
	c.Cooldown, c.Street, c.Number = 0, "", ""

	require.NoError(t, users.ChangeNeighborhood(ctx, c))

	u, err := users.GetByID(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, "", u.Street)
	assert.Equal(t, "", u.Number)
	assert.Equal(t, "", u.Complement)
}

// Corrida com a troca de bairro: se a conta está sendo trocada (anúncios e conta travados,
// ainda sem commit), "mover para o meu bairro" espera e usa o bairro novo, não o que o dono
// acabou de deixar.
func TestListingRepo_MoveToOwnerNeighborhood_WaitsForNeighborhoodChange(t *testing.T) {
	pool := testutil.Pool(t)
	listings := repository.NewListingRepo(pool)
	ctx := context.Background()
	a, b := hoodsFor(t, pool)
	owner := userIn(t, pool, a)
	id := listingIn(t, pool, owner, a, domain.ListingActive)

	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `SELECT id FROM listings WHERE user_id = $1 FOR UPDATE`, owner)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `UPDATE users SET neighborhood_id = $2 WHERE id = $1`, owner, b)
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() { done <- listings.MoveToOwnerNeighborhood(ctx, id) }()
	select {
	case err := <-done:
		t.Fatalf("o movimento devia esperar a troca em andamento, terminou com %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	require.NoError(t, tx.Commit(ctx))
	require.NoError(t, <-done)

	assert.Equal(t, b, hoodOfListing(t, pool, id), "o anúncio vai para o bairro novo do dono")
}
