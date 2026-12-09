package router_test

import (
	"net/http"
	"net/url"
	"testing"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type adminListingItem struct {
	domain.Listing
	Owner domain.ListingOwner `json:"owner"`
}

type adminListingPage struct {
	Items    []adminListingItem `json:"items"`
	HasMore  bool               `json:"has_more"`
	PageSize int                `json:"page_size"`
}

func (a *testAPI) adminListings(t *testing.T, query, token string) adminListingPage {
	t.Helper()
	rec := a.do(t, http.MethodGet, "/admin/listings"+query, nil, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return decodeBody[adminListingPage](t, rec)
}

// adminIn cadastra um admin no bairro do CEP dado; confirmed decide se o e-mail é
// confirmado. A permissão é lida do banco, então o token do cadastro já serve.
func (a *testAPI) adminIn(t *testing.T, email, cep string, confirmed bool) string {
	t.Helper()
	var token string
	var id uuid.UUID
	if confirmed {
		token, id = a.signUpIn(t, email, cep)
	} else {
		token, id = a.signUpUnconfirmedIn(t, email, cep)
	}
	a.users.SetAdmin(id, true)
	return token
}

func neighborhoodOnlyBody(title string) map[string]any {
	return map[string]any{
		"title": title, "category": "giveaway", "contact_phone": "11977776666",
		"contact_whatsapp": "11966665555", "contact_visibility": "neighborhood_only",
	}
}

// Critério 2: o admin vê anúncios em qualquer situação, com o dono (nome e e-mail).
func TestAdminListings_AnyStatusWithOwner(t *testing.T) {
	api := newTestAPI(t)
	owner, ownerID := api.signUp(t, "dono@example.com")
	admin := api.signUpAdmin(t, "admin@example.com")
	active := api.createListing(t, owner, validListingBody())
	paused := api.createListing(t, owner, neighborhoodOnlyBody("Geladeira"))
	rec := api.do(t, http.MethodPatch, "/listings/"+paused.ID.String()+"/status", map[string]string{"status": "paused"}, owner)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	page := api.adminListings(t, "", admin)
	require.Len(t, page.Items, 2)
	assert.False(t, page.HasMore)
	assert.Equal(t, 20, page.PageSize)
	assert.Equal(t, paused.ID, page.Items[0].ID, "mais novos primeiro")
	assert.Equal(t, domain.ListingPaused, page.Items[0].Status)
	assert.Equal(t, active.ID, page.Items[1].ID)
	for _, it := range page.Items {
		assert.Equal(t, ownerID, it.UserID)
		assert.Equal(t, domain.ListingOwner{Name: "Maria", Email: "dono@example.com"}, it.Owner)
	}

	// O dono vem só com nome e e-mail: nada do perfil (telefone, WhatsApp, endereço).
	raw := decodeBody[struct {
		Items []map[string]any `json:"items"`
	}](t, api.do(t, http.MethodGet, "/admin/listings", nil, admin))
	assert.Equal(t, map[string]any{"name": "Maria", "email": "dono@example.com"}, raw.Items[0]["owner"])
	assert.Equal(t, "Parque Cecap", raw.Items[0]["neighborhood_name"])
}

func TestAdminListings_EmptyIsList(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	rec := api.do(t, http.MethodGet, "/admin/listings", nil, admin)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"items":[],"has_more":false,"page_size":20}`, rec.Body.String())
}

// Critério 2: busca e filtros por situação, categoria, bairro e dono, paginada.
func TestAdminListings_Filters(t *testing.T) {
	api := newTestAPI(t)
	cecap, cecapID := api.signUp(t, "cecap@example.com")
	barros, barrosID := api.signUpIn(t, "barros@example.com", cepBarros)
	admin := api.signUpAdmin(t, "admin@example.com")
	sofa := api.createListing(t, cecap, validListingBody()) // "Sofá 3 lugares", sale
	geladeira := api.createListing(t, cecap, neighborhoodOnlyBody("Geladeira Cônsul"))
	bike := api.createListing(t, barros, neighborhoodOnlyBody("Bicicleta"))
	rec := api.do(t, http.MethodPatch, "/listings/"+geladeira.ID.String()+"/status", map[string]string{"status": "sold"}, cecap)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	barrosUser, err := api.users.GetByID(t.Context(), barrosID)
	require.NoError(t, err)
	barrosHood := barrosUser.NeighborhoodID.String()

	ids := func(q string) []uuid.UUID {
		t.Helper()
		out := []uuid.UUID{}
		for _, it := range api.adminListings(t, q, admin).Items {
			out = append(out, it.ID)
		}
		return out
	}
	assert.Equal(t, []uuid.UUID{geladeira.ID}, ids("?status=sold"))
	assert.Equal(t, []uuid.UUID{sofa.ID}, ids("?category=sale"))
	assert.Equal(t, []uuid.UUID{bike.ID}, ids("?neighborhood_id="+barrosHood))
	// O id do bairro sai no próprio item, para a tela montar o filtro sem outra rota.
	raw := decodeBody[struct {
		Items []map[string]any `json:"items"`
	}](t, api.do(t, http.MethodGet, "/admin/listings?user_id="+barrosID.String(), nil, admin))
	require.Len(t, raw.Items, 1)
	assert.Equal(t, barrosHood, raw.Items[0]["neighborhood_id"])
	assert.Equal(t, []uuid.UUID{geladeira.ID, sofa.ID}, ids("?user_id="+cecapID.String()))
	assert.Equal(t, []uuid.UUID{geladeira.ID}, ids("?q="+url.QueryEscape("consul")), "busca sem acento")
	assert.Equal(t, []uuid.UUID{sofa.ID}, ids("?user_id="+cecapID.String()+"&status=active&category=sale&q=sofa"))
	assert.Empty(t, ids("?user_id="+uuid.NewString()))
	assert.Empty(t, ids("?page=2"))
	assert.Len(t, ids("?page=abc"), 3, "página inválida vira a primeira, como no feed")
}

func TestAdminListings_Pagination(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	admin := api.signUpAdmin(t, "admin@example.com")
	for range 21 {
		api.createListing(t, owner, validListingBody())
	}
	first := api.adminListings(t, "", admin)
	assert.Len(t, first.Items, 20)
	assert.True(t, first.HasMore)
	second := api.adminListings(t, "?page=2", admin)
	assert.Len(t, second.Items, 1)
	assert.False(t, second.HasMore)
}

func TestAdminListings_InvalidFilters(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	cases := map[string]string{
		"?status=removido":              "status",
		"?category=carro":               "category",
		"?neighborhood_id=cecap":        "neighborhood_id",
		"?user_id=123":                  "user_id",
		"?q=a":                          "q",
		"?q=" + url.QueryEscape("\x00"): "q",
	}
	for q, field := range cases {
		rec := api.do(t, http.MethodGet, "/admin/listings"+q, nil, admin)
		require.Equal(t, http.StatusBadRequest, rec.Code, q)
		assert.Equal(t, field, decodeBody[map[string]string](t, rec)["field"], q)
	}
}

// Critério 3: o admin passa pela mesma regra de contato do feed, com o bairro e a
// confirmação dele lidos do banco, e a lista nunca traz telefone nem WhatsApp (#295):
// só o contact_hidden_reason do redactContact fica.
func TestAdminListings_ContactFollowsVisibilityRule(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com") // Parque Cecap
	onlyHood := api.createListing(t, owner, neighborhoodOnlyBody("Só do bairro"))
	registered := api.createListing(t, owner, validListingBody())

	contact := func(token string) map[uuid.UUID]adminListingItem {
		t.Helper()
		out := map[uuid.UUID]adminListingItem{}
		for _, it := range api.adminListings(t, "", token).Items {
			out[it.ID] = it
		}
		return out
	}

	// Admin de outro bairro, confirmado: o "só do bairro" sai com o motivo; o "todos"
	// sai sem motivo, mas também sem contato, porque a lista nunca o traz.
	other := contact(api.adminIn(t, "barros@example.com", cepBarros, true))
	assert.Nil(t, other[onlyHood.ID].ContactPhone)
	assert.Nil(t, other[onlyHood.ID].ContactWhatsApp)
	assert.Equal(t, domain.HiddenNeighborhoodOnly, other[onlyHood.ID].ContactHiddenReason)
	assert.Nil(t, other[registered.ID].ContactPhone)
	assert.Nil(t, other[registered.ID].ContactWhatsApp)
	assert.Empty(t, other[registered.ID].ContactHiddenReason)

	// Admin do mesmo bairro sem e-mail confirmado: nenhum contato.
	unconfirmed := contact(api.adminIn(t, "semconfirmar@example.com", cepCecap, false))
	for _, id := range []uuid.UUID{onlyHood.ID, registered.ID} {
		assert.Nil(t, unconfirmed[id].ContactPhone)
		assert.Nil(t, unconfirmed[id].ContactWhatsApp)
		assert.Equal(t, domain.HiddenEmailUnconfirmed, unconfirmed[id].ContactHiddenReason)
	}

	// Admin do mesmo bairro e confirmado: nenhum motivo, e mesmo assim nenhum contato
	// na lista (ele abre o anúncio um a um, no detalhe).
	same := contact(api.adminIn(t, "cecap@example.com", cepCecap, true))
	for _, id := range []uuid.UUID{onlyHood.ID, registered.ID} {
		assert.Nil(t, same[id].ContactPhone)
		assert.Nil(t, same[id].ContactWhatsApp)
		assert.Empty(t, same[id].ContactHiddenReason)
	}

	// Um anúncio pausado de outro bairro também passa pela regra (não só os ativos).
	rec := api.do(t, http.MethodPatch, "/listings/"+onlyHood.ID.String()+"/status", map[string]string{"status": "paused"}, owner)
	require.Equal(t, http.StatusOK, rec.Code)
	other = contact(api.adminIn(t, "barros2@example.com", cepBarros, true))
	assert.Equal(t, domain.ListingPaused, other[onlyHood.ID].Status)
	assert.Nil(t, other[onlyHood.ID].ContactPhone)
	assert.Nil(t, other[onlyHood.ID].ContactWhatsApp)
}

// O admin que muda de bairro recebe o motivo conforme o bairro novo na requisição
// seguinte: o estado vem do banco, não do token.
func TestAdminListings_ContactReadsViewerFromStore(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	l := api.createListing(t, owner, neighborhoodOnlyBody("Só do bairro"))
	token, id := api.signUpIn(t, "admin@example.com", cepCecap)
	api.users.SetAdmin(id, true)
	first := api.adminListings(t, "", token).Items[0]
	assert.Empty(t, first.ContactHiddenReason)
	assert.Nil(t, first.ContactPhone)

	_, barrosID := api.signUpIn(t, "barros@example.com", cepBarros)
	barrosUser, err := api.users.GetByID(t.Context(), barrosID)
	require.NoError(t, err)
	api.users.Edit(id, func(u *domain.User) { u.NeighborhoodID = barrosUser.NeighborhoodID })
	got := api.adminListings(t, "", token).Items[0]
	assert.Equal(t, l.ID, got.ID)
	assert.Nil(t, got.ContactPhone)
	assert.Equal(t, domain.HiddenNeighborhoodOnly, got.ContactHiddenReason)
}

type overviewBody struct {
	Users struct {
		Total     int `json:"total"`
		Confirmed int `json:"confirmed"`
	} `json:"users"`
	Listings struct {
		ByStatus map[string]int `json:"by_status"`
	} `json:"listings"`
	Reports struct {
		Open int `json:"open"`
	} `json:"reports"`
	NeighborhoodsWithActiveListings int `json:"neighborhoods_with_active_listings"`
	Last7Days                       struct {
		NewUsers    int `json:"new_users"`
		NewListings int `json:"new_listings"`
	} `json:"last_7_days"`
}

// Critério 6: a visão geral traz só números atuais.
func TestAdminOverview(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com") // Cecap, confirmado
	cecap, _ := api.signUp(t, "cecap@example.com")   // Cecap, confirmado
	barros, _ := api.signUpIn(t, "barros@example.com", cepBarros)
	api.signUpUnconfirmed(t, "semconfirmar@example.com")
	api.createListing(t, cecap, validListingBody())
	api.createListing(t, cecap, validListingBody())
	b := api.createListing(t, barros, validListingBody())
	rec := api.do(t, http.MethodPatch, "/listings/"+b.ID.String()+"/status", map[string]string{"status": "paused"}, barros)
	require.Equal(t, http.StatusOK, rec.Code)

	rec = api.do(t, http.MethodGet, "/admin/overview", nil, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := decodeBody[overviewBody](t, rec)
	assert.Equal(t, 4, got.Users.Total)
	assert.Equal(t, 3, got.Users.Confirmed)
	assert.Equal(t, map[string]int{"active": 2, "paused": 1, "sold": 0, "expired": 0}, got.Listings.ByStatus)
	assert.Equal(t, 1, got.NeighborhoodsWithActiveListings, "Vila Barros só tem anúncio pausado")
	assert.Equal(t, 4, got.Last7Days.NewUsers)
	assert.Equal(t, 3, got.Last7Days.NewListings)

	// Suspensos em users.suspended (#50); denúncias abertas em reports.open (#51).
	raw := decodeBody[map[string]any](t, rec)
	assert.ElementsMatch(t, []string{"users", "listings", "reports", "neighborhoods_with_active_listings", "last_7_days",
		"pending", "activity_30_days", "top_neighborhoods"}, keys(raw))
	assert.Equal(t, map[string]any{"open": float64(0)}, raw["reports"])
	assert.ElementsMatch(t, []string{"total", "confirmed", "suspended", "confirmed_percent"}, keys(raw["users"].(map[string]any)))
	assert.Equal(t, 75.0, raw["users"].(map[string]any)["confirmed_percent"])
	assert.Equal(t, map[string]any{"open_reports": float64(0), "listings_with_open_reports": float64(0), "unconfirmed_accounts": float64(1)}, raw["pending"])
	assert.Len(t, raw["activity_30_days"], 30)
	top := raw["top_neighborhoods"].(map[string]any)
	assert.Len(t, top["items"], 1)
	assert.Equal(t, float64(0), top["others"])
	assert.Equal(t, "Parque Cecap", top["items"].([]any)[0].(map[string]any)["name"])
	assert.Equal(t, float64(2), top["items"].([]any)[0].(map[string]any)["active_listings"])
	assert.Equal(t, float64(0), raw["users"].(map[string]any)["suspended"])
}

func keys(m map[string]any) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	return out
}

// Usuário comum recebe 403 nas rotas novas; sem token, 401.
func TestAdminPanelRoutes_CommonUserForbidden(t *testing.T) {
	api := newTestAPI(t)
	user, _ := api.signUp(t, "maria@example.com")
	for _, path := range []string{"/admin/listings", "/admin/overview"} {
		rec := api.do(t, http.MethodGet, path, nil, user)
		assert.Equal(t, http.StatusForbidden, rec.Code, path)
		assert.JSONEq(t, `{"error":"acesso restrito a administradores"}`, rec.Body.String())
		assert.Equal(t, http.StatusUnauthorized, api.do(t, http.MethodGet, path, nil, "").Code, path)
	}
}
