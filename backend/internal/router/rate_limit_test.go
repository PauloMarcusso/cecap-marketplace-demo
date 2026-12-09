package router_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/config"
	"example.com/cecap-marketplace/internal/router"
	"example.com/cecap-marketplace/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// realLimits são os padrões do config.Load (as decisões da história).
var realLimits = config.RateLimits{
	LoginPerIP: 10, LoginFailuresPerEmail: 5, RegisterPerIP: 5,
	EmailLinkPerEmail: 3, EmailLinkPerIP: 10, LinkUsePerIP: 10, ListingCreatePerUser: 10, HighlightSubmitPerUser: 5, ContactViewsPerUser: 60,
}

// newLimitedAPI monta o router com os limites reais e um relógio parado, que o teste
// avança (a.tick); o AuthService anda no mesmo relógio.
func newLimitedAPI(t *testing.T, trustedProxies ...string) *testAPI {
	t.Helper()
	a := newTestAPIWith(t, apiOptions{limits: realLimits, trustedProxies: trustedProxies})
	a.now = time.Now().Truncate(time.Second)
	a.auth.Now = func() time.Time { return a.now }
	return a
}

func (a *testAPI) tick(d time.Duration) { a.now = a.now.Add(d) }

// from faz a requisição sair do IP dado (RemoteAddr da conexão).
func from(ip string) func(*http.Request) {
	return func(r *http.Request) { r.RemoteAddr = ip + ":40000" }
}

// assertLimited confere a recusa por excesso de tentativas: 429, mensagem e Retry-After.
func assertLimited(t *testing.T, rec *httptest.ResponseRecorder, retryAfter, msg string) {
	t.Helper()
	require.Equal(t, http.StatusTooManyRequests, rec.Code, rec.Body.String())
	assert.Equal(t, retryAfter, rec.Header().Get("Retry-After"))
	assert.Equal(t, msg, decodeBody[map[string]string](t, rec)["error"])
}

const (
	limitedMinute = "Muitas tentativas. Tente de novo em 1 minuto."
	limitedHour   = "Muitas tentativas. Tente de novo em 60 minutos."
	limited15Min  = "Muitas tentativas. Tente de novo em 15 minutos."
)

// Limites só por IP: cada requisição de um IP conta, passe ou não; outro IP tem contador
// próprio; acabada a janela, o IP volta a passar.
func TestRateLimit_PerIPRoutes(t *testing.T) {
	cases := []struct {
		path   string
		limit  int
		window time.Duration
		msg    string
		body   func(i int) any
	}{
		{"/auth/login", 10, time.Minute, limitedMinute, func(i int) any {
			// e-mails diferentes: o limite por e-mail não entra aqui
			return map[string]string{"email": fmt.Sprintf("l%d@example.com", i), "password": "errada123"}
		}},
		{"/auth/register", 5, time.Hour, limitedHour, func(i int) any {
			return validRegisterBody(fmt.Sprintf("c%d@example.com", i))
		}},
		{"/auth/forgot-password", 10, time.Hour, limitedHour, func(i int) any {
			return map[string]string{"email": fmt.Sprintf("f%d@example.com", i)}
		}},
		{"/auth/confirm-email", 10, time.Minute, limitedMinute, func(i int) any {
			return map[string]string{"token": fmt.Sprintf("lixo%d", i)}
		}},
		{"/auth/reset-password", 10, time.Minute, limitedMinute, func(i int) any {
			return map[string]string{"token": fmt.Sprintf("lixo%d", i), "password": "novasenha1"}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			api := newLimitedAPI(t)
			n := 0
			call := func(ip string) *httptest.ResponseRecorder {
				n++
				return api.doWith(t, http.MethodPost, tc.path, tc.body(n), "", from(ip))
			}
			for i := 0; i < tc.limit; i++ {
				rec := call("198.51.100.1")
				require.NotEqual(t, http.StatusTooManyRequests, rec.Code, "tentativa %d: %s", i+1, rec.Body.String())
			}

			assertLimited(t, call("198.51.100.1"), fmt.Sprint(int(tc.window.Seconds())), tc.msg)
			assert.NotEqual(t, http.StatusTooManyRequests, call("198.51.100.2").Code, "outro IP")

			api.tick(tc.window - time.Second)
			assertLimited(t, call("198.51.100.1"), "1", limitedMinute)

			api.tick(time.Second)
			assert.NotEqual(t, http.StatusTooManyRequests, call("198.51.100.1").Code, "janela nova")
		})
	}
}

