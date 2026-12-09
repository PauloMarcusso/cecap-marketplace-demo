package router_test

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func emailBody(newEmail, password string) map[string]string {
	return map[string]string{"new_email": newEmail, "current_password": password}
}

// changeMails devolve o token do último link de troca e quantos e-mails de cada tipo saíram.
func (a *testAPI) changeMails(t *testing.T) (token string, links, notices int) {
	t.Helper()
	for _, s := range a.mailer.Sent {
		switch s.Kind {
		case "email_change":
			links++
			u, err := url.Parse(s.Detail)
			require.NoError(t, err)
			token = u.Query().Get("token")
		case "email_change_notice":
			notices++
		}
	}
	return token, links, notices
}

// freshToken entra de novo (o relógio andou além dos 15 min do access token).
func (a *testAPI) freshToken(t *testing.T, email string) string {
	t.Helper()
	rec := a.do(t, http.MethodPost, "/auth/login", map[string]string{"email": email, "password": "senha123"}, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return decodeBody[map[string]any](t, rec)["access_token"].(string)
}

// Critérios 7 e 8 pela API: o pedido manda link ao novo e aviso ao antigo; o login segue
// com o antigo; confirmar troca o e-mail (já confirmado), uma vez só.
func TestEmailChangeRoute_RequestThenConfirm(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUpUnconfirmed(t, "velho@example.com")

	assert.Equal(t, http.StatusUnauthorized, api.do(t, http.MethodPost, "/me/email", emailBody("novo@example.com", "senha123"), "").Code)

	rec := api.do(t, http.MethodPost, "/me/email", emailBody(" Novo@Example.com", "senha123"), token)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	link, links, notices := api.changeMails(t)
	assert.Equal(t, 1, links)
	assert.Equal(t, 1, notices)
	assert.Equal(t, http.StatusOK, api.login(t, "velho@example.com", "senha123"))
	assert.Equal(t, http.StatusUnauthorized, api.login(t, "novo@example.com", "senha123"))

	rec = api.do(t, http.MethodPost, "/auth/confirm-email-change", map[string]string{"token": link}, "")
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusOK, api.login(t, "novo@example.com", "senha123"))
	assert.Equal(t, http.StatusUnauthorized, api.login(t, "velho@example.com", "senha123"))
	me := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, token))
	assert.Equal(t, "novo@example.com", me["email"])
	assert.Equal(t, true, me["email_confirmed"])

	rec = api.do(t, http.MethodPost, "/auth/confirm-email-change", map[string]string{"token": link}, "")
	assert.Equal(t, http.StatusBadRequest, rec.Code, "uso único")
	assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodPost, "/auth/confirm-email-change", map[string]string{}, "").Code)
	assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodPost, "/auth/confirm-email-change", map[string]string{"token": "lixo"}, "").Code)
}

