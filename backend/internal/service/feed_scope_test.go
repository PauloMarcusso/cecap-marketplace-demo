package service_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Bairros com fronteira no fixture (CecapNeighborhoods, como a migration 000014):
// Parque Cecap–Vila Barros e Parque Cecap–Vila Fátima. Vila Barros e Vila Fátima não
// fazem fronteira entre si, e Vila Miriam não tem fronteira nenhuma.
const hoodFatima = "Vila Fátima"

// publishIn cria n anúncios de um morador do bairro, um minuto depois do outro a partir de
// *f.clock, e devolve os IDs na ordem de criação.
func (f *listingFixture) publishIn(t *testing.T, hood string, n int, in service.ListingInput) []uuid.UUID {
	t.Helper()
	owner := f.userIn(t, hood)
	ids := make([]uuid.UUID, n)
	for i := range n {
		*f.clock = f.clock.Add(time.Minute)
		l, err := f.svc.Create(context.Background(), owner, in)
		require.NoError(t, err)
		ids[i] = l.ID
	}
	return ids
}

func hoodsOf(items []domain.Listing) []string {
	got := make([]string, len(items))
	for i, l := range items {
		got[i] = *l.NeighborhoodName
	}
	return got
}

func idsOf(items []domain.Listing) []uuid.UUID {
	got := make([]uuid.UUID, len(items))
	for i, l := range items {
		got[i] = l.ID
	}
	return got
}

// Um anúncio em cada bairro; o feed de cada alcance traz os bairros certos.
func TestFeed_ScopesBringTheRightNeighborhoods(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	for _, hood := range []string{hoodCecap, hoodBarros, hoodFatima, hoodMiriam} {
		f.publishIn(t, hood, 1, saleInput())
	}

	cases := map[string]struct {
		viewerHood string
		scope      service.FeedScope
		want       []string
	}{
		"todos, explícito":                 {hoodBarros, service.ScopeAll, []string{hoodMiriam, hoodFatima, hoodBarros, hoodCecap}},
		"sem alcance é todos":              {hoodBarros, "", []string{hoodMiriam, hoodFatima, hoodBarros, hoodCecap}},
		"vizinhos da Vila Barros":          {hoodBarros, service.ScopeNeighbors, []string{hoodBarros, hoodCecap}},
		"vizinhos do Parque Cecap":         {hoodCecap, service.ScopeNeighbors, []string{hoodFatima, hoodBarros, hoodCecap}},
		"vizinhos não é transitivo":        {hoodFatima, service.ScopeNeighbors, []string{hoodFatima, hoodCecap}},
		"sem fronteira, vizinhos = bairro": {hoodMiriam, service.ScopeNeighbors, []string{hoodMiriam}},
		"sem fronteira, meu bairro":        {hoodMiriam, service.ScopeNeighborhood, []string{hoodMiriam}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			viewer := f.userIn(t, tc.viewerHood)
			page, err := f.svc.Feed(ctx, tc.scope, "", "", 1, &viewer)
			require.NoError(t, err)
			assert.Equal(t, tc.want, hoodsOf(page.Items))
			assert.False(t, page.CompletedWithNeighbors, "só \"meu bairro\" completa")
		})
	}
}

// Com N ou mais anúncios no bairro, "meu bairro" traz só os do bairro.
func TestFeed_NeighborhoodScopeWithEnoughListingsDoesNotComplete(t *testing.T) {
	f := newListingFixture(t)
	f.publishIn(t, hoodCecap, 3, saleInput())
	f.publishIn(t, hoodBarros, service.DefaultFeedFillMin, saleInput())
	viewer := f.userIn(t, hoodBarros)

	page, err := f.svc.Feed(context.Background(), service.ScopeNeighborhood, "", "", 1, &viewer)

	require.NoError(t, err)
	assert.Len(t, page.Items, service.DefaultFeedFillMin)
	for _, h := range hoodsOf(page.Items) {
		assert.Equal(t, hoodBarros, h)
	}
	assert.False(t, page.CompletedWithNeighbors)
}