// Critério 1: a 11ª tentativa de login de um IP no mesmo minuto recebe 429; o login certo
// também conta.
func TestRateLimit_LoginPerIPCountsSuccessToo(t *testing.T) {
	api := newLimitedAPI(t)
	api.signUp(t, "ip@example.com")
	ok := map[string]string{"email": "ip@example.com", "password": "senha123"}
	for i := 0; i < 10; i++ {
		require.Equal(t, http.StatusOK, api.do(t, http.MethodPost, "/auth/login", ok, "").Code)
	}
	assertLimited(t, api.do(t, http.MethodPost, "/auth/login", ok, ""), "60", limitedMinute)

	api.tick(time.Minute)
	assert.Equal(t, http.StatusOK, api.do(t, http.MethodPost, "/auth/login", ok, "").Code)
}

// Critério 2: a 6ª falha seguida para o mesmo e-mail em 15 min recebe 429, mesmo de IPs
// diferentes e mesmo com a senha certa; um login certo zera a contagem.
func TestRateLimit_LoginFailuresPerEmail(t *testing.T) {
	api := newLimitedAPI(t)
	api.signUp(t, "alvo@example.com")
	ip := 0
	login := func(email, password string) *httptest.ResponseRecorder {
		ip++
		return api.doWith(t, http.MethodPost, "/auth/login",
			map[string]string{"email": email, "password": password}, "", from(fmt.Sprintf("203.0.113.%d", ip)))
	}

	for i := 0; i < 4; i++ {
		require.Equal(t, http.StatusUnauthorized, login("alvo@example.com", "errada123").Code)
	}
	require.Equal(t, http.StatusOK, login("alvo@example.com", "senha123").Code, "a 5ª, certa, zera a contagem")

	api.tick(time.Minute)
	for i := 0; i < 5; i++ {
		require.Equal(t, http.StatusUnauthorized, login(" ALVO@example.com ", "errada123").Code, "falha %d", i+1)
	}
	assertLimited(t, login("alvo@example.com", "senha123"), "900", limited15Min)

	api.tick(15*time.Minute - time.Second)
	assertLimited(t, login("alvo@example.com", "senha123"), "1", limitedMinute)
	api.tick(time.Second)
	assert.Equal(t, http.StatusOK, login("alvo@example.com", "senha123").Code, "15 min depois da primeira falha")
}

// O limite por e-mail não revela quem tem conta: e-mail sem conta é tratado igual.
func TestRateLimit_LoginFailuresPerEmailWithoutAccount(t *testing.T) {
	api := newLimitedAPI(t)
	for i := 0; i < 5; i++ {
		rec := api.doWith(t, http.MethodPost, "/auth/login",
			map[string]string{"email": "ninguem@example.com", "password": "errada123"}, "", from(fmt.Sprintf("203.0.113.%d", i)))
		require.Equal(t, http.StatusUnauthorized, rec.Code)
	}
	rec := api.doWith(t, http.MethodPost, "/auth/login",
		map[string]string{"email": "ninguem@example.com", "password": "errada123"}, "", from("203.0.113.99"))
	assertLimited(t, rec, "900", limited15Min)
}

