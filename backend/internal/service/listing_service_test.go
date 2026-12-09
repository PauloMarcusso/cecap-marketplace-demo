package service_test

import (
	"bytes"
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/service"
	"example.com/cecap-marketplace/internal/service/memstore"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var t0 = time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)

type listingFixture struct {
	svc      *service.ListingService
	users    *memstore.Users
	listings *memstore.Listings
	files    *memstore.Files
	clock    *time.Time
	mailer   *memstore.Notifier
	hoods    *memstore.Neighborhoods
	actions  *memstore.AdminActions
	admin    *service.AdminService
	reports  *memstore.Reports
	report   *service.ReportService
}

func newListingFixture(t *testing.T) *listingFixture {
	t.Helper()
	hoods := memstore.CecapNeighborhoods()
	users := memstore.NewUsersIn(hoods)
	listings := memstore.NewListings(users)
	files := memstore.NewFiles()
	mailer := memstore.NewNotifier()
	actions := memstore.NewAdminActions(users, listings)
	svc := service.NewListingService(service.ListingDeps{
		Listings: listings, Users: users, Borders: hoods, Files: files, Notifier: mailer, AppURL: "http://app.test",
	})
	clock := t0
	svc.Now = func() time.Time { return clock }
	admin := service.NewAdminService(service.AdminDeps{
		Users: users, Actions: actions, Overview: memstore.NewAdminOverview(users, listings), Notifier: mailer,
	})
	admin.Now = func() time.Time { return clock }
	reports := memstore.NewReports(users, listings)
	report := service.NewReportService(service.ReportDeps{Reports: reports, Listings: listings, Users: users})
	report.Now = func() time.Time { return clock }
	return &listingFixture{
		svc: svc, users: users, listings: listings, files: files, clock: &clock, mailer: mailer, hoods: hoods,
		actions: actions, admin: admin, reports: reports, report: report,
	}
}

// Bairros dos usuários de teste. Vila Miriam não vem cadastrada: é criada no primeiro uso,
// como no cadastro. noHood é o usuário sem bairro ligado.
const (
	hoodCecap  = "Parque Cecap"
	hoodBarros = "Vila Barros"
	hoodMiriam = "Vila Miriam"
	noHood     = ""
)

// adminUser cria um admin (morador do Parque Cecap com is_admin).
func (f *listingFixture) adminUser(t *testing.T) uuid.UUID {
	t.Helper()
	id := f.user(t)
	f.users.SetAdmin(id, true)
	return id
}

// user cria um morador do Parque Cecap com cadastro completo (pode publicar).
func (f *listingFixture) user(t *testing.T) uuid.UUID { return f.userIn(t, hoodCecap) }

// userIn cria um usuário com cadastro completo e e-mail confirmado, ligado ao bairro pedido.
func (f *listingFixture) userIn(t *testing.T, hood string) uuid.UUID {
	t.Helper()
	id := f.unconfirmedIn(t, hood)
	require.NoError(t, f.users.ConfirmEmail(context.Background(), id, t0))
	return id
}

// unconfirmedIn cria um usuário como userIn, mas que ainda não confirmou o e-mail.
func (f *listingFixture) unconfirmedIn(t *testing.T, hood string) uuid.UUID {
	t.Helper()
	return f.userWith(t, hood, func(*domain.User) {})
}

// userWith cria um usuário como unconfirmedIn e aplica edit antes de gravar, para tirar
// um item do cadastro.
func (f *listingFixture) userWith(t *testing.T, hood string, edit func(*domain.User)) uuid.UUID {
	t.Helper()
	u := domain.User{ID: uuid.New(), Name: "Maria", Phone: "11988880000"}
	u.Email = u.ID.String() + "@x.com"
	if hood != noHood {
		h, err := f.hoods.Ensure(context.Background(), domain.Neighborhood{Name: hood, City: "Guarulhos", State: "SP", Kind: domain.NeighborhoodBairro})
		require.NoError(t, err)
		u.NeighborhoodID = &h.ID
	}
	edit(&u)
	require.NoError(t, f.users.Create(context.Background(), u))
	return u.ID
}

func ptr[T any](v T) *T { return &v }

func saleInput() service.ListingInput {
	return service.ListingInput{
		Title: "Bicicleta aro 29", Category: domain.CategorySale, Price: ptr(450.0),
		ContactWhatsApp: ptr("11988887777"), ContactVisibility: domain.ContactRegistered,
	}
}

func TestCreate_SetsActiveAnd30DayExpiry(t *testing.T) {
	f := newListingFixture(t)
	l, err := f.svc.Create(context.Background(), f.user(t), saleInput())

	require.NoError(t, err)
	assert.Equal(t, domain.ListingActive, l.Status)
	assert.Equal(t, t0.Add(30*24*time.Hour), l.ExpiresAt)
}

func TestCreate_AnyNeighborhoodCanPublish(t *testing.T) {
	for _, hood := range []string{hoodCecap, hoodBarros, hoodMiriam} {
		f := newListingFixture(t)

		l, err := f.svc.Create(context.Background(), f.userIn(t, hood), saleInput())

		require.NoError(t, err, hood)
		require.NotNil(t, l.NeighborhoodName, hood)
		assert.Equal(t, hood, *l.NeighborhoodName, "o anúncio recebe o bairro de quem publicou")
	}
}

// Cada item que falta no cadastro tem a sua recusa, sempre a do primeiro item pendente.
// Nenhuma cita bairro.
func TestCreate_IncompleteProfileCannotPublish(t *testing.T) {
	cases := map[string]struct {
		hood string
		edit func(*domain.User)
		want string
	}{
		"sem nome":                  {hoodMiriam, func(u *domain.User) { u.Name = "  " }, service.NameToPublish},
		"sem e-mail confirmado":     {hoodMiriam, func(u *domain.User) { u.EmailConfirmedAt = nil }, service.ConfirmEmailToPublish},
		"sem telefone nem WhatsApp": {hoodMiriam, func(u *domain.User) { u.Phone, u.WhatsApp = "", " " }, service.PhoneToPublish},
		"sem bairro":                {noHood, func(*domain.User) {}, service.NeighborhoodToPublish},
		"sem e-mail e sem telefone: o e-mail vem antes": {hoodMiriam, func(u *domain.User) { u.EmailConfirmedAt, u.Phone = nil, "" }, service.ConfirmEmailToPublish},
		"sem nome e sem e-mail: o nome vem antes":       {hoodMiriam, func(u *domain.User) { u.Name, u.EmailConfirmedAt = "", nil }, service.NameToPublish},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newListingFixture(t)
			owner := f.userWith(t, tc.hood, func(u *domain.User) {
				u.EmailConfirmedAt = &t0
				tc.edit(u)
			})

			_, err := f.svc.Create(context.Background(), owner, saleInput())

			var perr *service.PublishNotAllowedError
			require.ErrorAs(t, err, &perr)
			assert.Equal(t, tc.want, perr.Message)
			assert.NotContains(t, perr.Message, "bairro")
		})
	}
}

func TestPublishRefusals_Texts(t *testing.T) {
	assert.Equal(t, "Informe seu nome para anunciar", service.NameToPublish)
	assert.Equal(t, "Confirme seu e-mail para anunciar", service.ConfirmEmailToPublish)
	assert.Equal(t, "Informe um telefone ou WhatsApp para anunciar", service.PhoneToPublish)
	assert.Equal(t, "Informe seu CEP para anunciar", service.NeighborhoodToPublish)
}

