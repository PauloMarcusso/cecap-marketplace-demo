package repository_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/testutil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newHoods cria bairros novos numa cidade única, para não colidir com outros testes.
func newHoods(t *testing.T, repo *repository.NeighborhoodRepo, names ...string) []uuid.UUID {
	t.Helper()
	city := uniqueCity()
	ids := make([]uuid.UUID, len(names))
	for i, name := range names {
		h, err := repo.Ensure(context.Background(), domain.Neighborhood{Name: name, City: city, State: "SP", Kind: domain.NeighborhoodBairro})
		require.NoError(t, err)
		ids[i] = h.ID
	}
	return ids
}

// A fronteira A–B vale nos dois sentidos e não é transitiva.
func TestNeighborhoodRepo_BorderWorksBothWays(t *testing.T) {
	repo := repository.NewNeighborhoodRepo(testutil.Pool(t))
	ctx := context.Background()
	ids := newHoods(t, repo, "A", "B", "C", "Sozinho")
	a, b, c, alone := ids[0], ids[1], ids[2], ids[3]

	require.NoError(t, repo.AddBorder(ctx, a, b))
	require.NoError(t, repo.AddBorder(ctx, c, b))

	for id, want := range map[uuid.UUID][]uuid.UUID{a: {b}, b: {a, c}, c: {b}, alone: {}} {
		got, err := repo.Neighbors(ctx, id)
		require.NoError(t, err)
		assert.ElementsMatch(t, want, got)
	}
}

// O par é guardado uma vez: repetido ou invertido não duplica.
func TestNeighborhoodRepo_BorderStoredOnce(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	ids := newHoods(t, repo, "A", "B")
	a, b := ids[0], ids[1]

	require.NoError(t, repo.AddBorder(ctx, a, b))
	require.NoError(t, repo.AddBorder(ctx, a, b))
	require.NoError(t, repo.AddBorder(ctx, b, a))

	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM neighborhood_borders
        WHERE a_id IN ($1, $2) OR b_id IN ($1, $2)`, a, b).Scan(&n))
	assert.Equal(t, 1, n)
	got, err := repo.Neighbors(ctx, a)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{b}, got)

	// Mesmo gravando direto, a tabela recusa o par fora de ordem e o bairro consigo mesmo.
	lo, hi := a, b
	if bytes.Compare(lo[:], hi[:]) > 0 {
		lo, hi = hi, lo
	}
	_, err = pool.Exec(ctx, `INSERT INTO neighborhood_borders (a_id, b_id) VALUES ($1, $2)`, hi, lo)
	assert.Error(t, err, "par invertido")
	assert.Error(t, repo.AddBorder(ctx, a, a), "bairro consigo mesmo")
}

// A migration 000014 cadastra Parque Cecap–Vila Barros e Parque Cecap–Vila Fátima.
func TestNeighborhoodRepo_KnownBordersFromMigration(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	id := func(name string) uuid.UUID {
		var id uuid.UUID
		require.NoError(t, pool.QueryRow(ctx, `SELECT id FROM neighborhoods
            WHERE name = $1 AND city = 'Guarulhos' AND state = 'SP' AND kind = 'bairro'`, name).Scan(&id))
		return id
	}
	cecap, barros, fatima := id("Parque Cecap"), id("Vila Barros"), id("Vila Fátima")

	got, err := repo.Neighbors(ctx, cecap)
	require.NoError(t, err)
	assert.Subset(t, got, []uuid.UUID{barros, fatima})
	for _, other := range []uuid.UUID{barros, fatima} {
		got, err := repo.Neighbors(ctx, other)
		require.NoError(t, err)
		assert.Contains(t, got, cecap)
	}
	barrosNeighbors, err := repo.Neighbors(ctx, barros)
	require.NoError(t, err)
	assert.NotContains(t, barrosNeighbors, fatima, "a fronteira não é transitiva")
}

func borderAction(kind domain.AdminActionKind, admin, hood uuid.UUID) domain.AdminAction {
	return domain.AdminAction{
		ID: uuid.New(), AdminID: &admin, Action: kind, TargetType: domain.TargetNeighborhood,
		TargetID: &hood, Reason: "conferido no mapa", CreatedAt: time.Now().Truncate(time.Microsecond),
	}
}

func borderLabels(t *testing.T, pool *pgxpool.Pool, admin uuid.UUID, kind domain.AdminActionKind) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT target_label FROM admin_actions WHERE admin_id = $1 AND action = $2`, admin, string(kind))
	require.NoError(t, err)
	labels, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	return labels
}

