package service_test

import (
	"context"
	"testing"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func propertyInput(purpose domain.ListingPurpose, typ domain.PropertyType) service.ListingInput {
	in := saleInput()
	in.Title, in.Category, in.Price = "Casa com quintal", domain.CategoryProperty, ptr(300000.0)
	in.Purpose, in.PropertyType = &purpose, &typ
	if purpose == domain.PurposeRent {
		in.Price, in.Period = ptr(1500.0), ptr(domain.PeriodMonth)
	}
	return in
}

func TestCreateProperty_SaveFieldsAndDiscardsPeriodOnSale(t *testing.T) {
	f := newListingFixture(t)
	owner := f.user(t)
	in := propertyInput(domain.PurposeSale, domain.PropertyHouse)
	in.Period = ptr(domain.PeriodMonth) // ignorado na venda

	l, err := f.svc.Create(context.Background(), owner, in)

	require.NoError(t, err)
	assert.Equal(t, domain.PurposeSale, *l.Purpose)
	assert.Equal(t, domain.PropertyHouse, *l.PropertyType)
	assert.Nil(t, l.Period)
}

func TestCreateProperty_RentKeepsPeriod(t *testing.T) {
	f := newListingFixture(t)

	l, err := f.svc.Create(context.Background(), f.user(t), propertyInput(domain.PurposeRent, domain.PropertyRoom))

	require.NoError(t, err)
	assert.Equal(t, domain.PeriodMonth, *l.Period)
}

func TestCreateProperty_Validation(t *testing.T) {
	bad := domain.ListingPurpose("troca")
	badType := domain.PropertyType("castelo")
	cases := map[string]struct {
		mutate func(*service.ListingInput)
		field  string
	}{
		"sem finalidade":      {func(in *service.ListingInput) { in.Purpose = nil }, "purpose"},
		"finalidade inválida": {func(in *service.ListingInput) { in.Purpose = &bad }, "purpose"},
		"sem tipo":            {func(in *service.ListingInput) { in.PropertyType = nil }, "property_type"},
		"tipo inválido":       {func(in *service.ListingInput) { in.PropertyType = &badType }, "property_type"},
		"sem preço":           {func(in *service.ListingInput) { in.Price = nil }, "price"},
		"preço zero":          {func(in *service.ListingInput) { in.Price = ptr(0.0) }, "price"},
	}
	for name, tc := range cases {
		f := newListingFixture(t)
		in := propertyInput(domain.PurposeSale, domain.PropertyHouse)
		tc.mutate(&in)

		_, err := f.svc.Create(context.Background(), f.user(t), in)

		assertInvalidField(t, err, tc.field, name)
	}
}

func TestCreateProperty_RentRequiresValidPeriod(t *testing.T) {
	year := domain.PricePeriod("year")
	for name, p := range map[string]*domain.PricePeriod{"ausente": nil, "inválido": &year} {
		f := newListingFixture(t)
		in := propertyInput(domain.PurposeRent, domain.PropertyApartment)
		in.Period = p

		_, err := f.svc.Create(context.Background(), f.user(t), in)

		assertInvalidField(t, err, "period", name)
	}
}

func TestUpdateProperty_RequiresFieldsAndDropsThemOutsideProperty(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, err := f.svc.Create(ctx, owner, propertyInput(domain.PurposeSale, domain.PropertyLand))
	require.NoError(t, err)

	in := propertyInput(domain.PurposeSale, domain.PropertyLand)
	in.Purpose = nil
	_, err = f.svc.Update(ctx, owner, l.ID, in)
	assertInvalidField(t, err, "purpose", "edição sem finalidade")

	got, err := f.svc.Update(ctx, owner, l.ID, saleInput())
	require.NoError(t, err)
	assert.Nil(t, got.Purpose, "ao sair de Imóveis, finalidade e tipo saem")
	assert.Nil(t, got.PropertyType)

	typ, purpose := domain.PropertyHouse, domain.PurposeSale
	other := saleInput()
	other.Purpose, other.PropertyType = &purpose, &typ
	got, err = f.svc.Create(ctx, owner, other)
	require.NoError(t, err)
	assert.Nil(t, got.Purpose, "fora de Imóveis, o campo enviado é descartado")
}

func TestFeed_PropertyFilters(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	houseSale := f.publishIn(t, hoodCecap, 1, propertyInput(domain.PurposeSale, domain.PropertyHouse))[0]
	aptRent := f.publishIn(t, hoodCecap, 1, propertyInput(domain.PurposeRent, domain.PropertyApartment))[0]
	houseRent := f.publishIn(t, hoodCecap, 1, propertyInput(domain.PurposeRent, domain.PropertyHouse))[0]
	plain := f.publishIn(t, hoodCecap, 1, saleInput())[0]
	rent := saleInput()
	rent.Category, rent.Period = domain.CategoryRent, ptr(domain.PeriodMonth)
	plainRent := f.publishIn(t, hoodCecap, 1, rent)[0]

	ids := func(cat domain.ListingCategory, p domain.ListingPurpose, ty domain.PropertyType, q string) []uuid.UUID {
		page, err := f.svc.FeedFiltered(ctx, service.ScopeAll, cat, p, ty, q, 1, nil)
		require.NoError(t, err)
		return idsOf(page.Items)
	}
	assert.ElementsMatch(t, []uuid.UUID{houseSale, aptRent, houseRent}, ids(domain.CategoryProperty, "", "", ""))
	assert.ElementsMatch(t, []uuid.UUID{aptRent, houseRent}, ids(domain.CategoryProperty, domain.PurposeRent, "", ""))
	assert.ElementsMatch(t, []uuid.UUID{houseSale, houseRent}, ids(domain.CategoryProperty, "", domain.PropertyHouse, ""))
	assert.Equal(t, []uuid.UUID{houseRent}, ids(domain.CategoryProperty, domain.PurposeRent, domain.PropertyHouse, ""))
	assert.ElementsMatch(t, []uuid.UUID{houseSale, houseRent}, ids(domain.CategoryProperty, "", domain.PropertyHouse, "quintal"), "com busca")
	assert.Empty(t, ids(domain.CategoryProperty, "", "", "bicicleta"))
	assert.Equal(t, []uuid.UUID{plain}, ids(domain.CategorySale, "", "", ""), "Venda não traz imóveis")
	assert.Equal(t, []uuid.UUID{plainRent}, ids(domain.CategoryRent, "", "", ""), "Aluguel não traz imóveis")
}

func TestFeed_PropertyFiltersInvalid(t *testing.T) {
	f := newListingFixture(t)
	_, err := f.svc.FeedFiltered(context.Background(), service.ScopeAll, "", "troca", "", "", 1, nil)
	assertInvalidField(t, err, "purpose", "finalidade")
	_, err = f.svc.FeedFiltered(context.Background(), service.ScopeAll, "", "", "castelo", "", 1, nil)
	assertInvalidField(t, err, "property_type", "tipo")
}

// O complemento com vizinhos usa os mesmos filtros, na contagem e na consulta.
func TestFeed_NeighborhoodScopeCompletionRespectsPropertyFilters(t *testing.T) {
	f := newListingFixture(t)
	f.publishIn(t, hoodBarros, service.DefaultFeedFillMin+1, saleInput()) // outras categorias não contam
	ownRent := f.publishIn(t, hoodBarros, 1, propertyInput(domain.PurposeRent, domain.PropertyHouse))[0]
	f.publishIn(t, hoodCecap, 1, propertyInput(domain.PurposeSale, domain.PropertyHouse))
	nearRent := f.publishIn(t, hoodCecap, 1, propertyInput(domain.PurposeRent, domain.PropertyHouse))[0]
	f.publishIn(t, hoodCecap, 1, propertyInput(domain.PurposeRent, domain.PropertyLand))
	viewer := f.userIn(t, hoodBarros)

	page, err := f.svc.FeedFiltered(context.Background(), service.ScopeNeighborhood, domain.CategoryProperty,
		domain.PurposeRent, domain.PropertyHouse, "", 1, &viewer)

	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{ownRent, nearRent}, idsOf(page.Items))
	assert.True(t, page.CompletedWithNeighbors)
}

func assertInvalidField(t *testing.T, err error, field, msg string) {
	t.Helper()
	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr, msg)
	assert.Equal(t, field, verr.Field, msg)
}
