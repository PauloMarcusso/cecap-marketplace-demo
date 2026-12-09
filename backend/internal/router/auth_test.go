package router_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuthRoutes_Register201(t *testing.T) {
	rec := newTestAPI(t).do(t, http.MethodPost, "/auth/register", validRegisterBody("m@example.com"), "")
	assert.Equal(t, http.StatusCreated, rec.Code)
	assert.NotEmpty(t, decodeBody[service.TokenPair](t, rec).RefreshToken)
}

// Clientes antigos ainda mandam condomínio, bloco e apartamento: os campos são ignorados.
func TestAuthRoutes_RegisterIgnoresRemovedFields(t *testing.T) {
	body := validRegisterBody("antigo@example.com")
	body["condominium_id"] = "00000000-0000-0000-0000-000000000000"
	body["block"] = "B"
	body["apartment"] = "12"
	rec := newTestAPI(t).do(t, http.MethodPost, "/auth/register", body, "")
	assert.Equal(t, http.StatusCreated, rec.Code)
}

func TestAuthRoutes_RegisterDuplicate409(t *testing.T) {
	api := newTestAPI(t)
	api.signUp(t, "dup@example.com")

	rec := api.do(t, http.MethodPost, "/auth/register", validRegisterBody("dup@example.com"), "")

	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, "e-mail já cadastrado", decodeBody[map[string]string](t, rec)["error"])
}

func TestAuthRoutes_RegisterInvalid400WithField(t *testing.T) {
	body := validRegisterBody("p@example.com")
	body["password"] = "123"

	rec := newTestAPI(t).do(t, http.MethodPost, "/auth/register", body, "")

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "password", decodeBody[map[string]string](t, rec)["field"])
}

// O formulário diz "Cecap" (validRegisterBody), mas o bairro vem só do ViaCEP: CEP geral
// liga à cidade toda e ViaCEP fora do ar recusa o cadastro.
func TestAuthRoutes_RegisterTrustsOnlyConfirmedNeighborhood(t *testing.T) {
	api := newTestAPI(t)

	_, id := api.signUpIn(t, "geral@example.com", cepGeneral)
	u, err := api.users.GetByID(context.Background(), id)
	require.NoError(t, err)
	require.NotNil(t, u.NeighborhoodID)
	var whole *domain.Neighborhood
	for _, h := range api.hoods.All() {
		if h.ID == *u.NeighborhoodID {
			whole = &h
		}
	}
	require.NotNil(t, whole)
	assert.Equal(t, domain.Neighborhood{ID: whole.ID, Name: "Guarulhos", City: "Guarulhos", State: "SP", Kind: domain.NeighborhoodCidade}, *whole)
	assert.Equal(t, "Guarulhos", u.Neighborhood, "grava a cidade toda, não o \"Cecap\" do formulário")

	body := validRegisterBody("fora-do-ar@example.com")
	body["cep"] = cepLookupDown
	rec := api.do(t, http.MethodPost, "/auth/register", body, "")
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Equal(t, "não foi possível confirmar o CEP agora; tente de novo em alguns minutos", decodeBody[map[string]string](t, rec)["error"])
}

func TestAuthRoutes_LoginWrongPassword401(t *testing.T) {
	api := newTestAPI(t)
	api.signUp(t, "l@example.com")

	rec := api.do(t, http.MethodPost, "/auth/login", map[string]string{"email": "l@example.com", "password": "errada123"}, "")

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAuthRoutes_Me(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "me@example.com")

	assert.Equal(t, http.StatusUnauthorized, api.do(t, http.MethodGet, "/me", nil, "").Code)

	rec := api.do(t, http.MethodGet, "/me", nil, token)
	require.Equal(t, http.StatusOK, rec.Code)
	body := decodeBody[map[string]any](t, rec)
	assert.Equal(t, "me@example.com", body["email"])
	assert.NotContains(t, body, "verification_status")
	assert.NotContains(t, body, "resident_tier")
	assert.NotContains(t, body, "password_hash")
}