// Critério 3: a 4ª chamada de "Esqueci minha senha" para o mesmo e-mail na mesma hora
// recebe 429, exista o e-mail ou não, e nenhum e-mail é enviado.
func TestRateLimit_ForgotPasswordPerEmail(t *testing.T) {
	api := newLimitedAPI(t)
	api.signUp(t, "tem@example.com")
	forgot := func(email string) *httptest.ResponseRecorder {
		return api.do(t, http.MethodPost, "/auth/forgot-password", map[string]string{"email": email}, "")
	}

	for i := 0; i < 3; i++ {
		require.Equal(t, http.StatusAccepted, forgot("tem@example.com").Code)
		api.tick(2 * time.Minute) // passa o intervalo de 1 min do service: cada pedido manda e-mail
	}
	require.Equal(t, 3, api.resetEmailCount())
	assertLimited(t, forgot(" Tem@Example.com "), "3240", "Muitas tentativas. Tente de novo em 54 minutos.")
	assert.Equal(t, 3, api.resetEmailCount(), "a chamada recusada não manda e-mail")

	for i := 0; i < 3; i++ {
		require.Equal(t, http.StatusAccepted, forgot("naotem@example.com").Code)
	}
	assertLimited(t, forgot("naotem@example.com"), "3600", limitedHour)

	api.tick(time.Hour)
	require.Equal(t, http.StatusAccepted, forgot("tem@example.com").Code)
	assert.Equal(t, 4, api.resetEmailCount())
}

// Reenviar confirmação: 3 reenvios aceitos por hora por conta (a conta tem um e-mail só) e
// 10 chamadas por hora por IP. A recusa pelo intervalo de 1 minuto do service não gasta a
// cota e traz Retry-After.
func TestRateLimit_ResendConfirmationPerAccount(t *testing.T) {
	api := newLimitedAPI(t)
	token, _ := api.signUpUnconfirmed(t, "re@example.com")
	resend := func() *httptest.ResponseRecorder {
		return api.do(t, http.MethodPost, "/auth/resend-confirmation", nil, token)
	}

	for i := 0; i < 3; i++ {
		rec := resend()
		require.Equal(t, http.StatusTooManyRequests, rec.Code, "logo depois do cadastro/reenvio")
		assert.Equal(t, "aguarde 1 minuto antes de pedir um novo link", decodeBody[map[string]string](t, rec)["error"])
		assert.Equal(t, "60", rec.Header().Get("Retry-After"))

		api.tick(2 * time.Minute)
		require.Equal(t, http.StatusNoContent, resend().Code, "reenvio %d", i+1)
	}
	require.Len(t, api.mailer.Sent, 4, "cadastro + 3 reenvios")

	api.tick(2 * time.Minute)
	// A janela começou no 1º reenvio aceito (2 min depois do início); agora é 8 min.
	assertLimited(t, resend(), "3240", "Muitas tentativas. Tente de novo em 54 minutos.")
	assert.Len(t, api.mailer.Sent, 4, "a chamada recusada não manda e-mail")
}

func TestRateLimit_ResendConfirmationPerIP(t *testing.T) {
	api := newLimitedAPI(t)
	tokens := make([]string, 5)
	for i := range tokens {
		body := validRegisterBody(fmt.Sprintf("r%d@example.com", i))
		rec := api.doWith(t, http.MethodPost, "/auth/register", body, "", from(fmt.Sprintf("192.0.2.%d", i+10)))
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		tokens[i] = decodeBody[service.TokenPair](t, rec).AccessToken
	}
	resend := func(token string) *httptest.ResponseRecorder {
		return api.doWith(t, http.MethodPost, "/auth/resend-confirmation", nil, token, from("198.51.100.1"))
	}

	// 3 contas x 3 + 1 = 10 do mesmo IP, nenhuma passando do limite da conta. Todas caem
	// no intervalo de 1 min do service (429 com outra mensagem), mas toda chamada conta.
	notLimited := func(rec *httptest.ResponseRecorder) {
		t.Helper()
		require.Equal(t, "aguarde 1 minuto antes de pedir um novo link", decodeBody[map[string]string](t, rec)["error"])
	}
	for _, tok := range tokens[:3] {
		for i := 0; i < 3; i++ {
			notLimited(resend(tok))
		}
	}
	notLimited(resend(tokens[3]))
	assertLimited(t, resend(tokens[4]), "3600", limitedHour)
	api.tick(2 * time.Minute) // passa o intervalo do service
	rec := api.doWith(t, http.MethodPost, "/auth/resend-confirmation", nil, tokens[4], from("198.51.100.2"))
	assert.Equal(t, http.StatusNoContent, rec.Code, "a mesma conta de outro IP passa: %s", rec.Body.String())
}

