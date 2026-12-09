package repository_test

import (
	"context"
	"sync"
	"testing"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/testutil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// uniqueCity evita colisão com bairros de outros testes no banco compartilhado.
func uniqueCity() string { return "Cidade " + uuid.NewString()[:8] }

func TestNeighborhoodRepo_EnsureReusesExistingIgnoringCaseAccentsAndSpaces(t *testing.T) {
	repo := repository.NewNeighborhoodRepo(testutil.Pool(t))
	ctx := context.Background()

	got, err := repo.Ensure(ctx, domain.Neighborhood{Name: "  VILA FATIMA ", City: "guarulhos", State: "sp", Kind: domain.NeighborhoodBairro})

	require.NoError(t, err)
	assert.Equal(t, "Vila Fátima", got.Name, "liga ao bairro já cadastrado, sem criar outro")
	assert.Equal(t, domain.NeighborhoodBairro, got.Kind)
	all, err := repo.List(ctx)
	require.NoError(t, err)
	n := 0
	for _, h := range all {
		if h.Name == "Vila Fátima" && h.City == "Guarulhos" {
			n++
		}
	}
	assert.Equal(t, 1, n)
}

func TestNeighborhoodRepo_EnsureCreatesNewNeighborhood(t *testing.T) {
	repo := repository.NewNeighborhoodRepo(testutil.Pool(t))
	ctx := context.Background()
	city := uniqueCity()

	created, err := repo.Ensure(ctx, domain.Neighborhood{Name: "Vila Miriam", City: city, State: "SP", Kind: domain.NeighborhoodBairro})
	require.NoError(t, err)
	assert.NotEqual(t, uuid.Nil, created.ID)
	assert.Equal(t, domain.Neighborhood{ID: created.ID, Name: "Vila Miriam", City: city, State: "SP", Kind: domain.NeighborhoodBairro}, created)

	again, err := repo.Ensure(ctx, domain.Neighborhood{Name: "vila miriam", City: city, State: "SP", Kind: domain.NeighborhoodBairro})
	require.NoError(t, err)
	assert.Equal(t, created, again)

	whole, err := repo.Ensure(ctx, domain.Neighborhood{Name: city, City: city, State: "SP", Kind: domain.NeighborhoodCidade})
	require.NoError(t, err)
	assert.NotEqual(t, created.ID, whole.ID)
	assert.Equal(t, domain.NeighborhoodCidade, whole.Kind)
}

// Cadastros simultâneos no mesmo bairro novo não criam duplicado.
func TestNeighborhoodRepo_EnsureIsSafeUnderConcurrency(t *testing.T) {
	repo := repository.NewNeighborhoodRepo(testutil.Pool(t))
	ctx := context.Background()
	city := uniqueCity()

	const n = 8
	ids := make([]uuid.UUID, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h, err := repo.Ensure(ctx, domain.Neighborhood{Name: "Jardim Novo", City: city, State: "SP", Kind: domain.NeighborhoodBairro})
			ids[i], errs[i] = h.ID, err
		}()
	}
	wg.Wait()

	for i := range n {
		require.NoError(t, errs[i])
		assert.Equal(t, ids[0], ids[i])
	}
}