// Com menos de N no bairro, vêm os do bairro e depois os dos vizinhos (não os de quem não
// faz fronteira), cada grupo do mais novo para o mais antigo.
func TestFeed_NeighborhoodScopeCompletesWithNeighborsOwnFirst(t *testing.T) {
	f := newListingFixture(t)
	barros := f.publishIn(t, hoodBarros, 2, saleInput())
	cecap := f.publishIn(t, hoodCecap, 2, saleInput())
	f.publishIn(t, hoodMiriam, 1, saleInput())
	viewer := f.userIn(t, hoodBarros)

	page, err := f.svc.Feed(context.Background(), service.ScopeNeighborhood, "", "", 1, &viewer)

	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{barros[1], barros[0], cecap[1], cecap[0]}, idsOf(page.Items),
		"os do bairro primeiro, apesar de os do Cecap serem mais novos; Vila Miriam fica fora")
	assert.True(t, page.CompletedWithNeighbors)
}

// Bairro sem fronteira não tem com o que completar.
func TestFeed_NeighborhoodScopeWithoutBordersDoesNotComplete(t *testing.T) {
	f := newListingFixture(t)
	f.publishIn(t, hoodCecap, 1, saleInput())
	f.publishIn(t, hoodMiriam, 1, saleInput())
	viewer := f.userIn(t, hoodMiriam)

	page, err := f.svc.Feed(context.Background(), service.ScopeNeighborhood, "", "", 1, &viewer)

	require.NoError(t, err)
	assert.Equal(t, []string{hoodMiriam}, hoodsOf(page.Items))
	assert.False(t, page.CompletedWithNeighbors)
}

// A contagem do bairro já considera a categoria: 9 vendas não impedem o complemento das doações.
func TestFeed_NeighborhoodScopeCountsWithCategory(t *testing.T) {
	f := newListingFixture(t)
	gift := saleInput()
	gift.Category, gift.Price = domain.CategoryGiveaway, nil
	f.publishIn(t, hoodBarros, service.DefaultFeedFillMin+1, saleInput())
	barrosGift := f.publishIn(t, hoodBarros, 1, gift)
	cecapGift := f.publishIn(t, hoodCecap, 1, gift)
	f.publishIn(t, hoodCecap, 1, saleInput())
	viewer := f.userIn(t, hoodBarros)
	ctx := context.Background()

	gifts, err := f.svc.Feed(ctx, service.ScopeNeighborhood, domain.CategoryGiveaway, "", 1, &viewer)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{barrosGift[0], cecapGift[0]}, idsOf(gifts.Items))
	assert.True(t, gifts.CompletedWithNeighbors)

	sales, err := f.svc.Feed(ctx, service.ScopeNeighborhood, domain.CategorySale, "", 1, &viewer)
	require.NoError(t, err)
	assert.Len(t, sales.Items, service.DefaultFeedFillMin+1)
	assert.False(t, sales.CompletedWithNeighbors)
}

// "Bairros vizinhos" também respeita a categoria.
func TestFeed_NeighborsScopeFiltersCategory(t *testing.T) {
	f := newListingFixture(t)
	gift := saleInput()
	gift.Category, gift.Price = domain.CategoryGiveaway, nil
	f.publishIn(t, hoodCecap, 1, saleInput())
	cecapGift := f.publishIn(t, hoodCecap, 1, gift)
	f.publishIn(t, hoodMiriam, 1, gift)
	viewer := f.userIn(t, hoodBarros)

	page, err := f.svc.Feed(context.Background(), service.ScopeNeighbors, domain.CategoryGiveaway, "", 1, &viewer)

	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{cecapGift[0]}, idsOf(page.Items))
}

