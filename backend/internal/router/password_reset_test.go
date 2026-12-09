package router_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const resetRequested = "Se este e-mail estiver cadastrado, você vai receber um link para redefinir a senha."

// resetEmailCount conta os e-mails de redefinição de senha enviados.
func (a *testAPI) resetEmailCount() int {
	n := 0
	for _, s := range a.mailer.Sent {
		if s.Kind == "password_reset" {
			n++
		}
	}
	return n
}

// lastResetToken é o token do último e-mail de redefinição enviado.
func (a *testAPI) lastResetToken(t *testing.T) string {
	t.Helper()
	for i := len(a.mailer.Sent) - 1; i >= 0; i-- {
		if s := a.mailer.Sent[i]; s.Kind == "password_reset" {
			u, err := url.Parse(s.Detail)
			require.NoError(t, err)
			return u.Query().Get("token")
		}
	}
	t.Fatal("nenhum e-mail de redefinição enviado")
	return ""
}

func (a *testAPI) forgot(t *testing.T, email string) {
	t.Helper()
	rec := a.do(t, http.MethodPost, "/auth/forgot-password", map[string]string{"email": email}, "")
	require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
	assert.Equal(t, resetRequested, decodeBody[map[string]string](t, rec)["message"])
}

func (a *testAPI) login(t *testing.T, email, password string) int {
	t.Helper()
	return a.do(t, http.MethodPost, "/auth/login", map[string]string{"email": email, "password": password}, "").Code
}

func TestPasswordReset_ForgotSameAnswerForUnknownEmail(t *testing.T) {
	api := newTestAPI(t)
	api.signUp(t, "tem@example.com")

	api.forgot(t, "tem@example.com")
	assert.Equal(t, 1, api.resetEmailCount())
	sent := api.mailer.Sent[len(api.mailer.Sent)-1]
	assert.Equal(t, "tem@example.com", sent.To)
	assert.True(t, strings.HasPrefix(sent.Detail, testAppURL+"/reset-password?token="), sent.Detail)

	api.forgot(t, "naotem@example.com")
	assert.Equal(t, 1, api.resetEmailCount(), "e-mail sem conta não recebe nada")

	api.forgot(t, "tem@example.com") // dentro de 1 minuto: mesma resposta, sem e-mail
	assert.Equal(t, 1, api.resetEmailCount())

	rec := api.do(t, http.MethodPost, "/auth/forgot-password", map[string]string{"email": "lixo"}, "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "email", decodeBody[map[string]string](t, rec)["field"])
}

func TestPasswordReset_ChangesPasswordAndRefusesOldRefresh(t *testing.T) {
	api := newTestAPI(t)
	start := time.Now()
	api.auth.Now = func() time.Time { return start }
	rec := api.do(t, http.MethodPost, "/auth/register", validRegisterBody("troca@example.com"), "")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	old := decodeBody[service.TokenPair](t, rec)

	later := start.Add(2 * time.Second)
	api.auth.Now = func() time.Time { return later }
	api.forgot(t, "troca@example.com")
	link := api.lastResetToken(t)

	rec = api.do(t, http.MethodPost, "/auth/reset-password", map[string]string{"token": link, "password": "curta"}, "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "password", decodeBody[map[string]string](t, rec)["field"])

	rec = api.do(t, http.MethodPost, "/auth/reset-password", map[string]string{"token": link, "password": "novasenha1"}, "")
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())

	assert.Equal(t, http.StatusUnauthorized, api.login(t, "troca@example.com", "senha123"), "senha antiga")
	rec = api.do(t, http.MethodPost, "/auth/login", map[string]string{"email": "troca@example.com", "password": "novasenha1"}, "")
	require.Equal(t, http.StatusOK, rec.Code, "senha nova")
	fresh := decodeBody[service.TokenPair](t, rec)

	rec = api.do(t, http.MethodPost, "/auth/refresh", map[string]string{"refresh_token": old.RefreshToken}, "")
	assert.Equal(t, http.StatusUnauthorized, rec.Code, "refresh token emitido antes da troca")
	rec = api.do(t, http.MethodPost, "/auth/refresh", map[string]string{"refresh_token": fresh.RefreshToken}, "")
	assert.Equal(t, http.StatusOK, rec.Code)

	rec = api.do(t, http.MethodPost, "/auth/reset-password", map[string]string{"token": link, "password": "outrasenha1"}, "")
	assert.Equal(t, http.StatusBadRequest, rec.Code, "link usado")
	assert.Equal(t, "link de redefinição de senha inválido, expirado ou já usado; peça um novo",
		decodeBody[map[string]string](t, rec)["error"])
}

func TestPasswordReset_InvalidExpiredAndReplacedLinks400(t *testing.T) {
	api := newTestAPI(t)
	api.signUp(t, "link@example.com")
	start := time.Now()
	api.auth.Now = func() time.Time { return start }
	api.forgot(t, "link@example.com")
	first := api.lastResetToken(t)

	reset := func(token string) int {
		return api.do(t, http.MethodPost, "/auth/reset-password", map[string]string{"token": token, "password": "novasenha1"}, "").Code
	}
	assert.Equal(t, http.StatusBadRequest, reset("lixo"))
	assert.Equal(t, http.StatusBadRequest, reset(""))

	next := start.Add(time.Minute)
	api.auth.Now = func() time.Time { return next }
	api.forgot(t, "link@example.com")
	require.Equal(t, 2, api.resetEmailCount())
	second := api.lastResetToken(t)
	assert.Equal(t, http.StatusBadRequest, reset(first), "o pedido novo invalida o anterior")

	expired := next.Add(time.Hour + time.Second)
	api.auth.Now = func() time.Time { return expired }
	assert.Equal(t, http.StatusBadRequest, reset(second), "vencido")
	assert.Equal(t, http.StatusOK, api.login(t, "link@example.com", "senha123"), "a senha não mudou")
}