func TestCreate_WhatsAppAloneCompletesProfile(t *testing.T) {
	f := newListingFixture(t)
	owner := f.userWith(t, hoodMiriam, func(u *domain.User) {
		u.Phone, u.WhatsApp, u.EmailConfirmedAt = "", "11977776666", &t0
	})

	_, err := f.svc.Create(context.Background(), owner, saleInput())

	assert.NoError(t, err)
}

// Sem o campo, o contato vai para "Todos" (registered): o padrão é o de mais alcance.
func TestCreate_DefaultVisibilityIsRegistered(t *testing.T) {
	f := newListingFixture(t)
	in := saleInput()
	in.ContactVisibility = ""

	l, err := f.svc.Create(context.Background(), f.user(t), in)

	require.NoError(t, err)
	assert.Equal(t, domain.ContactRegistered, l.ContactVisibility)
}

// Editar sem o campo mantém a visibilidade salva: a mudança do padrão não abre o contato
// de um anúncio "Só do meu bairro" já publicado.
func TestUpdate_WithoutVisibilityKeepsSaved(t *testing.T) {
	f := newListingFixture(t)
	owner := f.user(t)
	l, err := f.svc.Create(context.Background(), owner, neighborhoodOnlyInput())
	require.NoError(t, err)
	in := saleInput()
	in.ContactVisibility = ""

	got, err := f.svc.Update(context.Background(), owner, l.ID, in)

	require.NoError(t, err)
	assert.Equal(t, domain.ContactNeighborhoodOnly, got.ContactVisibility)
}

func TestCreate_OldVisibilitiesAreInvalid(t *testing.T) {
	for _, v := range []domain.ContactVisibility{"public", "registered_only", "cecap_only"} {
		f := newListingFixture(t)
		in := saleInput()
		in.ContactVisibility = v

		_, err := f.svc.Create(context.Background(), f.user(t), in)

		var verr *service.ValidationError
		require.ErrorAs(t, err, &verr, v)
		assert.Equal(t, "contact_visibility", verr.Field, v)
	}
}

func neighborhoodOnlyInput() service.ListingInput {
	in := saleInput()
	in.ContactVisibility = domain.ContactNeighborhoodOnly
	return in
}

// "Só do meu bairro" aparece para logado confirmado do bairro do anúncio, que é o de
// quem publicou (não o Parque Cecap).
func TestFeed_NeighborhoodOnlyVisibleToSameNeighborhood(t *testing.T) {
	f := newListingFixture(t)
	_, err := f.svc.Create(context.Background(), f.userIn(t, hoodBarros), neighborhoodOnlyInput())
	require.NoError(t, err)
	viewer := f.userIn(t, hoodBarros)

	page, err := f.svc.Feed(context.Background(), service.ScopeAll, "", "", 1, &viewer)

	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Nil(t, page.Items[0].ContactWhatsApp, "o feed nunca traz contato")
	assert.Nil(t, page.Items[0].ContactPhone)
	assert.Empty(t, page.Items[0].ContactHiddenReason)
}

// Para outro bairro (inclusive o Parque Cecap, vizinho da Vila Barros) o contato some com
// motivo próprio, e o anúncio traz o nome do bairro para o app citá-lo.
func TestFeed_NeighborhoodOnlyHiddenFromOtherNeighborhood(t *testing.T) {
	for _, hood := range []string{hoodCecap, hoodMiriam} {
		f := newListingFixture(t)
		_, err := f.svc.Create(context.Background(), f.userIn(t, hoodBarros), neighborhoodOnlyInput())
		require.NoError(t, err)
		viewer := f.userIn(t, hood)

		page, err := f.svc.Feed(context.Background(), service.ScopeAll, "", "", 1, &viewer)

		require.NoError(t, err)
		require.Len(t, page.Items, 1)
		got := page.Items[0]
		assert.Nil(t, got.ContactWhatsApp, hood)
		assert.Nil(t, got.ContactPhone, hood)
		assert.Equal(t, domain.HiddenNeighborhoodOnly, got.ContactHiddenReason, hood)
		require.NotNil(t, got.NeighborhoodName, hood)
		assert.Equal(t, hoodBarros, *got.NeighborhoodName, hood)
	}
}

func TestFeed_NeighborhoodOnlyHiddenFromAnonymousAsLoginRequired(t *testing.T) {
	f := newListingFixture(t)
	_, err := f.svc.Create(context.Background(), f.user(t), neighborhoodOnlyInput())
	require.NoError(t, err)

	page, err := f.svc.Feed(context.Background(), service.ScopeAll, "", "", 1, nil)

	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Nil(t, page.Items[0].ContactWhatsApp)
	assert.Equal(t, domain.HiddenLoginRequired, page.Items[0].ContactHiddenReason)
}

// Anúncio antigo sem bairro: "só do meu bairro" não casa com ninguém além do dono.
func TestGet_NeighborhoodOnlyWithoutListingNeighborhoodStaysHidden(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	l := testListing(f.user(t))
	l.ContactVisibility = domain.ContactNeighborhoodOnly
	require.NoError(t, f.listings.Create(ctx, l))
	for _, viewer := range []uuid.UUID{f.user(t), f.userIn(t, noHood)} {
		got, err := f.svc.Get(ctx, l.ID, &viewer)

		require.NoError(t, err)
		assert.Nil(t, got.ContactWhatsApp)
		assert.Equal(t, domain.HiddenNeighborhoodOnly, got.ContactHiddenReason)
	}
}

func TestFeed_RegisteredVisibleToAnyConfirmedNeighborhood(t *testing.T) {
	f := newListingFixture(t)
	in := saleInput()
	in.ContactVisibility = domain.ContactRegistered
	_, err := f.svc.Create(context.Background(), f.userIn(t, hoodBarros), in)
	require.NoError(t, err)

	for _, viewer := range []uuid.UUID{f.user(t), f.userIn(t, hoodMiriam), f.userIn(t, noHood)} {
		page, err := f.svc.Feed(context.Background(), service.ScopeAll, "", "", 1, &viewer)

		require.NoError(t, err)
		require.Len(t, page.Items, 1)
		assert.Nil(t, page.Items[0].ContactWhatsApp, "o feed nunca traz contato")
		assert.Nil(t, page.Items[0].ContactPhone)
		assert.Empty(t, page.Items[0].ContactHiddenReason)
	}
}

func TestGet_RegisteredAnonymousReasonLoginRequired(t *testing.T) {
	f := newListingFixture(t)
	in := saleInput()
	in.ContactVisibility = domain.ContactRegistered
	l, err := f.svc.Create(context.Background(), f.user(t), in)
	require.NoError(t, err)

	got, err := f.svc.Get(context.Background(), l.ID, nil)

	require.NoError(t, err)
	assert.Nil(t, got.ContactWhatsApp)
	assert.Equal(t, domain.HiddenLoginRequired, got.ContactHiddenReason)
}

func TestGet_OwnerAlwaysSeesContact(t *testing.T) {
	f := newListingFixture(t)
	owner := f.userIn(t, hoodBarros)
	l, err := f.svc.Create(context.Background(), owner, neighborhoodOnlyInput())
	require.NoError(t, err)

	got, err := f.svc.Get(context.Background(), l.ID, &owner)

	require.NoError(t, err)
	require.NotNil(t, got.ContactWhatsApp)
	assert.Empty(t, got.ContactHiddenReason)
}

