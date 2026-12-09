package repository_test

import (
	"context"
	"sync"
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

func mergeAction(admin, keep uuid.UUID, note string) domain.AdminAction {
	a := borderAction(domain.ActionMergeNeighborhoods, admin, keep)
	a.Reason = note
	return a
}

// seedIn põe um usuário (com neighborhood_changed_at) e anúncios nos status dados no bairro.
func seedIn(t *testing.T, pool *pgxpool.Pool, hood uuid.UUID, changedAt time.Time, statuses ...domain.ListingStatus) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	user := testutil.SeedUser(t, pool)
	_, err := pool.Exec(ctx, `UPDATE users SET neighborhood_id = $2, neighborhood_changed_at = $3 WHERE id = $1`, user, hood, changedAt)
	require.NoError(t, err)
	listings := repository.NewListingRepo(pool)
	for _, st := range statuses {
		l := testutil.NewListing(user, "Anúncio "+uuid.NewString()[:6])
		l.NeighborhoodID = &hood
		l.Status = st
		require.NoError(t, listings.Create(ctx, l))
	}
	return user
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(context.Background(), sql, args...).Scan(&n))
	return n
}

// Critério 3: usuários e anúncios (em qualquer status) passam para o que fica, as
// fronteiras são somadas sem repetir nem criar o par entre os dois, e o que sai é apagado.
// Critério 5: o histórico leva os dois bairros no rótulo e os números no motivo.
func TestNeighborhoodRepo_MergeByAdmin(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	ids := newHoods(t, repo, "Keep", "Out", "Comum", "SoDeFora", "SoDeDentro", "Outro")
	keep, out, common, onlyOut, onlyKeep, other := ids[0], ids[1], ids[2], ids[3], ids[4], ids[5]
	// Fronteira entre os dois, um vizinho em comum, um só de quem sai, um só de quem fica.
	for _, p := range [][2]uuid.UUID{{keep, out}, {keep, common}, {out, common}, {out, onlyOut}, {keep, onlyKeep}, {other, onlyKeep}} {
		require.NoError(t, repo.AddBorder(ctx, p[0], p[1]))
	}
	changed := time.Now().Add(-48 * time.Hour).Truncate(time.Microsecond)
	u1 := seedIn(t, pool, out, changed, domain.ListingActive, domain.ListingSold, domain.ListingPaused)
	u2 := seedIn(t, pool, out, changed)
	u3 := seedIn(t, pool, keep, changed, domain.ListingActive)
	elsewhere := seedIn(t, pool, other, changed, domain.ListingActive)

	preview, err := repo.MergePreview(ctx, keep, out)
	require.NoError(t, err)
	assert.Equal(t, 2, preview.Users)
	assert.Equal(t, 3, preview.Listings)
	assert.Equal(t, 1, preview.BordersMoved, "só o de quem sai")
	assert.Equal(t, 2, preview.BordersDiscarded, "o par entre os dois e o vizinho em comum")
	assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM neighborhoods WHERE id = $1`, out), "a prévia não muda nada")
	assert.Equal(t, 0, count(t, pool, `SELECT count(*) FROM admin_actions WHERE admin_id = $1`, admin))

	m, err := repo.MergeByAdmin(ctx, mergeAction(admin, keep, "duplicado"), out)
	require.NoError(t, err)
	assert.Equal(t, preview.Users, m.Users)
	assert.Equal(t, preview.Listings, m.Listings)
	assert.Equal(t, preview.BordersMoved, m.BordersMoved)
	assert.Equal(t, preview.BordersDiscarded, m.BordersDiscarded)

	assert.Equal(t, 0, count(t, pool, `SELECT count(*) FROM neighborhoods WHERE id = $1`, out))
	assert.Equal(t, 0, count(t, pool, `SELECT count(*) FROM neighborhood_borders WHERE a_id = $1 OR b_id = $1`, out))
	for _, u := range []uuid.UUID{u1, u2, u3} {
		assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM users WHERE id = $1 AND neighborhood_id = $2`, u, keep))
		assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM users WHERE id = $1 AND neighborhood_changed_at = $2`, u, changed), "não é troca de bairro da pessoa")
	}
	var kName, kCity, kState string
	require.NoError(t, pool.QueryRow(ctx, `SELECT name, city, state FROM neighborhoods WHERE id = $1`, keep).Scan(&kName, &kCity, &kState))
	for _, u := range []uuid.UUID{u1, u2} {
		assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM users WHERE id = $1 AND neighborhood = $2 AND city = $3 AND state = $4`, u, kName, kCity, kState),
			"as colunas de texto seguem o bairro que fica")
	}
	assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM users WHERE id = $1 AND neighborhood_id = $2`, elsewhere, other))
	assert.Equal(t, 4, count(t, pool, `SELECT count(*) FROM listings WHERE neighborhood_id = $1`, keep), "3 de quem saiu + 1 que já estava")
	assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM listings WHERE neighborhood_id = $1`, other))

	got, err := repo.Neighbors(ctx, keep)
	require.NoError(t, err)
	assert.ElementsMatch(t, []uuid.UUID{common, onlyOut, onlyKeep}, got, "sem par repetido nem com ele mesmo")
	assert.Equal(t, 3, count(t, pool, `SELECT count(*) FROM neighborhood_borders WHERE a_id = $1 OR b_id = $1`, keep))

	var label, reason string
	var target uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT target_label, reason, target_id FROM admin_actions
        WHERE admin_id = $1 AND action = 'merge_neighborhoods'`, admin).Scan(&label, &reason, &target))
	assert.Contains(t, label, "Out")
	assert.Contains(t, label, "Keep")
	assert.Contains(t, label, "→")
	assert.Contains(t, reason, "2 usuários, 3 anúncios, 1 fronteiras somadas (2 descartadas)")
	assert.Contains(t, reason, "duplicado")
	assert.Equal(t, keep, target)
}

// Critério 4: se a junção falha no fim (aqui, o admin do registro não existe), nada muda.
func TestNeighborhoodRepo_MergeByAdminRollsBackEverythingOnFailure(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	ids := newHoods(t, repo, "Keep", "Out", "Vizinho")
	keep, out, nbr := ids[0], ids[1], ids[2]
	require.NoError(t, repo.AddBorder(ctx, out, nbr))
	changed := time.Now().Add(-time.Hour).Truncate(time.Microsecond)
	user := seedIn(t, pool, out, changed, domain.ListingActive)

	_, err := repo.MergeByAdmin(ctx, mergeAction(uuid.New(), keep, ""), out)
	require.ErrorIs(t, err, repository.ErrInvalidReference)

	assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM neighborhoods WHERE id = $1`, out))
	assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM users WHERE id = $1 AND neighborhood_id = $2`, user, out))
	assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM listings WHERE neighborhood_id = $1`, out))
	assert.Equal(t, 0, count(t, pool, `SELECT count(*) FROM listings WHERE neighborhood_id = $1`, keep))
	got, err := repo.Neighbors(ctx, out)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{nbr}, got)
	got, err = repo.Neighbors(ctx, keep)
	require.NoError(t, err)
	assert.Empty(t, got)
}