// Adicionar grava o par uma vez, com o registro no histórico; repetir (em qualquer ordem)
// é conflito e não duplica o par nem o registro; remover desfaz e registra.
func TestNeighborhoodRepo_AddAndRemoveBorderByAdmin(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	ids := newHoods(t, repo, "Vila Um", "Vila Dois")
	a, b := ids[0], ids[1]

	require.NoError(t, repo.AddBorderByAdmin(ctx, borderAction(domain.ActionAddBorder, admin, a), b))
	got, err := repo.Neighbors(ctx, b)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{a}, got, "vale nos dois sentidos")
	assert.Equal(t, []string{"Vila Um – Vila Dois"}, borderLabels(t, pool, admin, domain.ActionAddBorder))

	assert.ErrorIs(t, repo.AddBorderByAdmin(ctx, borderAction(domain.ActionAddBorder, admin, a), b), repository.ErrConflict)
	assert.ErrorIs(t, repo.AddBorderByAdmin(ctx, borderAction(domain.ActionAddBorder, admin, b), a), repository.ErrConflict, "ordem invertida")
	assert.Len(t, borderLabels(t, pool, admin, domain.ActionAddBorder), 1, "a recusa não grava registro")

	require.NoError(t, repo.RemoveBorderByAdmin(ctx, borderAction(domain.ActionRemoveBorder, admin, b), a))
	got, err = repo.Neighbors(ctx, a)
	require.NoError(t, err)
	assert.Empty(t, got)
	assert.Equal(t, []string{"Vila Dois – Vila Um"}, borderLabels(t, pool, admin, domain.ActionRemoveBorder))

	assert.ErrorIs(t, repo.RemoveBorderByAdmin(ctx, borderAction(domain.ActionRemoveBorder, admin, a), b), repository.ErrNotFound, "par que não existe")
	assert.Len(t, borderLabels(t, pool, admin, domain.ActionRemoveBorder), 1)
}

func TestNeighborhoodRepo_BorderByAdminRefusals(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	a := newHoods(t, repo, "Vila Um")[0]

	assert.ErrorIs(t, repo.AddBorderByAdmin(ctx, borderAction(domain.ActionAddBorder, admin, a), uuid.New()), repository.ErrNotFound, "bairro inexistente")
	assert.ErrorIs(t, repo.AddBorderByAdmin(ctx, borderAction(domain.ActionAddBorder, admin, uuid.New()), a), repository.ErrNotFound)
	assert.ErrorIs(t, repo.AddBorderByAdmin(ctx, borderAction(domain.ActionAddBorder, admin, a), a), repository.ErrSameNeighborhood, "bairro com ele mesmo")
	assert.ErrorIs(t, repo.RemoveBorderByAdmin(ctx, borderAction(domain.ActionRemoveBorder, admin, a), a), repository.ErrSameNeighborhood)
	assert.Empty(t, borderLabels(t, pool, admin, domain.ActionAddBorder))

	other := newHoods(t, repo, "Vila Dois")[0]
	assert.ErrorIs(t, repo.AddBorderByAdmin(ctx, borderAction(domain.ActionAddBorder, uuid.New(), a), other), repository.ErrInvalidReference, "admin apagado")
	got, err := repo.Neighbors(ctx, a)
	require.NoError(t, err)
	assert.Empty(t, got, "a fronteira não fica sem o registro")
}

// A cidade toda aparece no retrato como "Cunha (cidade toda)".
func TestNeighborhoodRepo_BorderLabelForWholeCity(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	city := uniqueCity()
	cunha, err := repo.Ensure(ctx, domain.Neighborhood{Name: "Cunha", City: city, State: "SP", Kind: domain.NeighborhoodCidade})
	require.NoError(t, err)
	centro := newHoods(t, repo, "Centro")[0]

	require.NoError(t, repo.AddBorderByAdmin(ctx, borderAction(domain.ActionAddBorder, admin, cunha.ID), centro))
	assert.Equal(t, []string{"Cunha (cidade toda) – Centro"}, borderLabels(t, pool, admin, domain.ActionAddBorder))
}

// A lista traz os números de cada bairro e a busca ignora caixa e acento.
func TestNeighborhoodRepo_AdminListCountsAndSearch(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	ids := newHoods(t, repo, "Jardim Álamo", "Vila Beta", "Vila Gama")
	a, b, c := ids[0], ids[1], ids[2]
	require.NoError(t, repo.AddBorder(ctx, a, b))
	require.NoError(t, repo.AddBorder(ctx, a, c))

	user := testutil.SeedUser(t, pool)
	_, err := pool.Exec(ctx, `UPDATE users SET neighborhood_id = $1 WHERE id = $2`, a, user)
	require.NoError(t, err)
	listings := repository.NewListingRepo(pool)
	for _, status := range []domain.ListingStatus{domain.ListingActive, domain.ListingActive, domain.ListingPaused} {
		l := testutil.NewListing(user, "Item")
		l.NeighborhoodID = &a
		l.Status = status
		require.NoError(t, listings.Create(ctx, l))
	}

	var city string
	require.NoError(t, pool.QueryRow(ctx, `SELECT city FROM neighborhoods WHERE id = $1`, a).Scan(&city))
	got, err := repo.AdminList(ctx, []string{city})
	require.NoError(t, err)
	require.Len(t, got, 3)
	assert.Equal(t, "Jardim Álamo", got[0].Name)
	assert.Equal(t, domain.AdminNeighborhood{Neighborhood: domain.Neighborhood{ID: a, Name: "Jardim Álamo", City: city, State: "SP", Kind: domain.NeighborhoodBairro},
		Users: 1, ActiveListings: 2, Borders: 2}, got[0])
	assert.Equal(t, 1, got[1].Borders)
	assert.Zero(t, got[1].Users)

	got, err = repo.AdminList(ctx, []string{"ALAMO", city})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, a, got[0].ID)

	nbs, err := repo.BorderNeighbors(ctx, a)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{b, c}, []uuid.UUID{nbs[0].ID, nbs[1].ID})
	_, err = repo.BorderNeighbors(ctx, uuid.New())
	assert.ErrorIs(t, err, repository.ErrNotFound)
}