// Critério 8: e-mail em uso (conta existente) 409 ao pedir; novo pedido invalida o
// anterior; e-mail tomado entre o pedido e a confirmação 409 ao confirmar.
func TestEmailChangeRoute_Refusals(t *testing.T) {
	api := newTestAPI(t)
	api.now = time.Now().Truncate(time.Second)
	api.auth.Now = func() time.Time { return api.now }
	token, _ := api.signUp(t, "velho@example.com")
	api.signUp(t, "outra@example.com")

	rec := api.do(t, http.MethodPost, "/me/email", emailBody("sem-arroba", "senha123"), token)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "email", decodeBody[map[string]string](t, rec)["field"])
	rec = api.do(t, http.MethodPost, "/me/email", emailBody("VELHO@example.com", "senha123"), token)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "email", decodeBody[map[string]string](t, rec)["field"])
	rec = api.do(t, http.MethodPost, "/me/email", emailBody("novo@example.com", "errada123"), token)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "current_password", decodeBody[map[string]string](t, rec)["field"])
	rec = api.do(t, http.MethodPost, "/me/email", emailBody("outra@example.com", "senha123"), token)
	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, "email", decodeBody[map[string]string](t, rec)["field"])
	assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodPost, "/me/email", map[string]string{}, token).Code)
	_, links, notices := api.changeMails(t)
	assert.Zero(t, links+notices, "nada enviado nas recusas")

	require.Equal(t, http.StatusNoContent, api.do(t, http.MethodPost, "/me/email", emailBody("a@example.com", "senha123"), token).Code)
	first, _, _ := api.changeMails(t)
	rec = api.do(t, http.MethodPost, "/me/email", emailBody("b@example.com", "senha123"), token)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code, "intervalo de 1 minuto")
	assert.Equal(t, "60", rec.Header().Get("Retry-After"))

	api.tick(2 * time.Minute)
	require.Equal(t, http.StatusNoContent, api.do(t, http.MethodPost, "/me/email", emailBody("b@example.com", "senha123"), token).Code)
	assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodPost, "/auth/confirm-email-change", map[string]string{"token": first}, "").Code, "pedido anterior invalidado")

	second, _, _ := api.changeMails(t)
	api.signUp(t, "b@example.com")
	rec = api.do(t, http.MethodPost, "/auth/confirm-email-change", map[string]string{"token": second}, "")
	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, "email", decodeBody[map[string]string](t, rec)["field"])
	assert.Equal(t, http.StatusOK, api.login(t, "velho@example.com", "senha123"))
}

// A senha errada do pedido conta no mesmo balde de falhas de senha do login (5 em 15 min por
// e-mail); as outras recusas devolvem a vaga e o pedido feito zera.
func TestEmailChangeRoute_WrongPasswordSharesLoginBucket(t *testing.T) {
	api := newLimitedAPI(t)
	token, _ := api.signUp(t, "velho@example.com")

	for i := 0; i < 4; i++ {
		assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodPost, "/me/email", emailBody("novo@example.com", "errada123"), token).Code)
	}
	for i := 0; i < 5; i++ { // recusas que não são palpite de senha não contam
		assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodPost, "/me/email", emailBody("sem-arroba", "senha123"), token).Code)
	}
	assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodPost, "/me/email", emailBody("novo@example.com", "errada123"), token).Code, "5ª falha")
	assertLimited(t, api.do(t, http.MethodPost, "/me/email", emailBody("novo@example.com", "senha123"), token), "900", limited15Min)
	assert.Equal(t, http.StatusTooManyRequests, api.do(t, http.MethodPost, "/auth/login",
		map[string]string{"email": "velho@example.com", "password": "senha123"}, "").Code, "o login divide o balde")

	api.tick(16 * time.Minute)
	token = api.freshToken(t, "velho@example.com") // o access token dura 15 min
	assert.Equal(t, http.StatusNoContent, api.do(t, http.MethodPost, "/me/email", emailBody("novo@example.com", "senha123"), token).Code)
}

// Cota de envio por conta: 3 pedidos feitos por hora; recusa não gasta.
func TestEmailChangeRoute_QuotaPerAccount(t *testing.T) {
	api := newLimitedAPI(t)
	token, _ := api.signUp(t, "velho@example.com")

	for i, e := range []string{"a@example.com", "b@example.com", "c@example.com"} {
		require.Equal(t, http.StatusNoContent, api.do(t, http.MethodPost, "/me/email", emailBody(e, "senha123"), token).Code, "pedido %d", i+1)
		api.tick(2 * time.Minute)
	}
	rec := api.do(t, http.MethodPost, "/me/email", emailBody("d@example.com", "senha123"), token)
	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	_, links, _ := api.changeMails(t)
	assert.Equal(t, 3, links, "o pedido recusado não manda e-mail")

	api.tick(time.Hour)
	token = api.freshToken(t, "velho@example.com")
	assert.Equal(t, http.StatusNoContent, api.do(t, http.MethodPost, "/me/email", emailBody("d@example.com", "senha123"), token).Code)
}