// O complemento pagina como uma lista só: os do bairro na frente, nenhum repetido entre
// páginas, e todas as páginas dizem que completou.
func TestFeed_CompletedFeedPaginatesWithoutRepeating(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	barros := f.publishIn(t, hoodBarros, 2, saleInput())
	f.publishIn(t, hoodCecap, service.PageSize+3, saleInput())
	viewer := f.userIn(t, hoodBarros)

	page1, err := f.svc.Feed(ctx, service.ScopeNeighborhood, "", "", 1, &viewer)
	require.NoError(t, err)
	page2, err := f.svc.Feed(ctx, service.ScopeNeighborhood, "", "", 2, &viewer)
	require.NoError(t, err)

	assert.Len(t, page1.Items, service.PageSize)
	assert.True(t, page1.HasMore)
	assert.Equal(t, []uuid.UUID{barros[1], barros[0]}, idsOf(page1.Items[:2]),
		"os do bairro abrem a primeira página, mesmo sendo os mais antigos")
	assert.Len(t, page2.Items, 5)
	assert.False(t, page2.HasMore)
	assert.True(t, page1.CompletedWithNeighbors)
	assert.True(t, page2.CompletedWithNeighbors, "a indicação é a mesma em todas as páginas")

	seen := map[uuid.UUID]bool{}
	for _, l := range append(page1.Items, page2.Items...) {
		assert.False(t, seen[l.ID], "anúncio repetido entre páginas")
		seen[l.ID] = true
	}
	assert.Len(t, seen, service.PageSize+5)
}

// N vem da configuração: com N = 2, dois anúncios no bairro bastam.
func TestFeed_FillMinComesFromDeps(t *testing.T) {
	f := newListingFixture(t)
	f.publishIn(t, hoodCecap, 1, saleInput())
	f.publishIn(t, hoodBarros, 2, saleInput())
	viewer := f.userIn(t, hoodBarros)
	ctx := context.Background()

	for fillMin, completes := range map[int]bool{2: false, 3: true} {
		svc := service.NewListingService(service.ListingDeps{
			Listings: f.listings, Users: f.users, Borders: f.hoods, FeedFillMin: fillMin,
		})
		page, err := svc.Feed(ctx, service.ScopeNeighborhood, "", "", 1, &viewer)
		require.NoError(t, err)
		assert.Equal(t, completes, page.CompletedWithNeighbors, "N = %d", fillMin)
	}
}

// Sem login não há bairro: "meu bairro" e "bairros vizinhos" pedem para entrar.
func TestFeed_NeighborhoodScopesRequireLogin(t *testing.T) {
	f := newListingFixture(t)
	f.publishIn(t, hoodCecap, 1, saleInput())

	for _, scope := range []service.FeedScope{service.ScopeNeighborhood, service.ScopeNeighbors} {
		_, err := f.svc.Feed(context.Background(), scope, "", "", 1, nil)
		var verr *service.ValidationError
		require.ErrorAs(t, err, &verr, scope)
		assert.Equal(t, "scope", verr.Field)
		assert.Contains(t, verr.Message, "Entre na sua conta", scope)
	}

	page, err := f.svc.Feed(context.Background(), service.ScopeAll, "", "", 1, nil)
	require.NoError(t, err)
	assert.Len(t, page.Items, 1, "\"todos\" continua aberto a visitantes")
}

// Token de usuário que não existe mais vale como visitante.
func TestFeed_NeighborhoodScopeWithDeletedViewerRequiresLogin(t *testing.T) {
	f := newListingFixture(t)
	gone := uuid.New()

	_, err := f.svc.Feed(context.Background(), service.ScopeNeighborhood, "", "", 1, &gone)

	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "scope", verr.Field)
}

func TestFeed_InvalidScope(t *testing.T) {
	f := newListingFixture(t)
	viewer := f.userIn(t, hoodBarros)

	for _, scope := range []service.FeedScope{"cidade", "BAIRRO", "meu bairro"} {
		_, err := f.svc.Feed(context.Background(), scope, "", "", 1, &viewer)
		var verr *service.ValidationError
		require.ErrorAs(t, err, &verr, scope)
		assert.Equal(t, "scope", verr.Field)
	}
}

