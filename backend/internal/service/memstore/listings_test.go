package memstore

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"example.com/cecap-marketplace/internal/domain"
)

// O memstore recusa o que a CHECK listings_price_period_only_rent recusa no Postgres, para
// os testes de service pegarem um caminho que grave aluguel sem período ou venda com período.
func TestListings_PeriodOnlyWithRent(t *testing.T) {
	ctx := context.Background()
	s := NewListings(NewUsers())
	month := domain.PeriodMonth
	listing := func(c domain.ListingCategory, p *domain.PricePeriod) domain.Listing {
		return domain.Listing{ID: uuid.New(), UserID: uuid.New(), Title: "Casa", Category: c, Period: p}
	}

	assert.ErrorIs(t, s.Create(ctx, listing(domain.CategoryRent, nil)), errPeriodOnlyRent, "aluguel sem período")
	assert.ErrorIs(t, s.Create(ctx, listing(domain.CategorySale, &month)), errPeriodOnlyRent, "venda com período")

	rent := listing(domain.CategoryRent, &month)
	require.NoError(t, s.Create(ctx, rent))

	toSale := rent
	toSale.Category = domain.CategorySale
	assert.ErrorIs(t, s.UpdateDetails(ctx, toSale), errPeriodOnlyRent, "venda que manteve o período")
	assert.ErrorIs(t, s.Update(ctx, toSale), errPeriodOnlyRent)

	toSale.Period = nil
	require.NoError(t, s.UpdateDetails(ctx, toSale), "venda sem período passa")
}