// Bairro inexistente (de um lado ou de outro) é ErrNotFound e nada muda.
func TestNeighborhoodRepo_MergeNotFound(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	ids := newHoods(t, repo, "Keep", "Out")
	user := seedIn(t, pool, ids[1], time.Now(), domain.ListingActive)

	_, err := repo.MergeByAdmin(ctx, mergeAction(admin, ids[0], ""), uuid.New())
	assert.ErrorIs(t, err, repository.ErrNotFound)
	_, err = repo.MergeByAdmin(ctx, mergeAction(admin, uuid.New(), ""), ids[1])
	assert.ErrorIs(t, err, repository.ErrNotFound)
	_, err = repo.MergePreview(ctx, ids[0], uuid.New())
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM users WHERE id = $1 AND neighborhood_id = $2`, user, ids[1]))
	assert.Equal(t, 0, count(t, pool, `SELECT count(*) FROM admin_actions WHERE admin_id = $1`, admin))
}

// Duas junções simultâneas com os mesmos bairros (em sentidos opostos) não travam uma à
// outra: uma vale e a outra recebe ErrNotFound; sobra um bairro só, com todos.
func TestNeighborhoodRepo_MergeConcurrentOppositeDirections(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	ids := newHoods(t, repo, "A", "B")
	seedIn(t, pool, ids[0], time.Now(), domain.ListingActive)
	seedIn(t, pool, ids[1], time.Now(), domain.ListingActive)

	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, dir := range [][2]uuid.UUID{{ids[0], ids[1]}, {ids[1], ids[0]}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = repo.MergeByAdmin(ctx, mergeAction(admin, dir[0], ""), dir[1])
		}()
	}
	wg.Wait()

	okCount := 0
	for _, err := range errs {
		if err == nil {
			okCount++
		} else {
			assert.ErrorIs(t, err, repository.ErrNotFound)
		}
	}
	assert.Equal(t, 1, okCount)
	assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM neighborhoods WHERE id IN ($1, $2)`, ids[0], ids[1]))
	assert.Equal(t, 2, count(t, pool, `SELECT count(*) FROM users WHERE neighborhood_id IN ($1, $2)`, ids[0], ids[1]))
	assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM admin_actions WHERE admin_id = $1`, admin))
}

// Um cadastro no bairro que sai, feito durante a junção, não some sem bairro: ou entra na
// contagem e vai junto, ou recebe erro de FK.
func TestNeighborhoodRepo_MergeWithConcurrentSignup(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	ids := newHoods(t, repo, "Keep", "Out")
	keep, out := ids[0], ids[1]

	var wg sync.WaitGroup
	var signups [8]error
	users := make([]uuid.UUID, len(signups))
	for i := range signups {
		users[i] = testutil.SeedUser(t, pool)
	}
	wg.Add(1 + len(signups))
	go func() {
		defer wg.Done()
		_, err := repo.MergeByAdmin(ctx, mergeAction(admin, keep, ""), out)
		assert.NoError(t, err)
	}()
	for i := range signups {
		go func() {
			defer wg.Done()
			_, signups[i] = pool.Exec(ctx, `UPDATE users SET neighborhood_id = $2 WHERE id = $1`, users[i], out)
		}()
	}
	wg.Wait()

	for i, u := range users {
		if signups[i] == nil {
			assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM users WHERE id = $1 AND neighborhood_id = $2`, u, keep),
				"quem entrou no bairro que sai antes da junção vai junto")
		} else {
			assert.Equal(t, 0, count(t, pool, `SELECT count(*) FROM users WHERE id = $1 AND neighborhood_id IS NOT NULL`, u))
		}
	}
	assert.Equal(t, 0, count(t, pool, `SELECT count(*) FROM users WHERE neighborhood_id = $1`, out))
}