// Quem não pode anunciar (anúncio antigo de usuário sem telefone) encerra o que tem, mas
// não mantém o anúncio no ar: renovar, reativar e enviar fotos são recusados.
func TestIncompleteOwner_CanWindDownButNotKeepListingAlive(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.userWith(t, hoodMiriam, func(u *domain.User) { u.EmailConfirmedAt, u.Phone = &t0, "" })
	old := testListing(owner)
	require.NoError(t, f.listings.Create(ctx, old))

	var perr *service.PublishNotAllowedError
	_, err := f.svc.Renew(ctx, owner, old.ID)
	require.ErrorAs(t, err, &perr, "renovar")
	assert.Equal(t, service.PhoneToPublish, perr.Message)
	_, err = f.svc.AddPhotos(ctx, owner, old.ID, []service.PhotoUpload{photo(pngBytes)})
	require.ErrorAs(t, err, &perr, "enviar fotos")
	assert.Empty(t, f.files.Keys(), "nenhuma foto enviada")

	paused, err := f.svc.SetStatus(ctx, owner, old.ID, domain.ListingPaused)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingPaused, paused.Status)
	_, err = f.svc.SetStatus(ctx, owner, old.ID, domain.ListingActive)
	require.ErrorAs(t, err, &perr, "reativar")

	sold, err := f.svc.SetStatus(ctx, owner, old.ID, domain.ListingSold)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingSold, sold.Status)
	require.NoError(t, f.svc.Delete(ctx, owner, old.ID))
}

// countingUsers conta as leituras de usuário, para provar que a situação de quem vê só
// é consultada quando algum anúncio depende dela.
type countingUsers struct {
	*memstore.Users
	gets int
}

func (c *countingUsers) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	c.gets++
	return c.Users.GetByID(ctx, id)
}

func TestFeedAndGet_ReadViewerOnlyWhenNeeded(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner, viewer := f.user(t), f.user(t)
	users := &countingUsers{Users: f.users}
	svc := service.NewListingService(service.ListingDeps{Listings: f.listings, Users: users})

	mine := testListing(viewer)
	mine.ContactVisibility = domain.ContactNeighborhoodOnly
	require.NoError(t, f.listings.Create(ctx, mine))

	_, err := svc.Feed(ctx, service.ScopeAll, "", "", 1, &viewer)
	require.NoError(t, err)
	_, err = svc.Get(ctx, mine.ID, &viewer)
	require.NoError(t, err)
	_, err = svc.Feed(ctx, service.ScopeAll, "", "", 1, nil)
	require.NoError(t, err)
	assert.Zero(t, users.gets, "anúncio do próprio dono e visitante não consultam quem vê")

	other := testListing(owner)
	require.NoError(t, f.listings.Create(ctx, other))
	got, err := svc.Get(ctx, other.ID, &viewer)
	require.NoError(t, err)
	assert.Equal(t, 1, users.gets, "anúncio de outra pessoa consulta bairro e confirmação")
	assert.NotNil(t, got.ContactWhatsApp)
}

func testListing(owner uuid.UUID) domain.Listing {
	return domain.Listing{
		ID: uuid.New(), UserID: owner, Title: "Anúncio antigo", Category: domain.CategoryGiveaway,
		Photos: []string{}, ContactWhatsApp: ptr("11988887777"), ContactVisibility: domain.ContactRegistered,
		Status: domain.ListingActive, ExpiresAt: t0.Add(24 * time.Hour), CreatedAt: t0,
	}
}

func TestCreate_Validation(t *testing.T) {
	cases := map[string]struct {
		mutate func(*service.ListingInput)
		field  string
	}{
		"venda sem preço":         {func(in *service.ListingInput) { in.Price = nil }, "price"},
		"venda com preço zero":    {func(in *service.ListingInput) { in.Price = ptr(0.0) }, "price"},
		"serviço preço negativo":  {func(in *service.ListingInput) { in.Category = domain.CategoryService; in.Price = ptr(-1.0) }, "price"},
		"venda acima do limite":   {func(in *service.ListingInput) { in.Price = ptr(100000000.0) }, "price"},
		"serviço acima do limite": {func(in *service.ListingInput) { in.Category = domain.CategoryService; in.Price = ptr(1e15) }, "price"},
		"título curto":            {func(in *service.ListingInput) { in.Title = " ab " }, "title"},
		"categoria inválida":      {func(in *service.ListingInput) { in.Category = "troca" }, "category"},
		"sem contato":             {func(in *service.ListingInput) { in.ContactWhatsApp = ptr("  ") }, "contact"},
		"visibilidade inválida":   {func(in *service.ListingInput) { in.ContactVisibility = "amigos" }, "contact_visibility"},
		"aluguel sem preço":       {func(in *service.ListingInput) { *in = rentInput(); in.Price = nil }, "price"},
		"aluguel com preço zero":  {func(in *service.ListingInput) { *in = rentInput(); in.Price = ptr(0.0) }, "price"},
		"aluguel sem preço nem período": {func(in *service.ListingInput) {
			*in = rentInput()
			in.Price, in.Period = nil, nil
		}, "price"},
		"aluguel acima do limite": {func(in *service.ListingInput) { *in = rentInput(); in.Price = ptr(1e15) }, "price"},
		"aluguel sem período":     {func(in *service.ListingInput) { *in = rentInput(); in.Period = nil }, "period"},
		"aluguel período vazio":   {func(in *service.ListingInput) { *in = rentInput(); in.Period = ptr(domain.PricePeriod("")) }, "period"},
		"aluguel período por ano": {func(in *service.ListingInput) { *in = rentInput(); in.Period = ptr(domain.PricePeriod("year")) }, "period"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newListingFixture(t)
			in := saleInput()
			tc.mutate(&in)

			_, err := f.svc.Create(context.Background(), f.user(t), in)

			var verr *service.ValidationError
			require.ErrorAs(t, err, &verr)
			assert.Equal(t, tc.field, verr.Field)
		})
	}
}

func TestCreate_GiveawayDropsPriceAndServiceAllowsNoPrice(t *testing.T) {
	f := newListingFixture(t)
	owner := f.user(t)

	in := saleInput()
	in.Category = domain.CategoryGiveaway
	l, err := f.svc.Create(context.Background(), owner, in)
	require.NoError(t, err)
	assert.Nil(t, l.Price)

	in.Category, in.Price = domain.CategoryService, nil
	_, err = f.svc.Create(context.Background(), owner, in)
	assert.NoError(t, err)
}

func rentInput() service.ListingInput {
	return service.ListingInput{
		Title: "Furadeira de impacto", Category: domain.CategoryRent, Price: ptr(30.0), Period: ptr(domain.PeriodDay),
		ContactWhatsApp: ptr("11988887777"), ContactVisibility: domain.ContactRegistered,
	}
}

// Aluguel guarda preço e período, e o anúncio relido (criação e detalhe) traz os dois.
func TestCreate_RentStoresPriceAndPeriod(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	for _, period := range []domain.PricePeriod{domain.PeriodDay, domain.PeriodWeek, domain.PeriodMonth} {
		in := rentInput()
		in.Price, in.Period = ptr(800.0), ptr(period)

		l, err := f.svc.Create(ctx, owner, in)

		require.NoError(t, err, period)
		assert.Equal(t, domain.CategoryRent, l.Category)
		assert.Equal(t, 800.0, *l.Price)
		require.NotNil(t, l.Period, period)
		assert.Equal(t, period, *l.Period)
		detail, err := f.svc.Get(ctx, l.ID, nil)
		require.NoError(t, err)
		require.NotNil(t, detail.Period)
		assert.Equal(t, period, *detail.Period)
	}
}

