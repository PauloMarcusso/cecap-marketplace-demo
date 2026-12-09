package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/middleware"
	"example.com/cecap-marketplace/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

type fakeValidator struct {
	claims service.Claims
	// account é o que CheckAccount devolve (a situação da conta lida do banco).
	account error
	// admin é o is_admin que CheckAccount devolve; calls conta as leituras.
	admin bool
	calls *int
}

func (v fakeValidator) ValidateAccessToken(string) (*service.Claims, error) {
	c := v.claims
	return &c, nil
}

func (v fakeValidator) CheckAccount(context.Context, uuid.UUID) (domain.AccountState, error) {
	if v.calls != nil {
		*v.calls++
	}
	if v.account != nil {
		return domain.AccountState{}, v.account
	}
	return domain.AccountState{IsAdmin: v.admin}, nil
}

func serveAdmin(t *testing.T, v fakeValidator) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/admin", middleware.RequireAuth(v), middleware.RequireAdmin(),
		func(c *gin.Context) { c.Status(http.StatusOK) })
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.Header.Set("Authorization", "Bearer x")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestRequireAdmin_ReadsStoreNotTokenOnce(t *testing.T) {
	id := uuid.New()

	calls := 0
	rec := serveAdmin(t, fakeValidator{claims: service.Claims{UserID: id, IsAdmin: true}, admin: false, calls: &calls})
	assert.Equal(t, http.StatusForbidden, rec.Code, "o token diz admin, o banco não")
	assert.Equal(t, 1, calls, "uma leitura só para suspensão e is_admin")

	calls = 0
	rec = serveAdmin(t, fakeValidator{claims: service.Claims{UserID: id, IsAdmin: false}, admin: true, calls: &calls})
	assert.Equal(t, http.StatusOK, rec.Code, "o banco diz admin")
	assert.Equal(t, 1, calls)
}

func TestRequireAdmin_AccountErrorIs500WithoutDetails(t *testing.T) {
	rec := serveAdmin(t, fakeValidator{claims: service.Claims{UserID: uuid.New()}, account: errors.New("pg: conexão recusada em 10.0.0.1")})
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.JSONEq(t, `{"error":"erro interno"}`, rec.Body.String())
}

func TestRequireAdmin_WithoutRequireAuthIs401(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/admin", middleware.RequireAdmin(), func(c *gin.Context) { c.Status(http.StatusOK) })
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin", nil))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func serve(t *testing.T, mw gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/x", mw, func(c *gin.Context) {
		if _, ok := middleware.UserID(c); ok {
			c.String(http.StatusOK, "user")
			return
		}
		c.String(http.StatusOK, "anon")
	})
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Authorization", "Bearer x")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

// Critério 3 da #50: o token de acesso de uma conta suspensa é recusado na requisição
// seguinte, porque a situação da conta é lida do banco, não do token.
func TestRequireAuth_SuspendedAccountIs403WithSupportMessage(t *testing.T) {
	v := fakeValidator{claims: service.Claims{UserID: uuid.New()}, account: &service.AccountSuspendedError{SupportEmail: "ajuda@example.com"}}
	rec := serve(t, middleware.RequireAuth(v))
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.JSONEq(t, `{"error":"Conta suspensa. Fale com o suporte pelo e-mail ajuda@example.com","code":"account_suspended"}`, rec.Body.String())

	rec = serve(t, middleware.RequireAuth(fakeValidator{claims: service.Claims{UserID: uuid.New()}}))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "user", rec.Body.String())
}

func TestRequireAuth_AccountCheckErrorIs500WithoutDetails(t *testing.T) {
	v := fakeValidator{claims: service.Claims{UserID: uuid.New()}, account: errors.New("pg: conexão recusada")}
	rec := serve(t, middleware.RequireAuth(v))
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.JSONEq(t, `{"error":"erro interno"}`, rec.Body.String())
}

// Nas rotas públicas, o token de conta suspensa vale como sem token.
func TestOptionalAuth_SuspendedAccountIsAnonymous(t *testing.T) {
	v := fakeValidator{claims: service.Claims{UserID: uuid.New()}, account: &service.AccountSuspendedError{}}
	rec := serve(t, middleware.OptionalAuth(v))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "anon", rec.Body.String())

	rec = serve(t, middleware.OptionalAuth(fakeValidator{claims: service.Claims{UserID: uuid.New()}}))
	assert.Equal(t, "user", rec.Body.String())
}

// Conta apagada: CheckAccount devolve ErrInvalidToken.
func TestRequireAuth_DeletedAccountIs401(t *testing.T) {
	v := fakeValidator{claims: service.Claims{UserID: uuid.New()}, account: service.ErrInvalidToken}
	rec := serve(t, middleware.RequireAuth(v))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.JSONEq(t, `{"error":"não autenticado"}`, rec.Body.String())
}

func TestOptionalAuth_DeletedAccountIsAnonymous(t *testing.T) {
	v := fakeValidator{claims: service.Claims{UserID: uuid.New()}, account: service.ErrInvalidToken}
	rec := serve(t, middleware.OptionalAuth(v))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "anon", rec.Body.String())
}

func TestOptionalAuth_AccountCheckErrorContinuesAnonymous(t *testing.T) {
	v := fakeValidator{claims: service.Claims{UserID: uuid.New()}, account: errors.New("pg: conexão recusada")}
	rec := serve(t, middleware.OptionalAuth(v))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "anon", rec.Body.String())
}

// /admin com conta apagada: 401, nunca 500 nem 403.
func TestRequireAdmin_DeletedAccountIs401(t *testing.T) {
	rec := serveAdmin(t, fakeValidator{claims: service.Claims{UserID: uuid.New(), IsAdmin: true}, account: service.ErrInvalidToken})
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.JSONEq(t, `{"error":"não autenticado"}`, rec.Body.String())
}