// Critério 6: com proxies confiáveis, o limite por IP usa o IP do cliente informado pelo
// proxy; sem configuração, ignora o cabeçalho.
func TestRateLimit_ClientIPBehindTrustedProxy(t *testing.T) {
	login := func(api *testAPI, n int, remote, forwarded string) *httptest.ResponseRecorder {
		return api.doWith(t, http.MethodPost, "/auth/login",
			map[string]string{"email": fmt.Sprintf("p%d@example.com", n), "password": "errada123"}, "",
			func(r *http.Request) {
				r.RemoteAddr = remote + ":40000"
				r.Header.Set("X-Forwarded-For", forwarded)
			})
	}

	t.Run("proxy confiável", func(t *testing.T) {
		api := newLimitedAPI(t, "10.0.0.0/8")
		for i := 0; i < 10; i++ {
			require.Equal(t, http.StatusUnauthorized, login(api, i, "10.0.0.1", "203.0.113.5").Code)
		}
		assertLimited(t, login(api, 10, "10.0.0.2", "203.0.113.5"), "60", limitedMinute)
		assert.Equal(t, http.StatusUnauthorized, login(api, 11, "10.0.0.1", "203.0.113.6").Code, "outro cliente pelo mesmo proxy")
	})

	t.Run("conexão de fora da lista", func(t *testing.T) {
		api := newLimitedAPI(t, "10.0.0.0/8")
		for i := 0; i < 10; i++ {
			require.Equal(t, http.StatusUnauthorized, login(api, i, "198.51.100.1", fmt.Sprintf("203.0.113.%d", i)).Code)
		}
		assertLimited(t, login(api, 10, "198.51.100.1", "203.0.113.50"), "60", limitedMinute)
	})

	t.Run("sem proxies configurados", func(t *testing.T) {
		api := newLimitedAPI(t)
		for i := 0; i < 10; i++ {
			require.Equal(t, http.StatusUnauthorized, login(api, i, "10.0.0.1", fmt.Sprintf("203.0.113.%d", i)).Code)
		}
		assertLimited(t, login(api, 10, "10.0.0.1", "203.0.113.50"), "60", limitedMinute)
	})
}

// Uma rajada simultânea de IPs diferentes para o mesmo e-mail não testa mais senhas que
// o limite: cada tentativa reserva a vaga antes de checar a senha.
func TestRateLimit_LoginFailuresPerEmailConcurrent(t *testing.T) {
	api := newLimitedAPI(t)
	api.signUp(t, "rajada@example.com")
	const n = 20
	codes := make(chan int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			body := strings.NewReader(`{"email":"rajada@example.com","password":"errada123"}`)
			req := httptest.NewRequest(http.MethodPost, "/auth/login", body)
			req.Header.Set("Content-Type", "application/json")
			req.RemoteAddr = fmt.Sprintf("203.0.113.%d:40000", i+1)
			rec := httptest.NewRecorder()
			api.h.ServeHTTP(rec, req)
			codes <- rec.Code
		}(i)
	}
	wg.Wait()
	close(codes)
	got := map[int]int{}
	for c := range codes {
		got[c]++
	}
	assert.Equal(t, map[int]int{http.StatusUnauthorized: 5, http.StatusTooManyRequests: n - 5}, got)
}