// O período só vale para aluguel: nos outros tipos ele é descartado, como o preço no desapego.
func TestCreate_OtherCategoriesDropPeriod(t *testing.T) {
	f := newListingFixture(t)
	owner := f.user(t)
	for _, c := range []domain.ListingCategory{domain.CategorySale, domain.CategoryGiveaway, domain.CategoryService, domain.CategoryWanted} {
		in := saleInput()
		in.Category, in.Period = c, ptr(domain.PeriodMonth)

		l, err := f.svc.Create(context.Background(), owner, in)

		require.NoError(t, err, c)
		assert.Nil(t, l.Period, c)
		stored, _ := f.listings.GetByID(context.Background(), l.ID)
		assert.Nil(t, stored.Period, "nem é gravado: %s", c)
	}
}

// Aluguel segue as mesmas regras de publicação dos outros tipos.
func TestCreate_RentWithIncompleteProfileIsRefused(t *testing.T) {
	f := newListingFixture(t)
	owner := f.unconfirmedIn(t, hoodCecap)

	_, err := f.svc.Create(context.Background(), owner, rentInput())

	var perr *service.PublishNotAllowedError
	require.ErrorAs(t, err, &perr)
	assert.Equal(t, service.ConfirmEmailToPublish, perr.Message)
	page, _ := f.listings.List(context.Background(), repository.ListingFilter{})
	assert.Empty(t, page, "nada é gravado")
}

// category=rent mostra só os aluguéis, em "todos" e respeitando o alcance.
func TestFeed_FiltersRent(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	f.publishIn(t, hoodCecap, 1, saleInput())
	cecapRent := f.publishIn(t, hoodCecap, 1, rentInput())
	miriamRent := f.publishIn(t, hoodMiriam, 1, rentInput())
	viewer := f.userIn(t, hoodBarros)

	all, err := f.svc.Feed(ctx, service.ScopeAll, domain.CategoryRent, "", 1, nil)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{miriamRent[0], cecapRent[0]}, idsOf(all.Items))
	require.NotNil(t, all.Items[0].Period)
	assert.Equal(t, domain.PeriodDay, *all.Items[0].Period)

	neighbors, err := f.svc.Feed(ctx, service.ScopeNeighbors, domain.CategoryRent, "", 1, &viewer)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{cecapRent[0]}, idsOf(neighbors.Items), "Vila Miriam não faz fronteira com a Vila Barros")

	mine, err := f.svc.Feed(ctx, service.ScopeNeighborhood, domain.CategoryRent, "", 1, &viewer)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{cecapRent[0]}, idsOf(mine.Items), "a Vila Barros não tem aluguel: completa com o vizinho")
	assert.True(t, mine.CompletedWithNeighbors)
}

func TestFeed_HidesRegisteredContactForAnonymous(t *testing.T) {
	f := newListingFixture(t)
	in := saleInput()
	in.ContactVisibility = domain.ContactRegistered
	_, err := f.svc.Create(context.Background(), f.user(t), in)
	require.NoError(t, err)

	anon, err := f.svc.Feed(context.Background(), service.ScopeAll, "", "", 1, nil)
	require.NoError(t, err)
	require.Len(t, anon.Items, 1)
	assert.Nil(t, anon.Items[0].ContactWhatsApp)

	viewer := f.user(t)
	logged, err := f.svc.Feed(context.Background(), service.ScopeAll, "", "", 1, &viewer)
	require.NoError(t, err)
	assert.Nil(t, logged.Items[0].ContactWhatsApp, "o feed nunca traz contato")
	assert.Nil(t, logged.Items[0].ContactPhone)
}

// O dono também não recebe o próprio contato no feed (ele o tem em /me/listings e no detalhe),
// em qualquer alcance; o detalhe continua devolvendo o contato a quem pode vê-lo.
func TestFeed_NeverReturnsContactNotEvenToOwner(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.userIn(t, hoodBarros)
	var id uuid.UUID
	for _, v := range []domain.ContactVisibility{domain.ContactRegistered, domain.ContactNeighborhoodOnly} {
		in := saleInput()
		in.ContactVisibility = v
		l, err := f.svc.Create(ctx, owner, in)
		require.NoError(t, err)
		id = l.ID
	}
	peer := f.userIn(t, hoodBarros)

	for _, viewer := range []uuid.UUID{owner, peer} {
		for _, scope := range []service.FeedScope{service.ScopeAll, service.ScopeNeighborhood, service.ScopeNeighbors} {
			page, err := f.svc.Feed(ctx, scope, "", "", 1, &viewer)
			require.NoError(t, err)
			require.Len(t, page.Items, 2, scope)
			for _, l := range page.Items {
				assert.Nil(t, l.ContactPhone, scope)
				assert.Nil(t, l.ContactWhatsApp, scope)
				assert.Empty(t, l.ContactHiddenReason, scope)
			}
		}
	}
	for _, viewer := range []uuid.UUID{owner, peer} {
		got, err := f.svc.Get(ctx, id, &viewer)
		require.NoError(t, err)
		require.NotNil(t, got.ContactWhatsApp, "o detalhe segue com o contato")
		assert.Equal(t, "11988887777", *got.ContactWhatsApp)
	}
}

func TestFeed_OnlyActiveNewestFirstAndPaginated(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	for i := 0; i < service.PageSize+1; i++ {
		*f.clock = t0.Add(time.Duration(i) * time.Minute)
		_, err := f.svc.Create(ctx, owner, saleInput())
		require.NoError(t, err)
	}
	last, err := f.svc.Create(ctx, owner, saleInput())
	require.NoError(t, err)
	_, err = f.svc.SetStatus(ctx, owner, last.ID, domain.ListingPaused)
	require.NoError(t, err)

	page1, err := f.svc.Feed(ctx, service.ScopeAll, "", "", 1, nil)
	require.NoError(t, err)
	assert.Len(t, page1.Items, service.PageSize)
	assert.True(t, page1.HasMore)
	assert.True(t, page1.Items[0].CreatedAt.After(page1.Items[1].CreatedAt))

	page2, err := f.svc.Feed(ctx, service.ScopeAll, "", "", 2, nil)
	require.NoError(t, err)
	assert.Len(t, page2.Items, 1, "o pausado não aparece no feed")
	assert.False(t, page2.HasMore)
}

func TestFeed_HugePageReturnsEmptyPage(t *testing.T) {
	f := newListingFixture(t)
	_, err := f.svc.Create(context.Background(), f.user(t), saleInput())
	require.NoError(t, err)

	page, err := f.svc.Feed(context.Background(), service.ScopeAll, "", "", math.MaxInt, nil)

	require.NoError(t, err)
	assert.Empty(t, page.Items)
	assert.False(t, page.HasMore)
}

func TestFeed_FiltersCategoryAndRejectsInvalid(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	_, err := f.svc.Create(ctx, f.user(t), saleInput())
	require.NoError(t, err)

	gifts, err := f.svc.Feed(ctx, service.ScopeAll, domain.CategoryGiveaway, "", 1, nil)
	require.NoError(t, err)
	assert.Empty(t, gifts.Items)
	assert.NotNil(t, gifts.Items, "lista vazia vira [] no JSON, não null")

	_, err = f.svc.Feed(ctx, service.ScopeAll, "troca", "", 1, nil)
	var verr *service.ValidationError
	assert.ErrorAs(t, err, &verr)
}