// O contato segue redactContact em todo alcance: no complemento, o "só do meu bairro" do
// vizinho continua oculto, e o do próprio bairro aparece.
func TestFeed_CompletedFeedStillRedactsContact(t *testing.T) {
	f := newListingFixture(t)
	f.publishIn(t, hoodCecap, 1, neighborhoodOnlyInput())
	f.publishIn(t, hoodBarros, 1, neighborhoodOnlyInput())
	viewer := f.userIn(t, hoodBarros)

	for _, scope := range []service.FeedScope{service.ScopeNeighborhood, service.ScopeNeighbors, service.ScopeAll} {
		page, err := f.svc.Feed(context.Background(), scope, "", "", 1, &viewer)
		require.NoError(t, err)
		require.Len(t, page.Items, 2, scope)
		byHood := map[string]domain.Listing{}
		for _, l := range page.Items {
			byHood[*l.NeighborhoodName] = l
		}
		assert.Nil(t, byHood[hoodBarros].ContactWhatsApp, scope, "o feed nunca traz contato")
		assert.Empty(t, byHood[hoodBarros].ContactHiddenReason, scope)
		assert.Nil(t, byHood[hoodCecap].ContactWhatsApp, scope)
		assert.Equal(t, domain.HiddenNeighborhoodOnly, byHood[hoodCecap].ContactHiddenReason, scope)
	}
}

// Vizinho com fronteira mas sem anúncio na categoria: não há com o que completar, então a
// lista é só a do bairro e a resposta não diz que completou.
func TestFeed_NeighborhoodScopeDoesNotCompleteWhenNeighborsHaveNothing(t *testing.T) {
	f := newListingFixture(t)
	gift := saleInput()
	gift.Category, gift.Price = domain.CategoryGiveaway, nil
	barrosGift := f.publishIn(t, hoodBarros, 1, gift)
	f.publishIn(t, hoodCecap, 2, saleInput())
	f.publishIn(t, hoodMiriam, 1, gift)
	viewer := f.userIn(t, hoodBarros)

	for page := 1; page <= 2; page++ {
		got, err := f.svc.Feed(context.Background(), service.ScopeNeighborhood, domain.CategoryGiveaway, "", page, &viewer)
		require.NoError(t, err)
		if page == 1 {
			assert.Equal(t, []uuid.UUID{barrosGift[0]}, idsOf(got.Items))
		}
		assert.False(t, got.CompletedWithNeighbors, "página %d", page)
	}
}

// Usuário sem bairro (dado antigo) não tem referência para "meu bairro" nem "vizinhos".
func TestFeed_NeighborhoodScopesWithoutNeighborhood(t *testing.T) {
	f := newListingFixture(t)
	f.publishIn(t, hoodCecap, 1, saleInput())
	viewer := f.userWith(t, noHood, func(u *domain.User) { u.EmailConfirmedAt = &t0 })

	for _, scope := range []service.FeedScope{service.ScopeNeighborhood, service.ScopeNeighbors} {
		_, err := f.svc.Feed(context.Background(), scope, "", "", 1, &viewer)
		var verr *service.ValidationError
		require.ErrorAs(t, err, &verr, scope)
		assert.Equal(t, "scope", verr.Field, scope)
		assert.Equal(t, "Seu cadastro não tem bairro; veja todos os anúncios", verr.Message, scope)
	}
	page, err := f.svc.Feed(context.Background(), service.ScopeAll, "", "", 1, &viewer)
	require.NoError(t, err)
	assert.Len(t, page.Items, 1, "\"todos\" continua valendo")
}

