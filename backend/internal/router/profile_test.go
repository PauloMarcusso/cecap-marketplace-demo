package router_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validProfileBody() map[string]any {
	return map[string]any{
		"name": "Maria Souza", "phone": "(11) 97777-0000", "whatsapp": "11 96666-0000", "complement": "Bloco 3",
	}
}

// Critério 3: editar nome, telefone, WhatsApp e complemento salva, e a resposta e o /me
// trazem os valores novos.
func TestProfileRoutes_UpdateShowsInMe(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "perfil@example.com")

	assert.Equal(t, http.StatusUnauthorized, api.do(t, http.MethodPatch, "/me", validProfileBody(), "").Code)

	rec := api.do(t, http.MethodPatch, "/me", validProfileBody(), token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	resp := decodeBody[map[string]any](t, rec)
	me := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, token))
	assert.Equal(t, me, resp, "a resposta é o corpo do GET /me")

	assert.Equal(t, "Maria Souza", me["name"])
	assert.Equal(t, "11977770000", me["phone"])
	assert.Equal(t, "11966660000", me["whatsapp"])
	assert.Equal(t, "Bloco 3", me["complement"])
	assert.Equal(t, true, me["email_confirmed"])
	assert.NotContains(t, me, "publish_refusal")
	assert.NotContains(t, me, "password_hash")
}

// Critério 5: campos fora dos quatro editáveis são ignorados, mesmo que o navegador os mande.
func TestProfileRoutes_UpdateIgnoresOtherFields(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "fixo@example.com")
	before := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, token))

	body := validProfileBody()
	for k, v := range map[string]any{
		"email": "outro@example.com", "cep": cepBarros, "street": "Rua X", "number": "99",
		"neighborhood": "Vila Barros", "neighborhood_id": uuid.NewString(), "neighborhood_name": "Vila Barros",
		"neighborhood_kind": "cidade", "city": "São Paulo", "state": "RJ", "is_admin": true,
		"password": "outrasenha1", "id": uuid.NewString(), "created_at": "2020-01-01T00:00:00Z",
	} {
		body[k] = v
	}
	rec := api.do(t, http.MethodPatch, "/me", body, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	after := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, token))
	for _, f := range []string{
		"id", "email", "cep", "street", "number", "neighborhood", "city", "state",
		"neighborhood_id", "neighborhood_name", "neighborhood_kind", "is_admin", "created_at",
	} {
		assert.Equal(t, before[f], after[f], f)
	}
	assert.Equal(t, "Maria Souza", after["name"], "os campos editáveis mudam")
	assert.Equal(t, http.StatusOK, api.login(t, "fixo@example.com", "senha123"), "a senha não muda por essa rota")
	assert.Equal(t, http.StatusUnauthorized, api.login(t, "outro@example.com", "senha123"), "o e-mail não muda")
}

// Critério 4: nome vazio → 400 name; telefone e WhatsApp vazios juntos → 400 phone; um dos
// dois basta.
// PATCH parcial: só os campos enviados mudam; os ausentes ficam como estavam.
func TestProfileRoutes_PartialUpdateKeepsMissingFields(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "parcial@example.com")
	require.Equal(t, http.StatusOK, api.do(t, http.MethodPatch, "/me", validProfileBody(), token).Code)

	rec := api.do(t, http.MethodPatch, "/me", map[string]any{"name": "Maria Lima"}, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	me := decodeBody[map[string]any](t, rec)
	assert.Equal(t, "Maria Lima", me["name"])
	assert.Equal(t, "11977770000", me["phone"])
	assert.Equal(t, "11966660000", me["whatsapp"])
	assert.Equal(t, "Bloco 3", me["complement"])
}