func TestGet_NonActiveOnlyVisibleToOwner(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner, other := f.user(t), f.user(t)
	l, err := f.svc.Create(ctx, owner, saleInput())
	require.NoError(t, err)
	_, err = f.svc.SetStatus(ctx, owner, l.ID, domain.ListingSold)
	require.NoError(t, err)

	_, err = f.svc.Get(ctx, l.ID, &other)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	_, err = f.svc.Get(ctx, l.ID, nil)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	got, err := f.svc.Get(ctx, l.ID, &owner)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingSold, got.Status)
}

func TestRenew_ExpiredBecomesActive(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, err := f.svc.Create(ctx, owner, saleInput())
	require.NoError(t, err)
	l.Status = domain.ListingExpired
	l.ExpiryNotifiedAt = ptr(t0)
	require.NoError(t, f.listings.Update(ctx, l))

	*f.clock = t0.Add(40 * 24 * time.Hour)
	renewed, err := f.svc.Renew(ctx, owner, l.ID)

	require.NoError(t, err)
	assert.Equal(t, domain.ListingActive, renewed.Status)
	assert.Equal(t, f.clock.Add(30*24*time.Hour), renewed.ExpiresAt)
	assert.Nil(t, renewed.ExpiryNotifiedAt, "novo ciclo: o aviso de expiração pode ser enviado de novo")
}

func TestRenew_SoldFails(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	_, err := f.svc.SetStatus(ctx, owner, l.ID, domain.ListingSold)
	require.NoError(t, err)

	_, err = f.svc.Renew(ctx, owner, l.ID)
	var verr *service.ValidationError
	assert.ErrorAs(t, err, &verr)
}

func TestSetStatus_Transitions(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())

	paused, err := f.svc.SetStatus(ctx, owner, l.ID, domain.ListingPaused)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingPaused, paused.Status)

	active, err := f.svc.SetStatus(ctx, owner, l.ID, domain.ListingActive)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingActive, active.Status)

	_, err = f.svc.SetStatus(ctx, owner, l.ID, domain.ListingExpired)
	var verr *service.ValidationError
	assert.ErrorAs(t, err, &verr, "expirar é papel do job, não do usuário")
}

func TestSetStatus_ReactivatingWithinValidityKeepsExpiry(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	_, err := f.svc.SetStatus(ctx, owner, l.ID, domain.ListingPaused)
	require.NoError(t, err)

	*f.clock = t0.Add(10 * 24 * time.Hour)
	active, err := f.svc.SetStatus(ctx, owner, l.ID, domain.ListingActive)

	require.NoError(t, err)
	assert.Equal(t, l.ExpiresAt, active.ExpiresAt, "pausar não ganha prazo extra")
}

func TestSetStatus_ReactivatingPastExpiryRenews(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	paused, err := f.svc.SetStatus(ctx, owner, l.ID, domain.ListingPaused)
	require.NoError(t, err)
	paused.ExpiryNotifiedAt = ptr(t0)
	require.NoError(t, f.listings.Update(ctx, paused))

	*f.clock = t0.Add(40 * 24 * time.Hour) // venceu enquanto estava pausado
	active, err := f.svc.SetStatus(ctx, owner, l.ID, domain.ListingActive)

	require.NoError(t, err)
	assert.Equal(t, domain.ListingActive, active.Status)
	assert.Equal(t, f.clock.Add(30*24*time.Hour), active.ExpiresAt, "reativar vencido vale como renovação")
	assert.Nil(t, active.ExpiryNotifiedAt)
	got, err := f.svc.Get(ctx, l.ID, &owner)
	require.NoError(t, err)
	assert.Equal(t, active.ExpiresAt, got.ExpiresAt, "o novo prazo é persistido")
}

func TestOwnership_OtherUserIsForbidden(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner, intruder := f.user(t), f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())

	_, err := f.svc.Renew(ctx, intruder, l.ID)
	assert.ErrorIs(t, err, service.ErrForbidden)
	_, err = f.svc.SetStatus(ctx, intruder, l.ID, domain.ListingSold)
	assert.ErrorIs(t, err, service.ErrForbidden)
	assert.ErrorIs(t, f.svc.Delete(ctx, intruder, l.ID), service.ErrForbidden)
	assert.NoError(t, f.svc.Delete(ctx, owner, l.ID))
}

func TestMine_ReturnsAllStatusesWithContact(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	in := saleInput()
	in.ContactVisibility = domain.ContactRegistered
	l, _ := f.svc.Create(ctx, owner, in)
	_, err := f.svc.SetStatus(ctx, owner, l.ID, domain.ListingPaused)
	require.NoError(t, err)
	_, _ = f.svc.Create(ctx, f.user(t), saleInput()) // de outro usuário

	mine, err := f.svc.Mine(ctx, owner, "", 1)

	require.NoError(t, err)
	require.Len(t, mine.Items, 1)
	assert.False(t, mine.HasMore)
	assert.Equal(t, domain.ListingPaused, mine.Items[0].Status)
	assert.NotNil(t, mine.Items[0].ContactWhatsApp)
}

func TestMine_PaginatedBeyondOnePage(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	total := service.PageSize + 5
	for i := 0; i < total; i++ {
		*f.clock = t0.Add(time.Duration(i) * time.Minute)
		_, err := f.svc.Create(ctx, owner, saleInput())
		require.NoError(t, err)
	}

	page1, err := f.svc.Mine(ctx, owner, "", 1)
	require.NoError(t, err)
	assert.Len(t, page1.Items, service.PageSize)
	assert.True(t, page1.HasMore)
	assert.Equal(t, service.PageSize, page1.PageSize, "o cliente calcula a próxima página com este valor")

	page2, err := f.svc.Mine(ctx, owner, "", 2)
	require.NoError(t, err)
	assert.Len(t, page2.Items, 5)
	assert.False(t, page2.HasMore)

	seen := map[uuid.UUID]bool{}
	for _, l := range append(page1.Items, page2.Items...) {
		seen[l.ID] = true
	}
	assert.Len(t, seen, total, "as páginas não se sobrepõem nem pulam anúncios")

	empty, err := f.svc.Mine(ctx, owner, "", service.MaxPage+1)
	require.NoError(t, err)
	assert.Empty(t, empty.Items)
	assert.NotNil(t, empty.Items, "lista vazia vira [] no JSON, não null")
}

func TestMine_FiltersByStatus(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	create := func() domain.Listing {
		l, err := f.svc.Create(ctx, owner, saleInput())
		require.NoError(t, err)
		return l
	}
	active := create()
	paused := create()
	_, err := f.svc.SetStatus(ctx, owner, paused.ID, domain.ListingPaused)
	require.NoError(t, err)
	sold := create()
	_, err = f.svc.SetStatus(ctx, owner, sold.ID, domain.ListingSold)
	require.NoError(t, err)
	expired := create()
	expired.Status = domain.ListingExpired
	require.NoError(t, f.listings.Update(ctx, expired))
	_, _ = f.svc.Create(ctx, f.user(t), saleInput()) // ativo, de outro usuário

	for status, want := range map[domain.ListingStatus]uuid.UUID{
		domain.ListingActive:  active.ID,
		domain.ListingPaused:  paused.ID,
		domain.ListingSold:    sold.ID,
		domain.ListingExpired: expired.ID,
	} {
		got, err := f.svc.Mine(ctx, owner, status, 1)
		require.NoError(t, err, status)
		require.Len(t, got.Items, 1, status)
		assert.Equal(t, want, got.Items[0].ID, status)
		assert.False(t, got.HasMore, status)
	}

	all, err := f.svc.Mine(ctx, owner, "", 1)
	require.NoError(t, err)
	assert.Len(t, all.Items, 4, "sem status, todos os do dono, como antes")
}

