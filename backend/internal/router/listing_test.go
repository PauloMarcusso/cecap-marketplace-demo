package router_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListingRoutes_CreateRequiresAuth(t *testing.T) {
	rec := newTestAPI(t).do(t, http.MethodPost, "/listings", validListingBody(), "")
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestListingRoutes_CreateValidation400(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "v@example.com")
	body := validListingBody()
	delete(body, "price")

	rec := api.do(t, http.MethodPost, "/listings", body, token)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "price", decodeBody[map[string]string](t, rec)["field"])
}

func TestListingRoutes_FeedRedactsContact(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "c@example.com")
	api.createListing(t, token, validListingBody())

	anon := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/listings", nil, ""))
	item := anon["items"].([]any)[0].(map[string]any)
	assert.NotContains(t, item, "contact_phone")
	assert.Equal(t, "login_required", item["contact_hidden_reason"])
	assert.Equal(t, "Parque Cecap", item["neighborhood_name"])

	logged := decodeBody[service.ListingPage](t, api.do(t, http.MethodGet, "/listings", nil, token))
	assert.Nil(t, logged.Items[0].ContactPhone, "o feed nunca traz contato, nem logado")
	assert.Nil(t, logged.Items[0].ContactWhatsApp)
}

func TestListingRoutes_NewNeighborhoodCanPublish(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUpIn(t, "fora@example.com", cepOther)

	l := api.createListing(t, token, validListingBody())

	require.NotNil(t, l.NeighborhoodName)
	assert.Equal(t, "Vila Miriam", *l.NeighborhoodName)
}

func TestListingRoutes_VilaBarrosCanPublish(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUpIn(t, "sat@example.com", cepBarros)

	l := api.createListing(t, token, validListingBody())

	require.NotNil(t, l.NeighborhoodName)
	assert.Equal(t, "Vila Barros", *l.NeighborhoodName)
}

// "Só do meu bairro": vê quem mora no bairro do anúncio; outro bairro vê o motivo e o
// nome do bairro; visitante é convidado a entrar.
func TestListingRoutes_NeighborhoodOnlyContact(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUpIn(t, "dono@example.com", cepBarros)
	sameHood, _ := api.signUpIn(t, "vizinho@example.com", cepBarros)
	cecap, _ := api.signUp(t, "cecap@example.com")
	other, _ := api.signUpIn(t, "miriam@example.com", cepOther)
	body := validListingBody()
	body["contact_visibility"] = "neighborhood_only"
	l := api.createListing(t, owner, body)
	path := "/listings/" + l.ID.String()

	for name, tc := range map[string]struct{ token, reason string }{
		"anônimo":     {"", "login_required"},
		"Cecap":       {cecap, "neighborhood_only"},
		"Vila Miriam": {other, "neighborhood_only"},
	} {
		got := decodeBody[map[string]any](t, api.do(t, http.MethodGet, path, nil, tc.token))
		assert.NotContains(t, got, "contact_phone", name)
		assert.Equal(t, tc.reason, got["contact_hidden_reason"], name)
		assert.Equal(t, "Vila Barros", got["neighborhood_name"], name+": o app cita o bairro do anúncio")
		assert.Equal(t, "Sofá 3 lugares", got["title"], name+": o anúncio aparece inteiro")
	}

	for name, token := range map[string]string{"mesmo bairro": sameHood, "dono": owner} {
		got := decodeBody[map[string]any](t, api.do(t, http.MethodGet, path, nil, token))
		assert.Equal(t, "11977776666", got["contact_phone"], name)
		assert.NotContains(t, got, "contact_hidden_reason", name)
	}

	feed := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/listings", nil, cecap))
	assert.NotContains(t, feed["items"].([]any)[0], "contact_phone")
}

// "Todos": qualquer logado confirmado, de qualquer bairro; visitante não.
func TestListingRoutes_RegisteredContact(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	l := api.createListing(t, owner, validListingBody())
	path := "/listings/" + l.ID.String()

	for i, cep := range []string{cepCecap, cepBarros, cepOther, cepGeneral} {
		token, _ := api.signUpIn(t, fmt.Sprintf("u%d@example.com", i), cep)
		got := decodeBody[map[string]any](t, api.do(t, http.MethodGet, path, nil, token))
		assert.Equal(t, "11977776666", got["contact_phone"], cep)
	}
	anon := decodeBody[map[string]any](t, api.do(t, http.MethodGet, path, nil, ""))
	assert.NotContains(t, anon, "contact_phone")
	assert.Equal(t, "login_required", anon["contact_hidden_reason"])
}

