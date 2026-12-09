package router_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// feedHoods devolve o neighborhood_name de cada item do feed, na ordem, e o indicador de
// complemento.
func (a *testAPI) feedHoods(t *testing.T, query, token string) ([]string, bool) {
	t.Helper()
	rec := a.do(t, http.MethodGet, "/listings"+query, nil, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := decodeBody[map[string]any](t, rec)
	require.Contains(t, body, "completed_with_neighbors")
	var hoods []string
	for _, it := range body["items"].([]any) {
		hoods = append(hoods, it.(map[string]any)["neighborhood_name"].(string))
	}
	return hoods, body["completed_with_neighbors"].(bool)
}

// Um anúncio no Parque Cecap, um na Vila Barros e um na Vila Miriam (sem fronteiras).
func TestFeedRoutes_Scopes(t *testing.T) {
	api := newTestAPI(t)
	cecap, _ := api.signUp(t, "cecap@example.com")
	barros, _ := api.signUpIn(t, "barros@example.com", cepBarros)
	miriam, _ := api.signUpIn(t, "miriam@example.com", cepOther)
	api.createListing(t, cecap, validListingBody())
	api.createListing(t, barros, validListingBody())
	api.createListing(t, miriam, validListingBody())

	vizinhos, completed := api.feedHoods(t, "?scope=vizinhos", barros)
	assert.ElementsMatch(t, []string{"Vila Barros", "Parque Cecap"}, vizinhos)
	assert.False(t, completed)

	vizinhosMiriam, _ := api.feedHoods(t, "?scope=vizinhos", miriam)
	assert.Equal(t, []string{"Vila Miriam"}, vizinhosMiriam, "sem fronteira, vizinhos = meu bairro")

	all, _ := api.feedHoods(t, "?scope=todos", barros)
	assert.Len(t, all, 3)
	noScope, completed := api.feedHoods(t, "", barros)
	assert.ElementsMatch(t, all, noScope, "sem alcance, o padrão é todos")
	assert.False(t, completed)
	anon, _ := api.feedHoods(t, "", "")
	assert.Len(t, anon, 3, "visitante vê todos")

	bairro, completed := api.feedHoods(t, "?scope=bairro", miriam)
	assert.Equal(t, []string{"Vila Miriam"}, bairro)
	assert.False(t, completed)
}

// Menos de N (8) anúncios na Vila Barros: "meu bairro" traz o dela e depois o do Parque
// Cecap, vizinho, e diz que completou. O "só do meu bairro" do vizinho segue oculto.
func TestFeedRoutes_NeighborhoodScopeCompletesWithNeighbors(t *testing.T) {
	api := newTestAPI(t)
	barros, _ := api.signUpIn(t, "barros@example.com", cepBarros)
	cecap, _ := api.signUp(t, "cecap@example.com")
	miriam, _ := api.signUpIn(t, "miriam@example.com", cepOther)
	api.createListing(t, barros, validListingBody())
	onlyHood := validListingBody()
	onlyHood["contact_visibility"] = "neighborhood_only"
	api.createListing(t, cecap, onlyHood)
	api.createListing(t, miriam, validListingBody())

	hoods, completed := api.feedHoods(t, "?scope=bairro", barros)
	assert.Equal(t, []string{"Vila Barros", "Parque Cecap"}, hoods)
	assert.True(t, completed)

	body := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/listings?scope=bairro", nil, barros))
	neighbor := body["items"].([]any)[1].(map[string]any)
	assert.NotContains(t, neighbor, "contact_phone")
	assert.Equal(t, "neighborhood_only", neighbor["contact_hidden_reason"])

	gifts, completed := api.feedHoods(t, "?scope=bairro&category=giveaway", barros)
	assert.Empty(t, gifts, "a categoria vale junto com o alcance")
	assert.False(t, completed, "sem doação nos vizinhos, não há com o que completar")

	page2, completed := api.feedHoods(t, "?scope=bairro&page=2", barros)
	assert.Empty(t, page2)
	assert.True(t, completed, "a indicação vale em todas as páginas")
}

func TestFeedRoutes_NeighborhoodScopesRequireLogin(t *testing.T) {
	api := newTestAPI(t)
	for _, scope := range []string{"bairro", "vizinhos"} {
		rec := api.do(t, http.MethodGet, "/listings?scope="+scope, nil, "")
		assert.Equal(t, http.StatusBadRequest, rec.Code, scope)
		body := decodeBody[map[string]string](t, rec)
		assert.Equal(t, "scope", body["field"], scope)
		assert.Equal(t, "Entre na sua conta para ver os anúncios do seu bairro", body["error"], scope)
	}
}

func TestFeedRoutes_InvalidScope400(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "s@example.com")
	for _, tok := range []string{token, ""} {
		rec := api.do(t, http.MethodGet, "/listings?scope=cidade", nil, tok)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "scope", decodeBody[map[string]string](t, rec)["field"])
	}
}

// GET /listings?q= filtra por título e descrição, junto com o alcance e a categoria.
func TestFeedRoutes_Search(t *testing.T) {
	api := newTestAPI(t)
	barros, _ := api.signUpIn(t, "barros@example.com", cepBarros)
	bike := validListingBody()
	bike["title"], bike["description"] = "Bicicleta infantil", "Aro 16, quase nova"
	api.createListing(t, barros, bike)
	api.createListing(t, barros, validListingBody())
	coffee := validListingBody()
	coffee["title"] = "Café em grão"
	api.createListing(t, barros, coffee)

	titles := func(query string) []string {
		t.Helper()
		rec := api.do(t, http.MethodGet, "/listings"+query, nil, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var got []string
		for _, it := range decodeBody[map[string]any](t, rec)["items"].([]any) {
			got = append(got, it.(map[string]any)["title"].(string))
		}
		return got
	}
	assert.Equal(t, []string{"Bicicleta infantil"}, titles("?q=bicicleta+aro"))
	assert.Equal(t, []string{"Café em grão"}, titles("?q=CAFE"))
	assert.Empty(t, titles("?q=bicicleta&category=giveaway"))
	assert.Len(t, titles("?q=+++"), 3, "só espaços é o feed sem busca")

	hoods, _ := api.feedHoods(t, "?scope=bairro&q=bicicleta", barros)
	assert.Equal(t, []string{"Vila Barros"}, hoods)
}

func TestFeedRoutes_InvalidSearch400(t *testing.T) {
	api := newTestAPI(t)
	long := "?q=" + strings.Repeat("a", 101)
	for _, query := range []string{"?q=a", long, "?scope=todos&q=x", "?q=%FF%FE", "?q=ab%00"} {
		rec := api.do(t, http.MethodGet, "/listings"+query, nil, "")
		assert.Equal(t, http.StatusBadRequest, rec.Code, query)
		assert.Equal(t, "q", decodeBody[map[string]string](t, rec)["field"], query)
	}
}