func TestMine_FilterKeepsPagination(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	for i := 0; i < service.PageSize+1; i++ {
		*f.clock = t0.Add(time.Duration(i) * time.Minute)
		l, err := f.svc.Create(ctx, owner, saleInput())
		require.NoError(t, err)
		_, err = f.svc.SetStatus(ctx, owner, l.ID, domain.ListingPaused)
		require.NoError(t, err)
	}
	_, err := f.svc.Create(ctx, owner, saleInput()) // ativo: não entra na conta dos pausados
	require.NoError(t, err)

	page1, err := f.svc.Mine(ctx, owner, domain.ListingPaused, 1)
	require.NoError(t, err)
	assert.Len(t, page1.Items, service.PageSize)
	assert.True(t, page1.HasMore)

	page2, err := f.svc.Mine(ctx, owner, domain.ListingPaused, 2)
	require.NoError(t, err)
	assert.Len(t, page2.Items, 1)
	assert.False(t, page2.HasMore)
}

func TestMine_InvalidStatus(t *testing.T) {
	f := newListingFixture(t)
	_, err := f.svc.Mine(context.Background(), f.user(t), "reativado", 1)

	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "status", verr.Field)
}

// Fotos reais e minúsculas: o servidor reescreve o contêiner, então bytes fingidos não passam.
var (
	pngBytes  = encodeTestImage("png", 8, 6)
	jpegBytes = encodeTestImage("jpeg", 8, 6)
)

func photo(b []byte) service.PhotoUpload {
	return service.PhotoUpload{Body: bytes.NewReader(b), Size: int64(len(b))}
}

func TestAddPhotos_StoresPublicURLsByContent(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())

	got, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes), photo(jpegBytes)})

	require.NoError(t, err)
	require.Len(t, got.Photos, 2)
	assert.Regexp(t, `^http://files\.test/listings/`+l.ID.String()+`/.+\.png$`, got.Photos[0])
	assert.Regexp(t, `\.jpg$`, got.Photos[1])
	reloaded, _ := f.svc.Get(ctx, l.ID, &owner)
	assert.Len(t, reloaded.Photos, 2)
}

func TestAddPhotos_RejectsMoreThanSixInTotal(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	four := []service.PhotoUpload{photo(pngBytes), photo(pngBytes), photo(pngBytes), photo(pngBytes)}
	_, err := f.svc.AddPhotos(ctx, owner, l.ID, four)
	require.NoError(t, err)

	_, err = f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes), photo(pngBytes), photo(pngBytes)})

	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "photos", verr.Field)
	assert.Len(t, f.files.Keys(), 4, "nada é enviado se o lote é inválido")
}

func TestAddPhotos_RejectsNonImageEvenWithImageExtension(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())

	_, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes), photo([]byte("<html>não sou foto</html>"))})

	var verr *service.ValidationError
	assert.ErrorAs(t, err, &verr)
	assert.Empty(t, f.files.Keys())
}

func TestAddPhotos_RejectsOversizedAndForeignListing(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner, intruder := f.user(t), f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())

	big := service.PhotoUpload{Body: bytes.NewReader(pngBytes), Size: service.MaxPhotoBytes + 1}
	_, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{big})
	var verr *service.ValidationError
	assert.ErrorAs(t, err, &verr)

	_, err = f.svc.AddPhotos(ctx, intruder, l.ID, []service.PhotoUpload{photo(pngBytes)})
	assert.ErrorIs(t, err, service.ErrForbidden)
}

func TestAddPhotos_WithoutStorageIsUnavailable(t *testing.T) {
	users := memstore.NewUsers()
	svc := service.NewListingService(service.ListingDeps{Listings: memstore.NewListings(users), Users: users})
	_, err := svc.AddPhotos(context.Background(), uuid.New(), uuid.New(), []service.PhotoUpload{photo(pngBytes)})
	assert.ErrorIs(t, err, service.ErrStorageUnavailable)
}

func TestAdminRemove_RequiresReasonDeletesAndEmailsOwner(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())

	admin := f.adminUser(t)

	var verr *service.ValidationError
	assert.ErrorAs(t, f.svc.AdminRemove(ctx, admin, l.ID, " "), &verr)

	require.NoError(t, f.svc.AdminRemove(ctx, admin, l.ID, "Produto proibido"))

	_, err := f.listings.GetByID(ctx, l.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	require.Len(t, f.mailer.Sent, 1)
	assert.Equal(t, "listing_removed", f.mailer.Sent[0].Kind)
	assert.Contains(t, f.mailer.Sent[0].Detail, "Produto proibido")
	assert.Equal(t, owner.String()+"@x.com", f.mailer.Sent[0].To)
}

func TestRunExpiryJob_ExpiresAndWarnsOnce(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput()) // expira em t0 + 30d

	*f.clock = t0.Add(26 * 24 * time.Hour) // faltam 4 dias
	require.NoError(t, f.svc.RunExpiryJob(ctx))
	assert.Empty(t, f.mailer.Sent)

	*f.clock = t0.Add(28 * 24 * time.Hour) // faltam 2 dias
	require.NoError(t, f.svc.RunExpiryJob(ctx))
	require.NoError(t, f.svc.RunExpiryJob(ctx)) // job roda de hora em hora
	require.Len(t, f.mailer.Sent, 1, "um aviso por ciclo")
	assert.Contains(t, f.mailer.Sent[0].Detail, "http://app.test/my-listings")

	*f.clock = t0.Add(31 * 24 * time.Hour)
	require.NoError(t, f.svc.RunExpiryJob(ctx))
	got, _ := f.svc.Get(ctx, l.ID, &owner)
	assert.Equal(t, domain.ListingExpired, got.Status)

	_, err := f.svc.Renew(ctx, owner, l.ID) // novo ciclo
	require.NoError(t, err)
	*f.clock = f.clock.Add(28 * 24 * time.Hour)
	require.NoError(t, f.svc.RunExpiryJob(ctx))
	assert.Len(t, f.mailer.Sent, 2, "depois de renovar, o aviso volta a valer")
}

// linksQueFalham é um LinkCleaner que sempre erra, para provar que a limpeza não derruba a rotina.
type linksQueFalham struct{ chamadas int }

func (l *linksQueFalham) DeleteExpired(context.Context, time.Time) (int64, error) {
	l.chamadas++
	return 0, errors.New("banco fora")
}