// O tipo do bairro vai ao lado do nome no feed, no detalhe e em meus anúncios, para o
// app mostrar "Guarulhos (cidade toda)".
func TestListingRoutes_NeighborhoodKind(t *testing.T) {
	api := newTestAPI(t)
	for cep, want := range map[string][2]string{
		cepBarros:  {"Vila Barros", "bairro"},
		cepGeneral: {"Guarulhos", "cidade"},
	} {
		api := newTestAPI(t)
		token, _ := api.signUpIn(t, "k@example.com", cep)
		l := api.createListing(t, token, validListingBody())

		detail := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/listings/"+l.ID.String(), nil, ""))
		feed := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/listings", nil, ""))["items"].([]any)[0].(map[string]any)
		mine := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me/listings", nil, token))["items"].([]any)[0].(map[string]any)
		for name, item := range map[string]map[string]any{"detalhe": detail, "feed": feed, "meus anúncios": mine} {
			assert.Equal(t, want[0], item["neighborhood_name"], cep+" "+name)
			assert.Equal(t, want[1], item["neighborhood_kind"], cep+" "+name)
		}
	}

	_, id := api.signUp(t, "antigo@example.com")
	old := domain.Listing{
		ID: uuid.New(), UserID: id, Title: "Anúncio antigo", Category: domain.CategoryGiveaway,
		Photos: []string{}, ContactPhone: ptr("11977776666"), ContactVisibility: domain.ContactRegistered,
		Status: domain.ListingActive, ExpiresAt: time.Now().Add(24 * time.Hour), CreatedAt: time.Now(),
	}
	require.NoError(t, api.listings.Create(context.Background(), old))
	got := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/listings/"+old.ID.String(), nil, ""))
	assert.NotContains(t, got, "neighborhood_kind", "anúncio sem bairro não tem tipo")
	assert.NotContains(t, got, "neighborhood_name")
}

func TestListingRoutes_DefaultVisibilityIsRegistered(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "padrao@example.com")
	body := validListingBody()
	delete(body, "contact_visibility")

	l := api.createListing(t, token, body)

	assert.Equal(t, domain.ContactRegistered, l.ContactVisibility)
}

// Editar sem o campo mantém a visibilidade salva do anúncio.
func TestListingRoutes_EditWithoutVisibilityKeepsSaved(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "mantem@example.com")
	body := validListingBody()
	body["contact_visibility"] = "neighborhood_only"
	l := api.createListing(t, token, body)
	edit := validListingBody()
	delete(edit, "contact_visibility")

	rec := api.do(t, http.MethodPatch, "/listings/"+l.ID.String(), edit, token)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, domain.ContactNeighborhoodOnly, decodeBody[domain.Listing](t, rec).ContactVisibility)
}

func TestListingRoutes_UnknownVisibility400(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "antigo@example.com")
	for _, v := range []string{"public", "registered_only", "cecap_only", "amigos"} {
		body := validListingBody()
		body["contact_visibility"] = v

		rec := api.do(t, http.MethodPost, "/listings", body, token)

		assert.Equal(t, http.StatusBadRequest, rec.Code, v)
		assert.Equal(t, "contact_visibility", decodeBody[map[string]string](t, rec)["field"], v)
	}
}