// A junção só aceita bairros da mesma cidade, UF e tipo, conferido sob trava: nada muda.
func TestNeighborhoodRepo_MergeRefusesIncompatibleHoods(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	keep := newHoods(t, repo, "Keep")[0]
	user := uuid.Nil
	for _, other := range []domain.Neighborhood{
		{Name: "Out", City: uniqueCity(), State: "SP", Kind: domain.NeighborhoodBairro},
		{Name: "Out", City: "", State: "RJ", Kind: domain.NeighborhoodBairro},
		{Name: "Out", City: "", State: "SP", Kind: domain.NeighborhoodCidade},
	} {
		if other.City == "" {
			var city string
			require.NoError(t, pool.QueryRow(ctx, `SELECT city FROM neighborhoods WHERE id = $1`, keep).Scan(&city))
			other.City = city
		}
		h, err := repo.Ensure(ctx, other)
		require.NoError(t, err)
		user = seedIn(t, pool, h.ID, time.Now(), domain.ListingActive)

		_, err = repo.MergePreview(ctx, keep, h.ID)
		assert.ErrorIs(t, err, repository.ErrNotMergeable)
		_, err = repo.MergeByAdmin(ctx, mergeAction(admin, keep, ""), h.ID)
		assert.ErrorIs(t, err, repository.ErrNotMergeable)
		assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM neighborhoods WHERE id = $1`, h.ID))
		assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM users WHERE id = $1 AND neighborhood_id = $2`, user, h.ID))
	}
	assert.Equal(t, 0, count(t, pool, `SELECT count(*) FROM admin_actions WHERE admin_id = $1`, admin))
}

// Cidade e UF contam sem caixa nem acento, como no índice único: "Sao Paulo" junta com "São Paulo".
func TestNeighborhoodRepo_MergeIgnoresCaseAndAccentsInCityAndState(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	suffix := uuid.NewString()[:8]
	keep, err := repo.Ensure(ctx, domain.Neighborhood{Name: "Keep", City: "São Paulo " + suffix, State: "SP", Kind: domain.NeighborhoodBairro})
	require.NoError(t, err)
	out, err := repo.Ensure(ctx, domain.Neighborhood{Name: "Out", City: "sao paulo " + suffix, State: "sp", Kind: domain.NeighborhoodBairro})
	require.NoError(t, err)

	_, err = repo.MergePreview(ctx, keep.ID, out.ID)
	require.NoError(t, err)
	_, err = repo.MergeByAdmin(ctx, mergeAction(admin, keep.ID, ""), out.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, count(t, pool, `SELECT count(*) FROM neighborhoods WHERE id = $1`, out.ID))
}