// Qualquer bairro publica: com o e-mail confirmado, ninguém recebe recusa.
func TestAuthRoutes_MeHasNoPublishRefusalInAnyNeighborhood(t *testing.T) {
	api := newTestAPI(t)
	for i, cep := range []string{cepCecap, cepBarros, cepOther, cepGeneral} {
		token, _ := api.signUpIn(t, fmt.Sprintf("u%d@example.com", i), cep)

		body := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, token))

		assert.NotContains(t, body, "publish_refusal", cep)
	}
}

func TestAuthRoutes_MeRejectsRefreshToken(t *testing.T) {
	api := newTestAPI(t)
	rec := api.do(t, http.MethodPost, "/auth/register", validRegisterBody("rt@example.com"), "")
	tokens := decodeBody[service.TokenPair](t, rec)

	assert.Equal(t, http.StatusUnauthorized, api.do(t, http.MethodGet, "/me", nil, tokens.RefreshToken).Code)
}

func TestAuthRoutes_Refresh(t *testing.T) {
	api := newTestAPI(t)
	rec := api.do(t, http.MethodPost, "/auth/register", validRegisterBody("rf@example.com"), "")
	tokens := decodeBody[service.TokenPair](t, rec)

	rec = api.do(t, http.MethodPost, "/auth/refresh", map[string]string{"refresh_token": tokens.RefreshToken}, "")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.NotEmpty(t, decodeBody[service.TokenPair](t, rec).AccessToken)

	rec = api.do(t, http.MethodPost, "/auth/refresh", map[string]string{"refresh_token": "lixo"}, "")
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

// O /me traz o bairro ligado à conta; conta da cidade toda vem com o tipo "cidade".
func TestAuthRoutes_MeReturnsLinkedNeighborhood(t *testing.T) {
	api := newTestAPI(t)
	cases := map[string]struct{ cep, name, kind string }{
		"bairro": {cepBarros, "Vila Barros", "bairro"},
		"cidade": {cepGeneral, "Guarulhos", "cidade"},
	}
	for name, tc := range cases {
		token, _ := api.signUpIn(t, name+"@example.com", tc.cep)

		body := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, token))

		assert.NotEmpty(t, body["neighborhood_id"], name)
		assert.Equal(t, tc.name, body["neighborhood_name"], name)
		assert.Equal(t, tc.kind, body["neighborhood_kind"], name)
	}
}

// Conta sem bairro ligado: os três campos saem null (presentes, não omitidos).
func TestAuthRoutes_MeWithoutNeighborhoodHasNulls(t *testing.T) {
	api := newTestAPI(t)
	token, id := api.signUp(t, "sem@example.com")
	api.users.Edit(id, func(u *domain.User) { u.NeighborhoodID = nil })

	body := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, token))

	for _, f := range []string{"neighborhood_id", "neighborhood_name", "neighborhood_kind"} {
		require.Contains(t, body, f)
		assert.Nil(t, body[f], f)
	}
	assert.Equal(t, "Parque Cecap", body["neighborhood"], "o texto do endereço segue como estava")
}

func TestRegisterRoute_TermsAndAge(t *testing.T) {
	cases := map[string]struct {
		edit  func(map[string]any)
		field string
	}{
		"sem aceite":    {func(b map[string]any) { delete(b, "terms_version") }, "terms"},
		"versão antiga": {func(b map[string]any) { b["terms_version"] = "2020-01-01" }, "terms"},
		"sem idade":     {func(b map[string]any) { delete(b, "age_confirmed") }, "age"},
		"idade falsa":   {func(b map[string]any) { b["age_confirmed"] = false }, "age"},
	}
	for name, tc := range cases {
		body := validRegisterBody("termos@example.com")
		tc.edit(body)
		rec := newTestAPI(t).do(t, http.MethodPost, "/auth/register", body, "")
		assert.Equal(t, http.StatusBadRequest, rec.Code, name)
		assert.Equal(t, tc.field, decodeBody[map[string]string](t, rec)["field"], name)
	}
}