// Conta antiga sem telefone nem WhatsApp: 403 com a recusa do item, a mesma do /me.
// Pausar, marcar como vendido e apagar continuam liberados.
func TestListingRoutes_MissingPhoneRefusesPublishing(t *testing.T) {
	api := newTestAPI(t)
	token, id := api.signUpIn(t, "semfone@example.com", cepOther)
	l := api.createListing(t, token, validListingBody())
	api.users.Edit(id, func(u *domain.User) { u.Phone, u.WhatsApp = "", "" })
	path := "/listings/" + l.ID.String()
	refused := func(rec *httptest.ResponseRecorder, what string) {
		t.Helper()
		assert.Equal(t, http.StatusForbidden, rec.Code, what)
		assert.Equal(t, service.PhoneToPublish, decodeBody[map[string]string](t, rec)["error"], what)
	}

	refused(api.do(t, http.MethodPost, "/listings", validListingBody(), token), "criar")
	refused(api.do(t, http.MethodPatch, path+"/renew", nil, token), "renovar")
	png := tinyPNG()
	refused(api.upload(t, path+"/photos", "photos", [][]byte{png}, token), "enviar fotos")
	me := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, token))
	assert.Equal(t, "Informe um telefone ou WhatsApp para anunciar", me["publish_refusal"])

	rec := api.do(t, http.MethodPatch, path+"/status", map[string]string{"status": "paused"}, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	refused(api.do(t, http.MethodPatch, path+"/status", map[string]string{"status": "active"}, token), "reativar")
	rec = api.do(t, http.MethodPatch, path+"/status", map[string]string{"status": "sold"}, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusNoContent, api.do(t, http.MethodDelete, path, nil, token).Code)
}

// Bairro que não existia no banco e CEP sem bairro (cidade toda): com o e-mail confirmado,
// cria, renova, reativa e envia fotos.
func TestListingRoutes_NewNeighborhoodAndWholeCityKeepListingAlive(t *testing.T) {
	api := newTestAPI(t)
	for i, cep := range []string{cepOther, cepGeneral} {
		token, _ := api.signUpIn(t, fmt.Sprintf("novo%d@example.com", i), cep)
		l := api.createListing(t, token, validListingBody())
		path := "/listings/" + l.ID.String()
		png := tinyPNG()

		assert.Equal(t, http.StatusOK, api.do(t, http.MethodPatch, path+"/renew", nil, token).Code, cep)
		assert.Equal(t, http.StatusOK, api.upload(t, path+"/photos", "photos", [][]byte{png}, token).Code, cep)
		assert.Equal(t, http.StatusOK, api.do(t, http.MethodPatch, path+"/status", map[string]string{"status": "paused"}, token).Code, cep)
		assert.Equal(t, http.StatusOK, api.do(t, http.MethodPatch, path+"/status", map[string]string{"status": "active"}, token).Code, cep)
	}
}

func TestListingRoutes_GetByID(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "g@example.com")
	l := api.createListing(t, token, validListingBody())

	assert.Equal(t, http.StatusOK, api.do(t, http.MethodGet, "/listings/"+l.ID.String(), nil, "").Code)
	assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodGet, "/listings/nao-e-uuid", nil, "").Code)
	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodGet, "/listings/00000000-0000-0000-0000-000000000000", nil, "").Code)
}

func TestListingRoutes_GetByIDRedactsRegisteredContactForAnonymous(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "gr@example.com")
	other, _ := api.signUp(t, "gr2@example.com")
	l := api.createListing(t, owner, validListingBody())
	path := "/listings/" + l.ID.String()

	anon := decodeBody[map[string]any](t, api.do(t, http.MethodGet, path, nil, ""))
	assert.NotContains(t, anon, "contact_phone")

	logged := decodeBody[map[string]any](t, api.do(t, http.MethodGet, path, nil, other))
	assert.Equal(t, "11977776666", logged["contact_phone"])
}

func TestListingRoutes_RenewByOtherUser403(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "o@example.com")
	intruder, _ := api.signUp(t, "i@example.com")
	l := api.createListing(t, owner, validListingBody())

	rec := api.do(t, http.MethodPatch, "/listings/"+l.ID.String()+"/renew", nil, intruder)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	rec = api.do(t, http.MethodPatch, "/listings/"+l.ID.String()+"/renew", nil, owner)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestListingRoutes_MineIncludesPausedAndDeleteWorks(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "mine@example.com")
	l := api.createListing(t, token, validListingBody())

	rec := api.do(t, http.MethodPatch, "/listings/"+l.ID.String()+"/status", map[string]string{"status": "paused"}, token)
	require.Equal(t, http.StatusOK, rec.Code)

	mine := decodeBody[service.ListingPage](t, api.do(t, http.MethodGet, "/me/listings", nil, token))
	require.Len(t, mine.Items, 1)
	assert.Equal(t, domain.ListingPaused, mine.Items[0].Status)
	assert.False(t, mine.HasMore)

	assert.Equal(t, http.StatusNoContent, api.do(t, http.MethodDelete, "/listings/"+l.ID.String(), nil, token).Code)
	assert.Empty(t, decodeBody[service.ListingPage](t, api.do(t, http.MethodGet, "/me/listings", nil, token)).Items)
}

