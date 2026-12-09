package router_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/cecap-marketplace/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func deleteBody(email, password, confirmation string) map[string]string {
	return map[string]string{"email": email, "password": password, "confirmation": confirmation}
}

const deletePath = "/auth/delete-account"

// Critérios 1 e 6: 204 sem token; o login falha, o token de acesso antigo recebe 401 no
// /me (e vira visitante nas rotas públicas), o refresh é recusado e um e-mail confirma.
func TestDeleteAccountRoute_Success(t *testing.T) {
	api := newTestAPI(t)
	rec := api.do(t, http.MethodPost, "/auth/register", validRegisterBody("apagar@example.com"), "")
	require.Equal(t, http.StatusCreated, rec.Code)
	tokens := decodeBody[service.TokenPair](t, rec)

	rec = api.do(t, http.MethodPost, deletePath, deleteBody("apagar@example.com", "senha123", "APAGAR"), "")
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())

	assert.Equal(t, http.StatusUnauthorized, api.login(t, "apagar@example.com", "senha123"))
	rec = api.do(t, http.MethodGet, "/me", nil, tokens.AccessToken)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t, "não autenticado", decodeBody[map[string]string](t, rec)["error"])
	assert.Equal(t, http.StatusOK, api.do(t, http.MethodGet, "/listings", nil, tokens.AccessToken).Code, "rota pública trata como visitante")
	rec = api.do(t, http.MethodPost, "/auth/refresh", map[string]string{"refresh_token": tokens.RefreshToken}, "")
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	var kinds []string
	for _, m := range api.mailer.Sent {
		kinds = append(kinds, m.Kind)
	}
	assert.Contains(t, kinds, "account_deleted")
	assert.Equal(t, http.StatusCreated, api.do(t, http.MethodPost, "/auth/register", validRegisterBody("apagar@example.com"), "").Code,
		"o e-mail volta a cadastrar")
}

// Critério 2: confirmação errada é 400 no campo; senha errada e e-mail sem conta são o
// mesmo 401 do login. Nada é apagado.
func TestDeleteAccountRoute_Refusals(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "fica@example.com")

	rec := api.do(t, http.MethodPost, deletePath, deleteBody("fica@example.com", "senha123", "apagar"), "")
	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, map[string]string{"error": "Digite APAGAR para confirmar", "field": "confirmation"}, decodeBody[map[string]string](t, rec))

	wrong := api.do(t, http.MethodPost, deletePath, deleteBody("fica@example.com", "errada123", "APAGAR"), "")
	missing := api.do(t, http.MethodPost, deletePath, deleteBody("ninguem@example.com", "senha123", "APAGAR"), "")
	login := api.do(t, http.MethodPost, "/auth/login", map[string]string{"email": "ninguem@example.com", "password": "x"}, "")
	require.Equal(t, http.StatusUnauthorized, wrong.Code)
	assert.Equal(t, wrong.Body.String(), missing.Body.String(), "não revela se a conta existe")
	assert.Equal(t, login.Body.String(), missing.Body.String(), "mesma mensagem do login")

	assert.Equal(t, http.StatusOK, api.do(t, http.MethodGet, "/me", nil, token).Code)
}

// Critério 7: a conta suspensa, sem token, se apaga pela mesma rota.
func TestDeleteAccountRoute_SuspendedCanDelete(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	_, id := api.signUp(t, "susp@example.com")
	rec := api.do(t, http.MethodPost, suspendPath(id), map[string]string{"reason": "Golpe"}, admin)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusForbidden, api.login(t, "susp@example.com", "senha123"))

	rec = api.do(t, http.MethodPost, deletePath, deleteBody("susp@example.com", "senha123", "APAGAR"), "")
	assert.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
}

// Critério 5: o último admin recebe 409 com a mensagem; com outro admin, apaga.
func TestDeleteAccountRoute_LastAdmin(t *testing.T) {
	api := newTestAPI(t)
	api.signUpAdmin(t, "admin@example.com")

	rec := api.do(t, http.MethodPost, deletePath, deleteBody("admin@example.com", "senha123", "APAGAR"), "")
	require.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, "Não dá para apagar a conta do último admin. Promova outra conta antes.", decodeBody[map[string]string](t, rec)["error"])

	api.signUpAdmin(t, "admin2@example.com")
	assert.Equal(t, http.StatusNoContent,
		api.do(t, http.MethodPost, deletePath, deleteBody("admin@example.com", "senha123", "APAGAR"), "").Code)
}

// A senha errada conta no mesmo balde do login (5 em 15 min por e-mail); a confirmação
// errada não conta (a exclusão certa zera o balde, mas a conta já não existe para conferir). Cada pedido sai de um IP diferente, para só o
// limite por e-mail agir.
func TestDeleteAccountRoute_SharesLoginFailureLimit(t *testing.T) {
	api := newLimitedAPI(t)
	api.signUp(t, "limite@example.com")
	n := 0
	del := func(password, confirmation string) *httptest.ResponseRecorder {
		n++
		return api.doWith(t, http.MethodPost, deletePath, deleteBody("limite@example.com", password, confirmation), "", from(fmt.Sprintf("10.0.0.%d", n)))
	}

	for i := 0; i < 10; i++ { // confirmação errada devolve a vaga
		require.Equal(t, http.StatusBadRequest, del("errada", "x").Code)
	}
	for i := 0; i < 3; i++ {
		require.Equal(t, http.StatusUnauthorized, del("errada", "APAGAR").Code)
	}
	for i := 0; i < 2; i++ {
		n++
		rec := api.doWith(t, http.MethodPost, "/auth/login", map[string]string{"email": "limite@example.com", "password": "errada"}, "", from(fmt.Sprintf("10.0.0.%d", n)))
		assert.Equal(t, http.StatusUnauthorized, rec.Code, "o login soma no mesmo balde")
	}
	assertLimited(t, del("senha123", "APAGAR"), "900", limited15Min)
}

// O limite por IP é o do login (10 por minuto).
func TestDeleteAccountRoute_PerIPLimit(t *testing.T) {
	api := newLimitedAPI(t)
	for i := 0; i < 10; i++ {
		email := "x" + string(rune('a'+i)) + "@example.com"
		require.Equal(t, http.StatusUnauthorized, api.do(t, http.MethodPost, deletePath, deleteBody(email, "senha123", "APAGAR"), "").Code)
	}
	rec := api.do(t, http.MethodPost, deletePath, deleteBody("outro@example.com", "senha123", "APAGAR"), "")
	assertLimited(t, rec, "60", limitedMinute)
}
