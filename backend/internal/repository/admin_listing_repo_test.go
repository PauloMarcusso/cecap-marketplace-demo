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

// newHood cria um bairro só deste teste (cidade única) e devolve o ID.
func newHood(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	h, err := repository.NewNeighborhoodRepo(pool).Ensure(context.Background(), domain.Neighborhood{
		Name: "Bairro Teste", City: uniqueCity(), State: "SP", Kind: domain.NeighborhoodBairro,
	})
	require.NoError(t, err)
	return h.ID
}

// A lista do admin usa o mesmo ListingFilter: sem status, vêm anúncios em qualquer
// situação; os filtros de status, categoria, bairro, dono e busca se combinam, e a
// paginação segue a ordem de sempre (mais novos primeiro).
func TestListingRepo_ListAnyStatusWithAdminFilters(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewListingRepo(pool)
	ctx := context.Background()
	owner := testutil.SeedUser(t, pool)
	other := testutil.SeedUser(t, pool)
	hood, otherHood := newHood(t, pool), newHood(t, pool)

	base := time.Now().Truncate(time.Microsecond)
	mk := func(user uuid.UUID, h uuid.UUID, title string, status domain.ListingStatus, cat domain.ListingCategory, age time.Duration) domain.Listing {
		l := testutil.NewListing(user, title)
		l.NeighborhoodID, l.Status, l.Category, l.CreatedAt = &h, status, cat, base.Add(-age)
		if cat == domain.CategorySale {
			price := 10.0
			l.Price = &price
		}
		require.NoError(t, repo.Create(ctx, l))
		return l
	}
	active := mk(owner, hood, "Bicicleta ativa", domain.ListingActive, domain.CategorySale, 1*time.Minute)
	paused := mk(owner, hood, "Geladeira pausada", domain.ListingPaused, domain.CategoryGiveaway, 2*time.Minute)
	sold := mk(owner, hood, "Bicicleta vendida", domain.ListingSold, domain.CategorySale, 3*time.Minute)
	expired := mk(owner, hood, "Sofá expirado", domain.ListingExpired, domain.CategoryGiveaway, 4*time.Minute)
	elsewhere := mk(other, otherHood, "Bicicleta de outro bairro", domain.ListingPaused, domain.CategorySale, 5*time.Minute)

	ids := func(f repository.ListingFilter) []uuid.UUID {
		t.Helper()
		got, err := repo.List(ctx, f)
		require.NoError(t, err)
		out := []uuid.UUID{}
		for _, l := range got {
			out = append(out, l.ID)
		}
		return out
	}
	hoods := []uuid.UUID{hood, otherHood}

	assert.Equal(t, []uuid.UUID{active.ID, paused.ID, sold.ID, expired.ID, elsewhere.ID},
		ids(repository.ListingFilter{NeighborhoodIDs: hoods}), "qualquer status, mais novos primeiro")
	assert.Equal(t, []uuid.UUID{paused.ID, elsewhere.ID},
		ids(repository.ListingFilter{NeighborhoodIDs: hoods, Status: domain.ListingPaused}))
	assert.Equal(t, []uuid.UUID{active.ID, sold.ID, elsewhere.ID},
		ids(repository.ListingFilter{NeighborhoodIDs: hoods, Category: domain.CategorySale}))
	assert.Equal(t, []uuid.UUID{elsewhere.ID},
		ids(repository.ListingFilter{NeighborhoodIDs: []uuid.UUID{otherHood}}), "filtro por bairro")
	assert.Equal(t, []uuid.UUID{elsewhere.ID},
		ids(repository.ListingFilter{NeighborhoodIDs: hoods, UserID: &other}), "filtro por dono")
	assert.Equal(t, []uuid.UUID{active.ID, sold.ID, elsewhere.ID},
		ids(repository.ListingFilter{NeighborhoodIDs: hoods, Words: []string{"bicicleta"}}), "busca no título")
	assert.Equal(t, []uuid.UUID{sold.ID},
		ids(repository.ListingFilter{
			NeighborhoodIDs: []uuid.UUID{hood}, UserID: &owner, Status: domain.ListingSold,
			Category: domain.CategorySale, Words: []string{"bicicleta"},
		}), "filtros combinados")
	assert.Equal(t, []uuid.UUID{paused.ID, sold.ID},
		ids(repository.ListingFilter{NeighborhoodIDs: hoods, Limit: 2, Offset: 1}), "paginação")
	assert.Empty(t, ids(repository.ListingFilter{NeighborhoodIDs: hoods, Limit: 2, Offset: 10}))
}

func TestUserRepo_Owners(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewUserRepo(pool)
	ctx := context.Background()
	a, b := testutil.SeedUser(t, pool), testutil.SeedUser(t, pool)

	got, err := repo.Owners(ctx, []uuid.UUID{a, b, a, uuid.New()})
	require.NoError(t, err)
	assert.Equal(t, map[uuid.UUID]domain.ListingOwner{
		a: {Name: "Usuário Teste", Email: "test_" + a.String() + "@test.com"},
		b: {Name: "Usuário Teste", Email: "test_" + b.String() + "@test.com"},
	}, got, "quem não existe fica de fora")

	got, err = repo.Owners(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, got)
}