func TestListingRoutes_MineIsPaginated(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "muitos@example.com")
	for i := 0; i < service.PageSize+1; i++ {
		api.createListing(t, token, validListingBody())
	}

	rec := api.do(t, http.MethodGet, "/me/listings", nil, token)
	assert.Contains(t, rec.Body.String(), fmt.Sprintf(`"page_size":%d`, service.PageSize))
	page1 := decodeBody[service.ListingPage](t, rec)
	assert.Len(t, page1.Items, service.PageSize)
	assert.True(t, page1.HasMore)

	page2 := decodeBody[service.ListingPage](t, api.do(t, http.MethodGet, "/me/listings?page=2", nil, token))
	assert.Len(t, page2.Items, 1)
	assert.False(t, page2.HasMore)
}

func TestListingRoutes_MineFiltersByStatus(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "filtro@example.com")
	active := api.createListing(t, token, validListingBody())
	paused := api.createListing(t, token, validListingBody())
	rec := api.do(t, http.MethodPatch, "/listings/"+paused.ID.String()+"/status", map[string]string{"status": "paused"}, token)
	require.Equal(t, http.StatusOK, rec.Code)
	other, _ := api.signUp(t, "outro-filtro@example.com")
	api.createListing(t, other, validListingBody()) // ativo, de outra pessoa

	got := decodeBody[service.ListingPage](t, api.do(t, http.MethodGet, "/me/listings?status=paused", nil, token))
	require.Len(t, got.Items, 1)
	assert.Equal(t, paused.ID, got.Items[0].ID)

	got = decodeBody[service.ListingPage](t, api.do(t, http.MethodGet, "/me/listings?status=active", nil, token))
	require.Len(t, got.Items, 1, "o filtro nunca mostra anúncio de outra pessoa")
	assert.Equal(t, active.ID, got.Items[0].ID)

	assert.Empty(t, decodeBody[service.ListingPage](t, api.do(t, http.MethodGet, "/me/listings?status=sold", nil, token)).Items)
	assert.Len(t, decodeBody[service.ListingPage](t, api.do(t, http.MethodGet, "/me/listings", nil, token)).Items, 2)

	rec = api.do(t, http.MethodGet, "/me/listings?status=reativado", nil, token)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.JSONEq(t, `{"error":"situação inválida","field":"status"}`, rec.Body.String())
}

func TestListingRoutes_UploadPhotos(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "foto@example.com")
	l := api.createListing(t, token, validListingBody())
	png := tinyPNG()

	rec := api.upload(t, "/listings/"+l.ID.String()+"/photos", "photos", [][]byte{png, png}, token)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Len(t, decodeBody[domain.Listing](t, rec).Photos, 2)

	rec = api.upload(t, "/listings/"+l.ID.String()+"/photos", "photos", [][]byte{[]byte("texto")}, token)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func rentListingBody() map[string]any {
	return map[string]any{
		"title": "Casa na praia", "category": "rent", "price": 800, "period": "month",
		"contact_phone": "11977776666", "contact_visibility": "registered",
	}
}

// Aluguel: criado com preço e período, devolvido no detalhe, na edição e no feed filtrado.
func TestListingRoutes_Rent(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "aluga@example.com")
	api.createListing(t, token, validListingBody())
	l := api.createListing(t, token, rentListingBody())
	require.NotNil(t, l.Period)
	assert.Equal(t, domain.PeriodMonth, *l.Period)

	edit := rentListingBody()
	edit["title"] = "Casa na praia com piscina"
	rec := api.do(t, http.MethodPatch, "/listings/"+l.ID.String(), edit, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "month", decodeBody[map[string]any](t, rec)["period"], "editar mantém o período")

	feed := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/listings?category=rent", nil, ""))
	items := feed["items"].([]any)
	require.Len(t, items, 1, "só o aluguel")
	item := items[0].(map[string]any)
	assert.Equal(t, "rent", item["category"])
	assert.Equal(t, 800.0, item["price"])
	assert.Equal(t, "month", item["period"])

	sale := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/listings?category=sale", nil, ""))
	saleItem := sale["items"].([]any)[0].(map[string]any)
	assert.NotContains(t, saleItem, "period", "venda não traz período")
}