func TestRunExpiryJob_LimpaLinksVencidos(t *testing.T) {
	f := newListingFixture(t)
	links := memstore.NewLinks(f.users)
	svc := service.NewListingService(service.ListingDeps{
		Listings: f.listings, Users: f.users, Borders: f.hoods, Files: f.files, Notifier: f.mailer,
		AppURL: "http://app.test", Links: links,
	})
	svc.Now = func() time.Time { return t0 }
	ctx := context.Background()
	uid := f.user(t)
	require.NoError(t, links.Replace(ctx, domain.OneTimeLink{ID: uuid.New(), UserID: uid, Kind: domain.LinkPasswordReset,
		TokenHash: "vencido", ExpiresAt: t0.Add(-time.Minute), CreatedAt: t0.Add(-time.Hour)}, 0))
	require.NoError(t, links.Replace(ctx, domain.OneTimeLink{ID: uuid.New(), UserID: uid, Kind: domain.LinkEmailChange,
		TokenHash: "valido", ExpiresAt: t0.Add(time.Hour), CreatedAt: t0, NewEmail: "n@x.com"}, 0))
	// no limite (expires_at == agora) também vence: semântica <=
	outro := f.user(t)
	require.NoError(t, links.Replace(ctx, domain.OneTimeLink{ID: uuid.New(), UserID: outro, Kind: domain.LinkPasswordReset,
		TokenHash: "limite", ExpiresAt: t0, CreatedAt: t0.Add(-time.Hour)}, 0))

	require.NoError(t, svc.RunExpiryJob(ctx))
	got := links.All()
	require.Len(t, got, 1)
	assert.Equal(t, "valido", got[0].TokenHash)
}

func TestRunExpiryJob_FalhaNaLimpezaNaoImpedeExpiracao(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	falha := &linksQueFalham{}
	svc := service.NewListingService(service.ListingDeps{
		Listings: f.listings, Users: f.users, Borders: f.hoods, Files: f.files, Notifier: f.mailer,
		AppURL: "http://app.test", Links: falha,
	})
	svc.Now = func() time.Time { return t0.Add(31 * 24 * time.Hour) }

	require.NoError(t, svc.RunExpiryJob(ctx))
	assert.Equal(t, 1, falha.chamadas)
	got, _ := f.svc.Get(ctx, l.ID, &owner)
	assert.Equal(t, domain.ListingExpired, got.Status)
}

const confirmEmailRefusal = "Confirme seu e-mail para anunciar"

// contactsFor cria, de um dono confirmado do Parque Cecap, um anúncio de cada visibilidade
// e devolve como `viewer` vê cada um no feed.
func (f *listingFixture) contactsFor(t *testing.T, viewer uuid.UUID) map[domain.ContactVisibility]domain.Listing {
	t.Helper()
	ctx := context.Background()
	owner := f.user(t)
	for _, v := range []domain.ContactVisibility{domain.ContactRegistered, domain.ContactNeighborhoodOnly} {
		in := saleInput()
		in.ContactVisibility = v
		_, err := f.svc.Create(ctx, owner, in)
		require.NoError(t, err)
	}
	page, err := f.svc.Feed(ctx, service.ScopeAll, "", "", 1, &viewer)
	require.NoError(t, err)
	require.Len(t, page.Items, 2)
	got := map[domain.ContactVisibility]domain.Listing{}
	for _, l := range page.Items {
		got[l.ContactVisibility] = l
	}
	return got
}

// Do mesmo bairro, sem confirmar: confirmar resolveria as duas, então o motivo é o e-mail.
func TestFeed_UnconfirmedSameNeighborhoodIsAskedToConfirm(t *testing.T) {
	f := newListingFixture(t)

	got := f.contactsFor(t, f.unconfirmedIn(t, hoodCecap))

	for _, v := range []domain.ContactVisibility{domain.ContactRegistered, domain.ContactNeighborhoodOnly} {
		assert.Nil(t, got[v].ContactWhatsApp, v)
		assert.Nil(t, got[v].ContactPhone, v)
		assert.Equal(t, domain.HiddenEmailUnconfirmed, got[v].ContactHiddenReason, v)
		assert.Equal(t, "Bicicleta aro 29", got[v].Title, "o anúncio aparece inteiro")
	}
}

// Confirmar o e-mail não daria acesso a um contato "só do meu bairro" para quem é de
// outro bairro, então o motivo continua neighborhood_only.
func TestFeed_UnconfirmedOtherNeighborhoodKeepsNeighborhoodReason(t *testing.T) {
	for _, hood := range []string{hoodBarros, hoodMiriam, noHood} {
		f := newListingFixture(t)

		got := f.contactsFor(t, f.unconfirmedIn(t, hood))

		assert.Equal(t, domain.HiddenEmailUnconfirmed, got[domain.ContactRegistered].ContactHiddenReason, hood)
		assert.Nil(t, got[domain.ContactNeighborhoodOnly].ContactWhatsApp, hood)
		assert.Equal(t, domain.HiddenNeighborhoodOnly, got[domain.ContactNeighborhoodOnly].ContactHiddenReason, hood)
	}
}

// Token de um usuário que não existe mais vê como visitante sem conta: pedir para
// confirmar o e-mail não faria sentido (o reenvio daria 404).
func TestFeed_DeletedViewerSeesAsAnonymous(t *testing.T) {
	f := newListingFixture(t)

	got := f.contactsFor(t, uuid.New())

	for _, v := range []domain.ContactVisibility{domain.ContactRegistered, domain.ContactNeighborhoodOnly} {
		assert.Nil(t, got[v].ContactWhatsApp, v)
		assert.Equal(t, domain.HiddenLoginRequired, got[v].ContactHiddenReason, v)
	}
}

func TestGet_DeletedViewerSeesAsAnonymous(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	gone := uuid.New()
	for _, v := range []domain.ContactVisibility{domain.ContactRegistered, domain.ContactNeighborhoodOnly} {
		l := testListing(f.user(t))
		l.ContactVisibility = v
		require.NoError(t, f.listings.Create(ctx, l))

		got, err := f.svc.Get(ctx, l.ID, &gone)

		require.NoError(t, err)
		assert.Nil(t, got.ContactWhatsApp, v)
		assert.Nil(t, got.ContactPhone, v)
		assert.Equal(t, domain.HiddenLoginRequired, got.ContactHiddenReason, v)
	}
}

// Valor de visibilidade que o código não conhece (não deveria existir: o banco e a
// validação só aceitam os dois) oculta o contato em vez de mostrá-lo. O motivo é
// neighborhood_only porque os outros pediriam uma ação impossível a quem já entrou e
// confirmou o e-mail (entrar, ou reenviar a confirmação, que daria 409).
func TestGet_UnknownVisibilityHidesContact(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	l := testListing(f.user(t))
	l.ContactVisibility = "public"
	require.NoError(t, f.listings.Create(ctx, l))
	viewer := f.user(t)

	got, err := f.svc.Get(ctx, l.ID, &viewer)

	require.NoError(t, err)
	assert.Nil(t, got.ContactWhatsApp)
	assert.Equal(t, domain.HiddenNeighborhoodOnly, got.ContactHiddenReason)
}

func TestGet_UnconfirmedOwnerSeesOwnContact(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.unconfirmedIn(t, hoodCecap)
	l := testListing(owner)
	l.ContactVisibility = domain.ContactNeighborhoodOnly
	require.NoError(t, f.listings.Create(ctx, l))

	got, err := f.svc.Get(ctx, l.ID, &owner)

	require.NoError(t, err)
	require.NotNil(t, got.ContactWhatsApp)
	assert.Empty(t, got.ContactHiddenReason)
}