func TestProfileRoutes_UpdateValidation(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "valida@example.com")

	cases := map[string]struct {
		edit  func(map[string]any)
		field string
	}{
		"nome vazio":         {func(b map[string]any) { b["name"] = "   " }, "name"},
		"sem telefone e zap": {func(b map[string]any) { b["phone"], b["whatsapp"] = "", " " }, "phone"},
		"sem dígitos":        {func(b map[string]any) { b["phone"], b["whatsapp"] = "abc", "-" }, "phone"},
	}
	for name, tc := range cases {
		body := validProfileBody()
		tc.edit(body)
		rec := api.do(t, http.MethodPatch, "/me", body, token)
		require.Equal(t, http.StatusBadRequest, rec.Code, name)
		assert.Equal(t, tc.field, decodeBody[map[string]string](t, rec)["field"], name)
	}
	me := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, token))
	assert.Equal(t, "Maria", me["name"], "nenhuma recusa gravou nada")

	body := validProfileBody()
	body["phone"] = ""
	rec := api.do(t, http.MethodPatch, "/me", body, token)
	require.Equal(t, http.StatusOK, rec.Code, "só o WhatsApp basta: %s", rec.Body.String())
	me = decodeBody[map[string]any](t, rec)
	assert.Equal(t, "", me["phone"])
	assert.Equal(t, "11966660000", me["whatsapp"])
	assert.NotContains(t, me, "publish_refusal", "com WhatsApp o cadastro segue completo")

	assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodPatch, "/me", "não é objeto", token).Code)
}

func (a *testAPI) changePassword(t *testing.T, token, current, password string) (int, map[string]string) {
	t.Helper()
	rec := a.do(t, http.MethodPost, "/me/password",
		map[string]string{"current_password": current, "password": password}, token)
	return rec.Code, decodeBody[map[string]string](t, rec)
}

// Critério 6: senha atual errada → 400 em current_password; senha nova curta → 400 em
// password com a mensagem da redefinição.
func TestProfileRoutes_ChangePasswordRefusals(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "recusa@example.com")

	code, _ := api.changePassword(t, "", "senha123", "novasenha1")
	assert.Equal(t, http.StatusUnauthorized, code)

	code, body := api.changePassword(t, token, "errada99", "novasenha1")
	assert.Equal(t, http.StatusBadRequest, code)
	assert.Equal(t, "current_password", body["field"])
	assert.Equal(t, "senha atual incorreta", body["error"])

	code, body = api.changePassword(t, token, "senha123", "curta")
	assert.Equal(t, http.StatusBadRequest, code)
	assert.Equal(t, "password", body["field"])
	assert.Equal(t, "a senha precisa ter ao menos 8 caracteres", body["error"])

	assert.Equal(t, http.StatusOK, api.login(t, "recusa@example.com", "senha123"), "a senha não mudou")
}

// Critério 7: depois da troca, o refresh token de outra sessão é recusado e a sessão atual
// continua com os tokens novos; a senha nova entra e a antiga não.
func TestProfileRoutes_ChangePasswordEndsOtherSessions(t *testing.T) {
	api := newTestAPI(t)
	start := time.Now()
	api.auth.Now = func() time.Time { return start }
	rec := api.do(t, http.MethodPost, "/auth/register", validRegisterBody("troca@example.com"), "")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	other := decodeBody[service.TokenPair](t, rec) // a outra sessão (ex.: outro aparelho)
	rec = api.do(t, http.MethodPost, "/auth/login", map[string]string{"email": "troca@example.com", "password": "senha123"}, "")
	require.Equal(t, http.StatusOK, rec.Code)
	current := decodeBody[service.TokenPair](t, rec)

	later := start.Add(2 * time.Second)
	api.auth.Now = func() time.Time { return later }
	rec = api.do(t, http.MethodPost, "/me/password",
		map[string]string{"current_password": "senha123", "password": "novasenha1"}, current.AccessToken)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	fresh := decodeBody[service.TokenPair](t, rec)
	require.NotEmpty(t, fresh.AccessToken)
	require.NotEmpty(t, fresh.RefreshToken)

	rec = api.do(t, http.MethodPost, "/auth/refresh", map[string]string{"refresh_token": other.RefreshToken}, "")
	assert.Equal(t, http.StatusUnauthorized, rec.Code, "refresh da outra sessão")
	rec = api.do(t, http.MethodPost, "/auth/refresh", map[string]string{"refresh_token": current.RefreshToken}, "")
	assert.Equal(t, http.StatusUnauthorized, rec.Code, "o refresh antigo da própria sessão também sai")

	assert.Equal(t, http.StatusOK, api.do(t, http.MethodGet, "/me", nil, fresh.AccessToken).Code, "access novo")
	rec = api.do(t, http.MethodPost, "/auth/refresh", map[string]string{"refresh_token": fresh.RefreshToken}, "")
	assert.Equal(t, http.StatusOK, rec.Code, "refresh novo")

	assert.Equal(t, http.StatusUnauthorized, api.login(t, "troca@example.com", "senha123"), "senha antiga")
	assert.Equal(t, http.StatusOK, api.login(t, "troca@example.com", "novasenha1"), "senha nova")
}

