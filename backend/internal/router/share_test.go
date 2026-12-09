package router_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const genericShareTitle = "Cecap Marketplace"

func shareMeta(prop, content string) string {
	return `<meta property="` + prop + `" content="` + content + `">`
}

func TestShare_AnuncioAtivoComFoto(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "dono@example.com")
	l := api.createListing(t, token, validListingBody())
	path := "/listings/" + l.ID.String()
	require.Equal(t, http.StatusOK, api.upload(t, path+"/photos", "photos", [][]byte{tinyPNG()}, token).Code)
	got := api.do(t, http.MethodGet, path, nil, "")
	require.Equal(t, http.StatusOK, got.Code)
	photo := decodeBody[map[string]any](t, got)["photos"].([]any)[0].(string)

	rec := api.do(t, http.MethodGet, "/s/"+l.ID.String(), nil, "")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "text/html")
	body := rec.Body.String()
	assert.Contains(t, body, shareMeta("og:title", "Sofá 3 lugares"))
	assert.Contains(t, body, shareMeta("og:description", "R$ 350,00 · Venda · Parque Cecap"))
	assert.Contains(t, body, shareMeta("og:image", photo))
	assert.Contains(t, body, shareMeta("og:url", testAppURL+"/s/"+l.ID.String()))
	assert.Contains(t, body, shareMeta("og:site_name", "Cecap Marketplace"))
	assert.Contains(t, body, `<meta name="twitter:card" content="summary_large_image">`)
	assert.Contains(t, body, `<meta http-equiv="refresh" content="0; url=`+testAppURL+`/listings/`+l.ID.String()+`">`)
	assert.Contains(t, body, `<a href="`+testAppURL+`/listings/`+l.ID.String()+`">`)
	assert.NotContains(t, body, "11977776666", "nunca o contato")
}

func TestShare_SemFotoUsaIconeDoApp(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "dono@example.com")
	l := api.createListing(t, token, validListingBody())
	body := api.do(t, http.MethodGet, "/s/"+l.ID.String(), nil, "").Body.String()
	assert.Contains(t, body, shareMeta("og:image", testAppURL+"/icon-512.png"))
}

func TestShare_PrevidaGenerica(t *testing.T) {
	api := newTestAPI(t)
	token, ownerID := api.signUp(t, "dono@example.com")
	admin := api.signUpAdmin(t, "admin@example.com")

	paused := api.createListing(t, token, validListingBody())
	require.Equal(t, http.StatusOK, api.do(t, http.MethodPatch, "/listings/"+paused.ID.String()+"/status", map[string]any{"status": "paused"}, token).Code)

	suspendedBody := validListingBody()
	suspendedBody["title"] = "Bicicleta do suspenso"
	susp := api.createListing(t, token, suspendedBody)
	require.Equal(t, http.StatusNoContent, api.do(t, http.MethodPost, suspendPath(ownerID), map[string]string{"reason": "Golpe"}, admin).Code)

	cases := map[string]string{
		"pausado":     paused.ID.String(),
		"suspenso":    susp.ID.String(),
		"inexistente": uuid.NewString(),
		"id inválido": "nao-e-uuid",
	}
	for name, id := range cases {
		t.Run(name, func(t *testing.T) {
			rec := api.do(t, http.MethodGet, "/s/"+id, nil, "")
			require.Equal(t, http.StatusOK, rec.Code)
			assert.Contains(t, rec.Header().Get("Content-Type"), "text/html")
			body := rec.Body.String()
			assert.Contains(t, body, shareMeta("og:title", genericShareTitle))
			assert.Contains(t, body, shareMeta("og:description", "Classificados do seu bairro: compre, venda e doe perto de você."))
			assert.Contains(t, body, shareMeta("og:image", testAppURL+"/icon-512.png"))
			assert.NotContains(t, body, "Sofá 3 lugares")
			assert.NotContains(t, body, "Bicicleta do suspenso")
			assert.NotContains(t, body, "11977776666")
		})
	}
	assert.Contains(t, api.do(t, http.MethodGet, "/s/"+paused.ID.String(), nil, "").Body.String(),
		`url=`+testAppURL+`/listings/`+paused.ID.String()+`"`)
}

func TestShare_TituloEscapado(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "dono@example.com")
	b := validListingBody()
	b["title"] = `Sofá <script>alert("x")</script> "novo"`
	l := api.createListing(t, token, b)
	body := api.do(t, http.MethodGet, "/s/"+l.ID.String(), nil, "").Body.String()
	assert.NotContains(t, body, "<script>")
	assert.NotContains(t, body, `alert("x")`)
	assert.Contains(t, body, "&lt;script&gt;")
	assert.Contains(t, body, "&#34;novo&#34;")
}

func TestShare_Preco(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "dono@example.com")

	g := validListingBody()
	g["category"], g["title"] = "giveaway", "Sofá velho"
	delete(g, "price")
	l := api.createListing(t, token, g)
	assert.Contains(t, api.do(t, http.MethodGet, "/s/"+l.ID.String(), nil, "").Body.String(),
		shareMeta("og:description", "Grátis · Desapego · Parque Cecap"))

	r := validListingBody()
	r["category"], r["title"], r["price"], r["period"] = "rent", "Sala para alugar", 800, "month"
	l = api.createListing(t, token, r)
	assert.Contains(t, api.do(t, http.MethodGet, "/s/"+l.ID.String(), nil, "").Body.String(),
		shareMeta("og:description", "R$ 800,00/mês · Aluguel · Parque Cecap"))
}

func TestShare_Imovel(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "dono@example.com")

	l := api.createListing(t, token, propertyListingBody())
	assert.Contains(t, api.do(t, http.MethodGet, "/s/"+l.ID.String(), nil, "").Body.String(),
		shareMeta("og:description", "R$ 1.800,00/mês · Imóveis · Aluguel · Casa · Parque Cecap"))

	sale := propertyListingBody()
	sale["title"], sale["purpose"], sale["property_type"] = "Terreno plano", "sale", "land"
	sale["price"] = 250000
	delete(sale, "period")
	l = api.createListing(t, token, sale)
	assert.Contains(t, api.do(t, http.MethodGet, "/s/"+l.ID.String(), nil, "").Body.String(),
		shareMeta("og:description", "R$ 250.000,00 · Imóveis · Venda · Terreno · Parque Cecap"))
}

func TestShare_BairroCidadeToda(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUpIn(t, "geral@example.com", cepGeneral)
	l := api.createListing(t, token, validListingBody())
	assert.Contains(t, api.do(t, http.MethodGet, "/s/"+l.ID.String(), nil, "").Body.String(),
		shareMeta("og:description", "R$ 350,00 · Venda · Guarulhos (cidade toda)"))
}

func TestShare_SemPrecoFicaSemPreco(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "dono@example.com")
	b := validListingBody()
	b["category"], b["title"] = "wanted", "Procuro bicicleta"
	delete(b, "price")
	l := api.createListing(t, token, b)
	assert.Contains(t, api.do(t, http.MethodGet, "/s/"+l.ID.String(), nil, "").Body.String(),
		shareMeta("og:description", "Procuro · Parque Cecap"))
}