func TestListingRoutes_RentValidation400(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "aluga400@example.com")
	cases := map[string]struct {
		mutate func(map[string]any)
		field  string
	}{
		"sem preço":       {func(b map[string]any) { delete(b, "price") }, "price"},
		"sem período":     {func(b map[string]any) { delete(b, "period") }, "period"},
		"período por ano": {func(b map[string]any) { b["period"] = "year" }, "period"},
	}
	for name, tc := range cases {
		body := rentListingBody()
		tc.mutate(body)

		rec := api.do(t, http.MethodPost, "/listings", body, token)

		assert.Equal(t, http.StatusBadRequest, rec.Code, name)
		assert.Equal(t, tc.field, decodeBody[map[string]string](t, rec)["field"], name)
	}
}

func TestListingRoutes_RentRequiresCompleteProfile(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUpUnconfirmed(t, "aluga403@example.com")

	rec := api.do(t, http.MethodPost, "/listings", rentListingBody(), token)

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, service.ConfirmEmailToPublish, decodeBody[map[string]string](t, rec)["error"])
}

func propertyListingBody() map[string]any {
	return map[string]any{
		"title": "Casa com quintal", "category": "property", "purpose": "rent", "property_type": "house",
		"price": 1800, "period": "month", "contact_phone": "11977776666", "contact_visibility": "registered",
	}
}

func TestListingRoutes_Property(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "imovel@example.com")
	api.createListing(t, token, validListingBody())
	l := api.createListing(t, token, propertyListingBody())
	sale := propertyListingBody()
	sale["title"], sale["purpose"], sale["property_type"] = "Terreno plano", "sale", "land"
	delete(sale, "period")
	api.createListing(t, token, sale)

	edit := propertyListingBody()
	edit["property_type"] = "apartment"
	rec := api.do(t, http.MethodPatch, "/listings/"+l.ID.String(), edit, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := decodeBody[map[string]any](t, rec)
	assert.Equal(t, "apartment", got["property_type"])
	assert.Equal(t, "rent", got["purpose"])

	count := func(query string) int {
		rec := api.do(t, http.MethodGet, "/listings"+query, nil, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return len(decodeBody[map[string]any](t, rec)["items"].([]any))
	}
	assert.Equal(t, 2, count("?category=property"))
	assert.Equal(t, 1, count("?category=property&purpose=rent"))
	assert.Equal(t, 1, count("?category=property&property_type=land"))
	assert.Equal(t, 0, count("?category=property&purpose=rent&property_type=land"))
	assert.Equal(t, 1, count("?category=property&q=terreno"))
	assert.Equal(t, 1, count("?category=sale"), "Venda não traz imóveis")
	assert.Equal(t, 0, count("?category=rent"), "Aluguel não traz imóveis")

	for _, q := range []string{"?purpose=troca", "?property_type=castelo"} {
		rec := api.do(t, http.MethodGet, "/listings"+q, nil, "")
		assert.Equal(t, http.StatusBadRequest, rec.Code, q)
		assert.Equal(t, q[1:strings.Index(q, "=")], decodeBody[map[string]string](t, rec)["field"], q)
	}
}

func TestListingRoutes_PropertyValidation400(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "imovel400@example.com")
	cases := map[string]struct {
		mutate func(map[string]any)
		field  string
	}{
		"sem finalidade":      {func(b map[string]any) { delete(b, "purpose") }, "purpose"},
		"finalidade inválida": {func(b map[string]any) { b["purpose"] = "troca" }, "purpose"},
		"sem tipo":            {func(b map[string]any) { delete(b, "property_type") }, "property_type"},
		"tipo inválido":       {func(b map[string]any) { b["property_type"] = "castelo" }, "property_type"},
		"sem preço":           {func(b map[string]any) { delete(b, "price") }, "price"},
		"aluguel sem período": {func(b map[string]any) { delete(b, "period") }, "period"},
	}
	for name, tc := range cases {
		body := propertyListingBody()
		tc.mutate(body)

		rec := api.do(t, http.MethodPost, "/listings", body, token)

		assert.Equal(t, http.StatusBadRequest, rec.Code, name)
		assert.Equal(t, tc.field, decodeBody[map[string]string](t, rec)["field"], name)
	}
}