// Criar anúncio: 10 criações por hora por usuário. Só a criação aceita (201) gasta a
// cota; recusa de validação (400) ou de cadastro incompleto (403) não gasta.
func TestRateLimit_ListingCreatePerUser(t *testing.T) {
	api := newLimitedAPI(t)
	token, _ := api.signUp(t, "an@example.com")
	other, _ := api.signUp(t, "an2@example.com")
	create := func(tok string, body map[string]any) *httptest.ResponseRecorder {
		return api.do(t, http.MethodPost, "/listings", body, tok)
	}

	for i := 0; i < 3; i++ {
		require.Equal(t, http.StatusBadRequest, create(token, map[string]any{"title": ""}).Code)
	}
	for i := 0; i < 10; i++ {
		require.Equal(t, http.StatusCreated, create(token, validListingBody()).Code, "criação %d", i+1)
	}
	assertLimited(t, create(token, validListingBody()), "3600", limitedHour)
	assert.Equal(t, http.StatusCreated, create(other, validListingBody()).Code, "outro usuário tem contador próprio")

	// o token de acesso dura 15 min no relógio falso: entra de novo depois de cada salto
	relogin := func() string {
		rec := api.do(t, http.MethodPost, "/auth/login", map[string]string{"email": "an@example.com", "password": "senha123"}, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return decodeBody[service.TokenPair](t, rec).AccessToken
	}
	api.tick(30 * time.Minute)
	token = relogin()
	assertLimited(t, create(token, validListingBody()), "1800", "Muitas tentativas. Tente de novo em 30 minutos.")
	api.tick(31 * time.Minute)
	token = relogin()
	assert.Equal(t, http.StatusCreated, create(token, validListingBody()).Code, "passada a janela volta")
}

// Rajada em paralelo do mesmo usuário: a vaga é reservada antes do service, então só 10
// anúncios saem, mesmo com todas as requisições chegando juntas.
func TestRateLimit_ListingCreatePerUserConcurrent(t *testing.T) {
	api := newLimitedAPI(t)
	token, _ := api.signUp(t, "spam@example.com")
	body, err := json.Marshal(validListingBody())
	require.NoError(t, err)
	const n = 25
	codes := make(chan int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/listings", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			api.h.ServeHTTP(rec, req)
			codes <- rec.Code
		}()
	}
	wg.Wait()
	close(codes)
	got := map[int]int{}
	for c := range codes {
		got[c]++
	}
	assert.Equal(t, map[int]int{http.StatusCreated: 10, http.StatusTooManyRequests: n - 10}, got)
}

func TestRateLimit_ListingCreateRefusedDoesNotSpendQuota(t *testing.T) {
	api := newLimitedAPI(t)
	token, _ := api.signUpUnconfirmed(t, "nc@example.com")
	for i := 0; i < 12; i++ {
		require.Equal(t, http.StatusForbidden, api.do(t, http.MethodPost, "/listings", validListingBody(), token).Code)
	}
}

// Limite zerado (Deps sem RateLimits) recusaria toda tentativa: o router não sobe.
func TestRouter_PanicsWithLimitBelowOne(t *testing.T) {
	assert.PanicsWithValue(t, "router: limite de tentativas precisa ser maior que zero (LoginPerIP)", func() {
		router.New(router.Deps{})
	})
	limits := realLimits
	limits.LinkUsePerIP = 0
	assert.PanicsWithValue(t, "router: limite de tentativas precisa ser maior que zero (LinkUsePerIP)", func() {
		router.New(router.Deps{RateLimits: limits})
	})
	limits = realLimits
	limits.ListingCreatePerUser = 0
	assert.PanicsWithValue(t, "router: limite de tentativas precisa ser maior que zero (ListingCreatePerUser)", func() {
		router.New(router.Deps{RateLimits: limits})
	})
	assert.NotPanics(t, func() { router.New(router.Deps{RateLimits: realLimits}) })
}

// A recusa de conta suspensa só vem depois da senha certa: não conta como falha, e a pessoa
// continua vendo a mensagem de suporte (403) em vez de um 429.
func TestRateLimit_SuspendedLoginDoesNotCountAsFailure(t *testing.T) {
	api := newLimitedAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	rec := api.do(t, http.MethodPost, "/auth/register", validRegisterBody("suspensa@example.com"), "")
	require.Equal(t, http.StatusCreated, rec.Code)
	claims, err := api.auth.ValidateAccessToken(decodeBody[service.TokenPair](t, rec).AccessToken)
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent,
		api.do(t, http.MethodPost, suspendPath(claims.UserID), map[string]string{"reason": "Golpe"}, admin).Code)

	for i := 0; i < realLimits.LoginFailuresPerEmail+2; i++ {
		rec = api.do(t, http.MethodPost, "/auth/login", map[string]string{"email": "suspensa@example.com", "password": "senha123"}, "")
		require.Equal(t, http.StatusForbidden, rec.Code, "tentativa %d: %s", i, rec.Body.String())
	}
}