// Falhas da senha atual contam no mesmo contador das falhas de login da conta (por e-mail):
// juntas, as duas rotas dão 5 tentativas em 15 min, e a 6ª recebe 429 nas duas, mesmo com a
// senha certa. Recusa da senha nova não conta; a troca certa zera a contagem.
func TestRateLimit_ChangePasswordSharesLoginFailures(t *testing.T) {
	api := newLimitedAPI(t)
	token, _ := api.signUp(t, "limite@example.com")
	otherToken, _ := api.signUp(t, "vizinha@example.com")
	change := func(tok, current, password string, ip int) int {
		return api.doWith(t, http.MethodPost, "/me/password",
			map[string]string{"current_password": current, "password": password}, tok,
			from(fmt.Sprintf("203.0.113.%d", ip))).Code
	}
	login := func(email, password string, ip int) int {
		return api.doWith(t, http.MethodPost, "/auth/login",
			map[string]string{"email": email, "password": password}, "", from(fmt.Sprintf("198.51.100.%d", ip))).Code
	}

	for i := 0; i < 3; i++ {
		require.Equal(t, http.StatusBadRequest, change(token, "errada99", "novasenha1", i), "falha %d", i+1)
	}
	require.Equal(t, http.StatusUnauthorized, login("limite@example.com", "errada99", 1), "4ª falha, pelo login")
	for i := 0; i < 3; i++ {
		require.Equal(t, http.StatusBadRequest, change(token, "senha123", "curta", 50), "senha nova curta não conta")
	}
	require.Equal(t, http.StatusOK, change(token, "senha123", "novasenha1", 60), "a 5ª tentativa, certa, zera")

	api.tick(time.Minute)
	for i := 0; i < 4; i++ {
		require.Equal(t, http.StatusBadRequest, change(token, "errada99", "outrasenha1", 70+i), "falha %d", i+1)
	}
	require.Equal(t, http.StatusUnauthorized, login("limite@example.com", "errada99", 2), "5ª falha, pelo login")
	rec := api.do(t, http.MethodPost, "/me/password",
		map[string]string{"current_password": "novasenha1", "password": "outrasenha1"}, token)
	assertLimited(t, rec, "900", limited15Min)
	assert.Equal(t, http.StatusTooManyRequests, login("limite@example.com", "novasenha1", 3),
		"o login da conta também está no limite")

	assert.Equal(t, http.StatusOK, change(otherToken, "senha123", "novasenha1", 90), "outra conta tem contador próprio")

	api.tick(15 * time.Minute)
	rec = api.do(t, http.MethodPost, "/auth/login", map[string]string{"email": "limite@example.com", "password": "novasenha1"}, "")
	require.Equal(t, http.StatusOK, rec.Code, "janela nova; a recusa não trocou a senha")
	token = decodeBody[service.TokenPair](t, rec).AccessToken
	assert.Equal(t, http.StatusOK, change(token, "novasenha1", "outrasenha1", 91), "janela nova")
}