// Com alcance, o usuário lido para achar o bairro serve também para a regra do contato:
// uma leitura por pedido, e o contato continua redigido.
func TestFeed_ScopeReadsViewerOnce(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	f.publishIn(t, hoodCecap, 1, saleInput())
	viewer := f.userIn(t, hoodBarros)

	users := &countingUsers{Users: f.users}
	svc := service.NewListingService(service.ListingDeps{Listings: f.listings, Users: users, Borders: f.hoods})
	for _, scope := range []service.FeedScope{service.ScopeNeighborhood, service.ScopeNeighbors} {
		users.gets = 0
		page, err := svc.Feed(ctx, scope, "", "", 1, &viewer)
		require.NoError(t, err)
		require.Len(t, page.Items, 1, scope)
		assert.Equal(t, 1, users.gets, scope)
		assert.Empty(t, page.Items[0].ContactPhone, "contato só do bairro do anúncio continua oculto")
	}
}

func searchInput(title, description string) service.ListingInput {
	in := saleInput()
	in.Title, in.Description = title, description
	return in
}

// q fora de 2..100 caracteres (contados sem os espaços das pontas, em letras e não em bytes)
// é 400 em "q"; vazio ou só espaços é o feed sem busca.
func TestFeed_SearchValidation(t *testing.T) {
	f := newListingFixture(t)
	f.publishIn(t, hoodCecap, 1, searchInput("Bicicleta aro 29", ""))
	f.publishIn(t, hoodCecap, 1, searchInput("Sofá", ""))
	ctx := context.Background()

	for name, q := range map[string]string{
		"um caractere":               "a",
		"um caractere entre espaços": "  é  ",
		"101 caracteres":             strings.Repeat("a", 101),
		"101 letras acentuadas":      strings.Repeat("á", 101),
		"bytes que não são UTF-8":    "\xff\xfe",
		"byte nulo":                  "ab\x00",
	} {
		_, err := f.svc.Feed(ctx, service.ScopeAll, "", q, 1, nil)
		var ve *service.ValidationError
		require.ErrorAs(t, err, &ve, name)
		assert.Equal(t, "q", ve.Field, name)
	}

	for name, q := range map[string]string{
		"vazio": "", "só espaços": "   ", "dois caracteres": "aa",
		"100 letras acentuadas": strings.Repeat("á", 100), "100 com espaços nas pontas": "  " + strings.Repeat("a", 100) + "  ",
	} {
		_, err := f.svc.Feed(ctx, service.ScopeAll, "", q, 1, nil)
		assert.NoError(t, err, name)
	}

	all, err := f.svc.Feed(ctx, service.ScopeAll, "", "   ", 1, nil)
	require.NoError(t, err)
	assert.Len(t, all.Items, 2, "só espaços é o mesmo que não buscar")
}

// A busca separa as palavras e exige todas, sem acento e sem caixa, no título ou na descrição.
func TestFeed_SearchMatchesAllWords(t *testing.T) {
	f := newListingFixture(t)
	bike := f.publishIn(t, hoodCecap, 1, searchInput("Bicicleta infantil", "aro 16"))
	f.publishIn(t, hoodCecap, 1, searchInput("Bicicleta", "sem tamanho"))
	cafe := f.publishIn(t, hoodCecap, 1, searchInput("Café moído", ""))
	ctx := context.Background()

	page, err := f.svc.Feed(ctx, service.ScopeAll, "", "  BICICLETA   aro ", 1, nil)
	require.NoError(t, err)
	assert.Equal(t, bike, idsOf(page.Items))

	page, err = f.svc.Feed(ctx, service.ScopeAll, "", "cafe", 1, nil)
	require.NoError(t, err)
	assert.Equal(t, cafe, idsOf(page.Items))
}