// Quem não confirmou o e-mail não publica nem mantém anúncio no ar, mas encerra o que tem.
func TestUnconfirmedOwner_CannotPublishButCanWindDown(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.unconfirmedIn(t, hoodMiriam)

	var perr *service.PublishNotAllowedError
	_, err := f.svc.Create(ctx, owner, saleInput())
	require.ErrorAs(t, err, &perr, "criar")
	assert.Equal(t, confirmEmailRefusal, perr.Message)

	old := testListing(owner)
	require.NoError(t, f.listings.Create(ctx, old))
	perr = nil
	_, err = f.svc.Renew(ctx, owner, old.ID)
	require.ErrorAs(t, err, &perr, "renovar")
	assert.Equal(t, confirmEmailRefusal, perr.Message)
	perr = nil
	_, err = f.svc.AddPhotos(ctx, owner, old.ID, []service.PhotoUpload{photo(pngBytes)})
	require.ErrorAs(t, err, &perr, "enviar fotos")
	assert.Equal(t, confirmEmailRefusal, perr.Message)
	assert.Empty(t, f.files.Keys(), "nenhuma foto enviada")

	paused, err := f.svc.SetStatus(ctx, owner, old.ID, domain.ListingPaused)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingPaused, paused.Status)
	perr = nil
	_, err = f.svc.SetStatus(ctx, owner, old.ID, domain.ListingActive)
	require.ErrorAs(t, err, &perr, "reativar")
	assert.Equal(t, confirmEmailRefusal, perr.Message)

	sold, err := f.svc.SetStatus(ctx, owner, old.ID, domain.ListingSold)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingSold, sold.Status)
	require.NoError(t, f.svc.Delete(ctx, owner, old.ID))
}

// Com cadastro completo, um usuário de qualquer bairro renova, reativa e envia fotos.
func TestCompleteOwner_AnyNeighborhoodKeepsListingAlive(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.userIn(t, hoodMiriam)
	l, err := f.svc.Create(ctx, owner, saleInput())
	require.NoError(t, err)

	_, err = f.svc.Renew(ctx, owner, l.ID)
	require.NoError(t, err, "renovar")
	_, err = f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes)})
	require.NoError(t, err, "enviar fotos")
	_, err = f.svc.SetStatus(ctx, owner, l.ID, domain.ListingPaused)
	require.NoError(t, err)
	_, err = f.svc.SetStatus(ctx, owner, l.ID, domain.ListingActive)
	require.NoError(t, err, "reativar")
}

// A confirmação é lida do banco a cada chamada: vale na hora, sem novo login.
func TestConfirmingEmail_UnlocksContactAndPublishing(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	viewer := f.unconfirmedIn(t, hoodCecap)
	l, err := f.svc.Create(ctx, f.user(t), neighborhoodOnlyInput())
	require.NoError(t, err)

	got, err := f.svc.Get(ctx, l.ID, &viewer)
	require.NoError(t, err)
	require.Equal(t, domain.HiddenEmailUnconfirmed, got.ContactHiddenReason)

	require.NoError(t, f.users.ConfirmEmail(ctx, viewer, t0))

	got, err = f.svc.Get(ctx, l.ID, &viewer)
	require.NoError(t, err)
	require.NotNil(t, got.ContactWhatsApp)
	assert.Empty(t, got.ContactHiddenReason)
	_, err = f.svc.Create(ctx, viewer, saleInput())
	assert.NoError(t, err)
}

func TestDelete_RemovesPhotoFiles(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	_, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes), photo(jpegBytes)})
	require.NoError(t, err)
	require.Len(t, f.files.Keys(), 2)

	require.NoError(t, f.svc.Delete(ctx, owner, l.ID))

	assert.Empty(t, f.files.Keys(), "apagar o anúncio apaga as fotos do armazenamento")
}

func TestAdminRemove_RemovesPhotoFiles(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, _ := f.svc.Create(ctx, owner, saleInput())
	_, err := f.svc.AddPhotos(ctx, owner, l.ID, []service.PhotoUpload{photo(pngBytes)})
	require.NoError(t, err)

	require.NoError(t, f.svc.AdminRemove(ctx, f.adminUser(t), l.ID, "Produto proibido"))

	assert.Empty(t, f.files.Keys())
}

func TestCreate_PriceCeilings(t *testing.T) {
	cases := map[string]struct {
		build func() service.ListingInput
		limit float64
		msg   string
	}{
		"venda": {saleInput, 100000, "O preço máximo em Venda é R$ 100.000,00."},
		"serviço": {func() service.ListingInput {
			in := saleInput()
			in.Category = domain.CategoryService
			return in
		}, 100000, "O preço máximo em Serviço é R$ 100.000,00."},
		"procuro": {func() service.ListingInput {
			in := saleInput()
			in.Category = domain.CategoryWanted
			return in
		}, 100000, "O preço máximo em Procuro é R$ 100.000,00."},
		"aluguel": {rentInput, 50000, "O preço máximo em Aluguel é R$ 50.000,00."},
		"imóvel à venda": {func() service.ListingInput {
			return propertyInput(domain.PurposeSale, domain.PropertyHouse)
		}, 20000000, "O preço máximo em Imóveis à venda é R$ 20.000.000,00."},
		"imóvel para alugar": {func() service.ListingInput {
			return propertyInput(domain.PurposeRent, domain.PropertyHouse)
		}, 100000, "O preço máximo em Imóveis para alugar é R$ 100.000,00."},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newListingFixture(t)
			owner := f.user(t)
			in := tc.build()
			in.Price = ptr(tc.limit)
			_, err := f.svc.Create(context.Background(), owner, in)
			require.NoError(t, err, "no teto passa")

			in.Price = ptr(tc.limit + 0.01)
			_, err = f.svc.Create(context.Background(), owner, in)
			var verr *service.ValidationError
			require.ErrorAs(t, err, &verr)
			assert.Equal(t, "price", verr.Field)
			assert.Equal(t, tc.msg, verr.Message)

			// Acima do limite da coluna a mensagem continua sendo a do teto.
			in.Price = ptr(service.MaxPrice + 1)
			_, err = f.svc.Create(context.Background(), owner, in)
			require.ErrorAs(t, err, &verr)
			assert.Equal(t, "price", verr.Field)
			assert.Equal(t, tc.msg, verr.Message)
		})
	}
}

func TestCreate_TitleWordWithoutVowel(t *testing.T) {
	for title, ok := range map[string]bool{"gjhghjg": false, "Vendo bcdfg": false, "PS5 Slim": true, "Óculos": true, "ÁGUA": true, "TV LG 43": true, "DVD": true, "TV 50\"": true, "bcdf": true, "İSTNB": false} {
		f := newListingFixture(t)
		in := saleInput()
		in.Title = title
		_, err := f.svc.Create(context.Background(), f.user(t), in)
		if ok {
			require.NoError(t, err, title)
			continue
		}
		var verr *service.ValidationError
		require.ErrorAs(t, err, &verr, title)
		assert.Equal(t, "title", verr.Field)
		assert.Equal(t, "Escreva o título com palavras. Ex.: Bicicleta aro 29.", verr.Message)
	}
}

func TestUpdate_OldOverCeilingMustLowerPriceButRenewWorks(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	l, err := f.svc.Create(ctx, owner, saleInput())
	require.NoError(t, err)
	l.Price = ptr(99999999.0)
	l.Title = "gjhghjg"
	require.NoError(t, f.listings.Update(ctx, l))

	in := saleInput()
	in.Price = ptr(99999999.0)
	_, err = f.svc.Update(ctx, owner, l.ID, in)
	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "price", verr.Field)

	l.Status = domain.ListingExpired
	require.NoError(t, f.listings.Update(ctx, l))
	renewed, err := f.svc.Renew(ctx, owner, l.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingActive, renewed.Status)
}
