package seed_test

import (
	"bytes"
	"context"
	"image"
	_ "image/jpeg"
	"testing"
	"time"
	"unicode/utf8"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/seed"
	"example.com/cecap-marketplace/internal/service"
	"example.com/cecap-marketplace/internal/service/memstore"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fixture struct {
	deps     seed.Deps
	hoods    *memstore.Neighborhoods
	users    *memstore.Users
	listings *memstore.Listings
	files    *memstore.Files
	reports  *memstore.Reports
	hl       *memstore.Highlights
}

func newFixture(withStorage bool) *fixture {
	hoods := memstore.CecapNeighborhoods()
	users := memstore.NewUsersIn(hoods)
	listings := memstore.NewListings(users)
	reports := memstore.NewReports(users, listings)
	hl := memstore.NewHighlights(users, hoods).WithAdminLog(listings)
	f := &fixture{users: users, listings: listings, hoods: hoods, reports: reports, hl: hl}

	var files service.FileStore
	if withStorage {
		f.files = memstore.NewFiles()
		files = f.files
	}
	auth := service.NewAuthService(users, []byte("seed-test-secret-with-32-chars!!!!"))
	auth.Neighborhoods = hoods // sem Lookup: o seed funciona offline
	f.deps = seed.Deps{
		Auth:         auth,
		Users:        users,
		ListingStore: listings,
		Listings: service.NewListingService(service.ListingDeps{
			Listings: listings, Users: users, Files: files, Borders: hoods,
		}),
		Reports: service.NewReportService(service.ReportDeps{
			Reports: reports, Listings: listings, Users: users,
		}),
		Admin: service.NewAdminService(service.AdminDeps{
			Users: users, Actions: memstore.NewAdminActions(users, listings),
			Overview: memstore.NewAdminOverview(users, listings),
		}),
		Highlights: service.NewHighlightService(service.HighlightDeps{
			Highlights: hl, Users: users, Files: files, Notice: hl,
		}),
		StorageEnabled: withStorage,
		MakeAdmin: func(_ context.Context, id uuid.UUID) error {
			users.SetAdmin(id, true)
			return nil
		},
	}
	return f
}

func (f *fixture) user(t *testing.T, email string) domain.User {
	t.Helper()
	u, err := f.users.GetByEmail(context.Background(), email)
	require.NoError(t, err)
	return u
}

// hood devolve o bairro ligado ao usuário.
func (f *fixture) hood(t *testing.T, email string) domain.Neighborhood {
	t.Helper()
	u := f.user(t, email)
	require.NotNil(t, u.NeighborhoodID, email)
	for _, h := range f.hoods.All() {
		if h.ID == *u.NeighborhoodID {
			return h
		}
	}
	t.Fatalf("bairro de %s não cadastrado", email)
	return domain.Neighborhood{}
}

func (f *fixture) mine(t *testing.T, email string) []domain.Listing {
	t.Helper()
	page, err := f.deps.Listings.Mine(context.Background(), f.user(t, email).ID, "", 1)
	require.NoError(t, err)
	return page.Items
}

func byTitle(items []domain.Listing, title string) *domain.Listing {
	for i := range items {
		if items[i].Title == title {
			return &items[i]
		}
	}
	return nil
}

func TestRun_CreatesAccountsInTheirNeighborhoods(t *testing.T) {
	f := newFixture(true)
	ctx := context.Background()

	rep, err := seed.Run(ctx, f.deps)

	require.NoError(t, err)
	assert.Equal(t, 10, rep.UsersCreated)
	assert.Empty(t, rep.Warnings)

	admin := f.user(t, "admin@cecap.dev")
	assert.True(t, admin.IsAdmin)
	admin2 := f.user(t, "admin2@cecap.dev")
	assert.True(t, admin2.IsAdmin, "segundo admin")
	assert.Equal(t, "Vila Barros", f.hood(t, "admin2@cecap.dev").Name)
	assert.False(t, f.user(t, "morador@cecap.dev").IsAdmin)
	assert.Equal(t, "Parque Cecap", f.hood(t, "suspenso@cecap.dev").Name)
	assert.Equal(t, "Parque Cecap", f.hood(t, "admin@cecap.dev").Name)
	assert.Equal(t, "Parque Cecap", f.hood(t, "morador@cecap.dev").Name)
	assert.Equal(t, "Vila Barros", f.hood(t, "vizinho@cecap.dev").Name)
	miriam := f.hood(t, "miriam@cecap.dev")
	assert.Equal(t, "Vila Miriam", miriam.Name, "bairro novo é criado no cadastro")
	assert.Equal(t, domain.NeighborhoodBairro, miriam.Kind)

	cunha := f.hood(t, "cunha@cecap.dev")
	assert.Equal(t, domain.Neighborhood{ID: cunha.ID, Name: "Cunha", City: "Cunha", State: "SP",
		Kind: domain.NeighborhoodCidade}, cunha, "CEP sem bairro liga à cidade toda")
	assert.Len(t, f.hoods.All(), 8, "Parque Cecap, Vila Barros, Vila Fátima, Vila Miriam, Cunha, Jd. Cecap, Centro e Gopoúva")
	assert.Equal(t, "Centro", f.hood(t, "helena@cecap.dev").Name)
	assert.Equal(t, "Gopoúva", f.hood(t, "gustavo@cecap.dev").Name)
	assert.Equal(t, "Jd. Cecap", f.hood(t, "jdcecap@cecap.dev").Name, "grafia duplicada fica num bairro à parte")

	for _, acc := range seed.Accounts {
		_, err := f.deps.Auth.Login(ctx, acc.Email, seed.Password)
		if acc.Email == "suspenso@cecap.dev" {
			var suspended *service.AccountSuspendedError
			assert.ErrorAs(t, err, &suspended, "conta suspensa não entra")
		} else {
			assert.NoError(t, err, "login de %s com a senha padrão", acc.Email)
		}
		assert.NotNil(t, f.user(t, acc.Email).EmailConfirmedAt, "%s nasce com e-mail confirmado", acc.Email)
	}
}

func TestRun_CreatesListingsInEveryStateAndVisibility(t *testing.T) {
	f := newFixture(true)
	ctx := context.Background()

	rep, err := seed.Run(ctx, f.deps)

	require.NoError(t, err)
	assert.Equal(t, 33, rep.ListingsCreated)
	assert.Equal(t, 21, rep.PhotosAdded)

	morador := f.mine(t, "morador@cecap.dev")
	require.Len(t, morador, 5)
	assert.Equal(t, domain.ListingPaused, byTitle(morador, "Geladeira Brastemp 400 L").Status)
	expired := byTitle(morador, "Mesa de jantar 6 lugares")
	assert.Equal(t, domain.ListingExpired, expired.Status)
	assert.True(t, expired.ExpiresAt.Before(time.Now()))
	assert.Len(t, byTitle(morador, "Bicicleta aro 29").Photos, 1)

	vizinho := f.mine(t, "vizinho@cecap.dev")
	require.Len(t, vizinho, 3)
	roupas := byTitle(vizinho, "Roupas de bebê")
	require.NotNil(t, roupas.NeighborhoodName)
	assert.Equal(t, "Vila Barros", *roupas.NeighborhoodName)

	// Qualquer bairro publica, inclusive a cidade toda.
	miriam := f.mine(t, "miriam@cecap.dev")
	require.Len(t, miriam, 1)
	assert.Equal(t, "Vila Miriam", *miriam[0].NeighborhoodName)
	cunha := f.mine(t, "cunha@cecap.dev")
	require.Len(t, cunha, 1)
	assert.Equal(t, "Cunha", *cunha[0].NeighborhoodName)
	require.NotNil(t, cunha[0].NeighborhoodKind)
	assert.Equal(t, domain.NeighborhoodCidade, *cunha[0].NeighborhoodKind)

	all := append(append(append(morador, vizinho...), miriam...), cunha...)
	visibilities := map[domain.ContactVisibility]int{}
	for _, l := range all {
		visibilities[l.ContactVisibility]++
	}
	assert.Equal(t, map[domain.ContactVisibility]int{
		domain.ContactNeighborhoodOnly: 7, domain.ContactRegistered: 3,
	}, visibilities, "as 2 visibilidades de contato aparecem")

	feed := allFeed(t, f, nil)
	assert.Len(t, feed, 29, "pausado, expirado e o da conta suspensa ficam fora do feed")

	categories := map[domain.ListingCategory]bool{}
	for _, l := range feed {
		categories[l.Category] = true
	}
	assert.Len(t, categories, 6, "o feed cobre as 6 categorias, aluguel e imóveis inclusos")
}

// allFeed lê todas as páginas do feed "todos".
func allFeed(t *testing.T, f *fixture, viewer *uuid.UUID) []domain.Listing {
	t.Helper()
	var items []domain.Listing
	for page := 1; ; page++ {
		p, err := f.deps.Listings.Feed(context.Background(), service.ScopeAll, "", "", page, viewer)
		require.NoError(t, err)
		items = append(items, p.Items...)
		if !p.HasMore {
			return items
		}
	}
}

// A vitrine de demonstração: ao menos 24 anúncios ativos, todas as categorias e os casos difíceis de
// layout (título longo, sem foto, várias fotos, foto em retrato, preço longo, aluguel com período).
func TestRun_SeedsDemoShowcase(t *testing.T) {
	f := newFixture(true)
	_, err := seed.Run(context.Background(), f.deps)
	require.NoError(t, err)

	feed := allFeed(t, f, nil)
	assert.GreaterOrEqual(t, len(feed), 24)

	categories := map[domain.ListingCategory]int{}
	hoods := map[string]int{}
	var longTitle, noPhoto, manyPhotos, longPrice, rentWithPeriod bool
	for _, l := range feed {
		categories[l.Category]++
		hoods[*l.NeighborhoodName]++
		longTitle = longTitle || utf8.RuneCountInString(l.Title) >= 80
		noPhoto = noPhoto || len(l.Photos) == 0
		manyPhotos = manyPhotos || len(l.Photos) >= 2
		longPrice = longPrice || (l.Price != nil && *l.Price >= 100000)
		rentWithPeriod = rentWithPeriod || (l.Category == domain.CategoryRent && l.Period != nil)
	}
	for _, c := range []domain.ListingCategory{domain.CategorySale, domain.CategoryGiveaway,
		domain.CategoryService, domain.CategoryWanted, domain.CategoryRent} {
		assert.NotZero(t, categories[c], "categoria %s", c)
	}
	assert.True(t, longTitle, "título longo")
	assert.True(t, noPhoto, "anúncio sem foto")
	assert.True(t, manyPhotos, "anúncio com várias fotos")
	assert.True(t, longPrice, "preço longo")
	assert.True(t, rentWithPeriod, "aluguel com período")
	assert.GreaterOrEqual(t, len(hoods), 6, "espalhados pelos bairros das contas")
	// Os anúncios novos ficam em bairros próprios: as contagens dos cenários de alcance do guia não mudam.
	assert.Equal(t, 3, hoods["Parque Cecap"])
	assert.Equal(t, 3, hoods["Vila Barros"])
	assert.Equal(t, 1, hoods["Vila Miriam"])
	assert.Equal(t, 1, hoods["Cunha"])
	assert.Equal(t, 10, hoods["Centro"])
	assert.Equal(t, 11, hoods["Gopoúva"])
}

// Imóveis no seed: venda e aluguel, tipos variados e em mais de um bairro. Aluguel e venda comuns
// continuam existindo, sem imóvel entre eles.
func TestRun_SeedsProperties(t *testing.T) {
	f := newFixture(true)
	_, err := seed.Run(context.Background(), f.deps)
	require.NoError(t, err)

	purposes := map[domain.ListingPurpose]int{}
	types := map[domain.PropertyType]bool{}
	hoods := map[string]bool{}
	for _, l := range allFeed(t, f, nil) {
		if l.Category != domain.CategoryProperty {
			assert.Nil(t, l.Purpose, l.Title)
			assert.Nil(t, l.PropertyType, l.Title)
			continue
		}
		require.NotNil(t, l.Purpose, l.Title)
		require.NotNil(t, l.PropertyType, l.Title)
		require.NotNil(t, l.Price, l.Title)
		purposes[*l.Purpose]++
		types[*l.PropertyType] = true
		hoods[*l.NeighborhoodName] = true
		assert.Equal(t, *l.Purpose == domain.PurposeRent, l.Period != nil, "período só no aluguel: %s", l.Title)
	}
	assert.NotZero(t, purposes[domain.PurposeSale])
	assert.NotZero(t, purposes[domain.PurposeRent])
	assert.GreaterOrEqual(t, len(types), 4, "tipos variados")
	assert.GreaterOrEqual(t, len(hoods), 2, "em mais de um bairro")
}

// As fotos de fotos/ são JPEG de verdade (um dos casos é a foto em retrato, mais alta que larga).
func TestRun_DemoPhotosIncludePortrait(t *testing.T) {
	f := newFixture(true)
	_, err := seed.Run(context.Background(), f.deps)
	require.NoError(t, err)

	tomate := byTitle(f.mine(t, "gustavo@cecap.dev"), "Pé de tomate-cereja em vaso")
	require.NotNil(t, tomate)
	require.Len(t, tomate.Photos, 1)
	key, ok := f.files.KeyOf(tomate.Photos[0])
	require.True(t, ok)
	body := f.files.Data(key)
	require.NotEmpty(t, body, "a foto foi enviada")
	cfg, format, err := image.DecodeConfig(bytes.NewReader(body))
	require.NoError(t, err)
	assert.Equal(t, "jpeg", format)
	assert.Greater(t, cfg.Height, cfg.Width, "foto em retrato")
}

// highlightsOf devolve os destaques da conta do seed (a linha principal de cada um).
func (f *fixture) highlightsOf(t *testing.T, email string) []domain.Highlight {
	t.Helper()
	items, err := f.deps.Highlights.Mine(context.Background(), f.user(t, email).ID)
	require.NoError(t, err)
	return items
}

func TestRun_SeedsHighlightsApprovedAndWaiting(t *testing.T) {
	f := newFixture(true)
	ctx := context.Background()

	rep, err := seed.Run(ctx, f.deps)

	require.NoError(t, err)
	assert.Equal(t, 3, rep.HighlightsCreated)
	now := time.Now()
	var events, promos, live, waiting int
	for _, acc := range seed.Accounts {
		for _, h := range f.highlightsOf(t, acc.Email) {
			require.NotNil(t, h.BannerPhoto, "o banner exige a foto de fundo")
			require.NotNil(t, h.RulesVersion)
			assert.Equal(t, service.HighlightRulesVersion, *h.RulesVersion, "o aceite é da versão atual das regras")
			switch h.Status {
			case domain.HighlightApproved:
				live++
				require.NotNil(t, h.LiveFrom)
				require.NotNil(t, h.LiveUntil)
				assert.True(t, h.LiveAt(now), "%q está no ar hoje", h.Title)
				assert.True(t, h.LiveUntil.After(now.Add(24*time.Hour)), "%q fica no ar por um tempo", h.Title)
				if h.Kind == domain.HighlightEvent {
					events++
				} else {
					promos++
				}
			case domain.HighlightPending:
				waiting++
			}
		}
	}
	assert.Equal(t, 1, events, "um evento aprovado")
	assert.Equal(t, 1, promos, "uma divulgação aprovada")
	assert.Equal(t, 2, live)
	assert.Equal(t, 1, waiting, "um pedido aguardando aprovação")
}

func TestRun_DoesNotDuplicateHighlights(t *testing.T) {
	f := newFixture(true)
	ctx := context.Background()
	_, err := seed.Run(ctx, f.deps)
	require.NoError(t, err)
	count := func() (n int) {
		for _, acc := range seed.Accounts {
			n += len(f.highlightsOf(t, acc.Email))
		}
		return n
	}
	before, filesBefore := count(), len(f.files.Keys())

	rep, err := seed.Run(ctx, f.deps)

	require.NoError(t, err)
	assert.Zero(t, rep.HighlightsCreated)
	assert.Equal(t, before, count())
	assert.Len(t, f.files.Keys(), filesBefore, "nenhum upload repetido")
}

func TestRun_WithoutStorageSeedsNoHighlightsAndWarns(t *testing.T) {
	f := newFixture(false)

	rep, err := seed.Run(context.Background(), f.deps)

	require.NoError(t, err)
	assert.Zero(t, rep.HighlightsCreated)
	assert.Contains(t, rep.Warnings, "S3/MinIO não configurado: destaques não criados (o banner exige foto)")
}

func TestRun_IsIdempotent(t *testing.T) {
	f := newFixture(true)
	ctx := context.Background()
	_, err := seed.Run(ctx, f.deps)
	require.NoError(t, err)
	filesBefore := len(f.files.Keys())

	rep, err := seed.Run(ctx, f.deps)

	require.NoError(t, err)
	assert.Equal(t, seed.Report{}, rep, "segunda execução não cria nada")
	assert.Len(t, f.mine(t, "morador@cecap.dev"), 5)
	assert.Len(t, f.files.Keys(), filesBefore, "nenhum upload repetido")
}

// Conta do seed criada antes pela API (sem confirmar) sai confirmada do seed.
func TestRun_ConfirmsExistingUnconfirmedAccount(t *testing.T) {
	f := newFixture(true)
	ctx := context.Background()
	_, err := f.deps.Auth.Register(ctx, service.RegisterInput{
		Name: "Morador", Email: "morador@cecap.dev", Password: seed.Password, Phone: "11999990000",
		CEP: "07190050", Street: "Rua A", Number: "1", Neighborhood: "Parque Cecap",
		City: "Guarulhos", State: "SP", TermsVersion: service.TermsVersion, AgeConfirmed: true,
	})
	require.NoError(t, err)
	require.Nil(t, f.user(t, "morador@cecap.dev").EmailConfirmedAt)

	rep, err := seed.Run(ctx, f.deps)

	require.NoError(t, err)
	assert.Equal(t, 9, rep.UsersCreated, "a conta existente não conta como criada")
	assert.NotNil(t, f.user(t, "morador@cecap.dev").EmailConfirmedAt)
}

func TestRun_WithoutStorageStillSeedsAndWarns(t *testing.T) {
	f := newFixture(false)
	ctx := context.Background()

	rep, err := seed.Run(ctx, f.deps)

	require.NoError(t, err)
	assert.Equal(t, 33, rep.ListingsCreated)
	assert.Zero(t, rep.PhotosAdded)
	assert.NotEmpty(t, rep.Warnings)
}

func hoodNames(items []domain.Listing) []string {
	names := make([]string, len(items))
	for i, l := range items {
		names[i] = *l.NeighborhoodName
	}
	return names
}

// O seed tem os casos do feed por alcance: Vila Barros com menos de N anúncios e um vizinho
// (Parque Cecap) com anúncios, para o complemento aparecer, e Vila Miriam sem fronteiras.
func TestRun_SeedsTheFeedScopes(t *testing.T) {
	f := newFixture(true)
	ctx := context.Background()
	_, err := seed.Run(ctx, f.deps)
	require.NoError(t, err)

	vizinho := f.user(t, "vizinho@cecap.dev").ID
	bairro, err := f.deps.Listings.Feed(ctx, service.ScopeNeighborhood, "", "", 1, &vizinho)
	require.NoError(t, err)
	assert.True(t, bairro.CompletedWithNeighbors, "Vila Barros tem menos de N anúncios e o vizinho tem")
	assert.Equal(t, []string{"Vila Barros", "Vila Barros", "Vila Barros",
		"Parque Cecap", "Parque Cecap", "Parque Cecap"}, hoodNames(bairro.Items), "os do bairro primeiro")
	assert.Less(t, 3, service.DefaultFeedFillMin)

	vizinhos, err := f.deps.Listings.Feed(ctx, service.ScopeNeighbors, "", "", 1, &vizinho)
	require.NoError(t, err)
	assert.False(t, vizinhos.CompletedWithNeighbors)
	assert.ElementsMatch(t, hoodNames(bairro.Items), hoodNames(vizinhos.Items))

	miriam := f.user(t, "miriam@cecap.dev").ID
	hood := f.hood(t, "miriam@cecap.dev")
	borders, err := f.hoods.Neighbors(ctx, hood.ID)
	require.NoError(t, err)
	assert.Empty(t, borders, "Vila Miriam não faz fronteira com ninguém")
	for _, scope := range []service.FeedScope{service.ScopeNeighborhood, service.ScopeNeighbors} {
		page, err := f.deps.Listings.Feed(ctx, scope, "", "", 1, &miriam)
		require.NoError(t, err)
		assert.False(t, page.CompletedWithNeighbors, scope)
		assert.Equal(t, []string{"Vila Miriam"}, hoodNames(page.Items), scope)
	}
}

// A fila do admin nasce com casos: um anúncio com várias denúncias abertas, de pessoas e
// motivos diferentes, e outro com uma.
func TestRun_SeedsOpenReports(t *testing.T) {
	f := newFixture(true)
	ctx := context.Background()

	rep, err := seed.Run(ctx, f.deps)

	require.NoError(t, err)
	assert.Equal(t, 4, rep.ReportsCreated)
	groups, err := f.reports.OpenGroups(ctx, 0, 0)
	require.NoError(t, err)
	require.Len(t, groups, 2)

	first := groups[0]
	assert.Equal(t, "Bicicleta aro 29", first.Listing.Title, "o com mais denúncias abre a fila")
	assert.Equal(t, 3, first.Count)
	assert.Equal(t, map[domain.ReportReason]int{
		domain.ReasonScam: 1, domain.ReasonSpam: 1, domain.ReasonOther: 1,
	}, first.ByReason)
	reporters := map[string]bool{}
	for _, r := range first.Reports {
		reporters[r.Reporter.Email] = true
	}
	assert.Len(t, reporters, 3, "três pessoas diferentes")
	assert.NotContains(t, reporters, "morador@cecap.dev", "ninguém denuncia o próprio anúncio")

	assert.Equal(t, "Conserto de celulares", groups[1].Listing.Title)
	assert.Equal(t, 1, groups[1].Count)
	for _, r := range f.reports.All() {
		assert.Equal(t, domain.ReportOpen, r.Status)
	}
}

func TestRun_DoesNotDuplicateReports(t *testing.T) {
	f := newFixture(true)
	ctx := context.Background()
	_, err := seed.Run(ctx, f.deps)
	require.NoError(t, err)

	rep, err := seed.Run(ctx, f.deps)

	require.NoError(t, err)
	assert.Zero(t, rep.ReportsCreated)
	assert.Len(t, f.reports.All(), 4)
}

func TestRun_SeedsSuspendedAccountWithHiddenListing(t *testing.T) {
	f := newFixture(true)
	ctx := context.Background()

	rep, err := seed.Run(ctx, f.deps)

	require.NoError(t, err)
	assert.Equal(t, 1, rep.SuspensionsCreated)
	u := f.user(t, "suspenso@cecap.dev")
	require.NotNil(t, u.SuspendedAt)
	detail, err := f.users.AdminDetail(ctx, u.ID)
	require.NoError(t, err)
	assert.Equal(t, "Contato suspeito em anúncio, após aviso anterior.", detail.SuspensionReason)
	assert.Len(t, detail.Suspensions, 2, "a atual e uma anterior, já encerrada")

	mine := f.mine(t, "suspenso@cecap.dev")
	require.Len(t, mine, 1)
	assert.Equal(t, domain.ListingActive, mine[0].Status, "a suspensão não muda o status do anúncio")
	feed, err := f.deps.Listings.Feed(ctx, service.ScopeAll, "", "", 1, nil)
	require.NoError(t, err)
	assert.Nil(t, byTitle(feed.Items, "Violão de nylon"), "oculto do feed")
	_, err = f.deps.Listings.Get(ctx, mine[0].ID, nil)
	assert.ErrorIs(t, err, repository.ErrNotFound, "oculto do detalhe público")
}

func TestRun_SecondAdminReadsAdmin(t *testing.T) {
	f := newFixture(true)
	ctx := context.Background()
	_, err := seed.Run(ctx, f.deps)
	require.NoError(t, err)

	for _, email := range []string{"admin@cecap.dev", "admin2@cecap.dev"} {
		st, err := f.deps.Auth.CheckAccount(ctx, f.user(t, email).ID)
		require.NoError(t, err)
		assert.True(t, st.IsAdmin, email)
	}
	_, err = f.deps.Auth.CheckAccount(ctx, f.user(t, "suspenso@cecap.dev").ID)
	var suspended *service.AccountSuspendedError
	assert.ErrorAs(t, err, &suspended, "conta suspensa não é admin nem passa na checagem")
}

func TestRun_DoesNotSuspendTwice(t *testing.T) {
	f := newFixture(true)
	ctx := context.Background()
	_, err := seed.Run(ctx, f.deps)
	require.NoError(t, err)

	rep, err := seed.Run(ctx, f.deps)

	require.NoError(t, err)
	assert.Zero(t, rep.SuspensionsCreated)
	detail, err := f.users.AdminDetail(ctx, f.user(t, "suspenso@cecap.dev").ID)
	require.NoError(t, err)
	assert.Len(t, detail.Suspensions, 2)
}

func TestRun_AccountsAcceptTermsInCurrentVersion(t *testing.T) {
	f := newFixture(true)
	_, err := seed.Run(context.Background(), f.deps)
	require.NoError(t, err)

	u := f.user(t, "morador@cecap.dev")
	require.NotNil(t, u.TermsAcceptedAt)
	assert.Equal(t, service.TermsVersion, u.TermsVersion)
}