// A busca vale junto com a categoria e o alcance.
func TestFeed_SearchWithCategoryAndScope(t *testing.T) {
	f := newListingFixture(t)
	gift := searchInput("Bicicleta doada", "")
	gift.Category, gift.Price = domain.CategoryGiveaway, nil
	barrosSale := f.publishIn(t, hoodBarros, 1, searchInput("Bicicleta à venda", ""))
	barrosGift := f.publishIn(t, hoodBarros, 1, gift)
	f.publishIn(t, hoodBarros, 1, searchInput("Sofá", ""))
	cecapSale := f.publishIn(t, hoodCecap, 1, searchInput("Bicicleta usada", ""))
	f.publishIn(t, hoodMiriam, 1, searchInput("Bicicleta longe", ""))
	viewer := f.userIn(t, hoodBarros)
	ctx := context.Background()

	gifts, err := f.svc.Feed(ctx, service.ScopeAll, domain.CategoryGiveaway, "bicicleta", 1, &viewer)
	require.NoError(t, err)
	assert.Equal(t, barrosGift, idsOf(gifts.Items))

	near, err := f.svc.Feed(ctx, service.ScopeNeighbors, domain.CategorySale, "bicicleta", 1, &viewer)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{cecapSale[0], barrosSale[0]}, idsOf(near.Items))
}

// Em "meu bairro", as duas contas do complemento consideram a busca: 9 sofás no bairro não
// impedem que a busca por bicicleta complete com o vizinho, e os do bairro vêm primeiro.
func TestFeed_NeighborhoodScopeCompletesWithSearch(t *testing.T) {
	f := newListingFixture(t)
	f.publishIn(t, hoodBarros, service.DefaultFeedFillMin+1, searchInput("Sofá", ""))
	barrosBike := f.publishIn(t, hoodBarros, 1, searchInput("Bicicleta antiga", ""))
	cecapBike := f.publishIn(t, hoodCecap, 1, searchInput("Bicicleta nova", ""))
	f.publishIn(t, hoodCecap, 1, searchInput("Mesa", ""))
	viewer := f.userIn(t, hoodBarros)
	ctx := context.Background()

	bikes, err := f.svc.Feed(ctx, service.ScopeNeighborhood, "", "bicicleta", 1, &viewer)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{barrosBike[0], cecapBike[0]}, idsOf(bikes.Items))
	assert.True(t, bikes.CompletedWithNeighbors)

	sofas, err := f.svc.Feed(ctx, service.ScopeNeighborhood, "", "sofa", 1, &viewer)
	require.NoError(t, err)
	assert.Len(t, sofas.Items, service.DefaultFeedFillMin+1)
	assert.False(t, sofas.CompletedWithNeighbors, "o bairro chega a N com a busca")

	fridges, err := f.svc.Feed(ctx, service.ScopeNeighborhood, "", "geladeira", 1, &viewer)
	require.NoError(t, err)
	assert.Empty(t, fridges.Items)
	assert.False(t, fridges.CompletedWithNeighbors, "vizinho sem anúncio que casa: não completa")
}

// A busca pagina sem repetir, também no complemento.
func TestFeed_SearchPaginatesWithoutRepeating(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	barros := f.publishIn(t, hoodBarros, 2, searchInput("Bicicleta", ""))
	f.publishIn(t, hoodBarros, 3, searchInput("Sofá", ""))
	f.publishIn(t, hoodCecap, service.PageSize+3, searchInput("Bicicleta", ""))
	f.publishIn(t, hoodCecap, 4, searchInput("Mesa", ""))
	viewer := f.userIn(t, hoodBarros)

	page1, err := f.svc.Feed(ctx, service.ScopeNeighborhood, "", "bicicleta", 1, &viewer)
	require.NoError(t, err)
	page2, err := f.svc.Feed(ctx, service.ScopeNeighborhood, "", "bicicleta", 2, &viewer)
	require.NoError(t, err)

	assert.Len(t, page1.Items, service.PageSize)
	assert.True(t, page1.HasMore)
	assert.Equal(t, []uuid.UUID{barros[1], barros[0]}, idsOf(page1.Items[:2]))
	assert.Len(t, page2.Items, 5)
	assert.False(t, page2.HasMore)
	seen := map[uuid.UUID]bool{}
	for _, l := range append(page1.Items, page2.Items...) {
		assert.False(t, seen[l.ID], "anúncio repetido entre páginas")
		assert.Equal(t, "Bicicleta", l.Title)
		seen[l.ID] = true
	}
	assert.Len(t, seen, service.PageSize+5)
}
