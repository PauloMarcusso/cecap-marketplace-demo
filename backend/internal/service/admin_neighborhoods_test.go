package service_test

import (
	"context"
	"strings"
	"testing"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/service"
	"example.com/cecap-marketplace/internal/service/memstore"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdminBorders_Rules(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	admin := f.user(t)
	svc := service.NewAdminService(service.AdminDeps{
		Users: f.users, Overview: memstore.NewAdminOverview(f.users, f.listings),
		Neighborhoods: memstore.NewAdminNeighborhoods(f.hoods, f.users, f.listings),
	})
	all := f.hoods.All()
	cecap, barros, fatima := all[0].ID, all[1].ID, all[2].ID

	var verr *service.ValidationError
	require.ErrorAs(t, svc.AddBorder(ctx, admin, barros, barros, ""), &verr)
	assert.Equal(t, "neighbor_id", verr.Field)
	require.ErrorAs(t, svc.AddBorder(ctx, admin, barros, fatima, strings.Repeat("a", 501)), &verr)
	assert.Equal(t, "reason", verr.Field)
	assert.ErrorIs(t, svc.AddBorder(ctx, admin, barros, cecap, ""), service.ErrBorderExists)
	assert.ErrorIs(t, svc.AddBorder(ctx, admin, barros, uuid.New(), ""), repository.ErrNotFound)
	assert.ErrorIs(t, svc.RemoveBorder(ctx, admin, barros, fatima, ""), repository.ErrNotFound)

	require.NoError(t, svc.AddBorder(ctx, admin, barros, fatima, " ok "))
	n, err := f.hoods.Neighbors(ctx, fatima)
	require.NoError(t, err)
	assert.ElementsMatch(t, []uuid.UUID{cecap, barros}, n)
	assert.ErrorIs(t, svc.AddBorder(ctx, admin, fatima, barros, ""), service.ErrBorderExists)

	require.NoError(t, svc.RemoveBorder(ctx, admin, fatima, barros, ""))
	n, _ = f.hoods.Neighbors(ctx, barros)
	assert.Equal(t, []uuid.UUID{cecap}, n)
	assert.True(t, domain.ActionAddBorder.Valid() && domain.ActionRemoveBorder.Valid())
}
