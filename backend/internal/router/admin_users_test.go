package router_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func adminUserPath(id uuid.UUID, action string) string {
	p := "/admin/users/" + id.String()
	if action != "" {
		p += "/" + action
	}
	return p
}

// noPhones confere que a resposta não tem telefone nem WhatsApp (anti-objetivo 1): nem a
// chave, nem o número do cadastro (validRegisterBody).
func noPhones(t *testing.T, body string) {
	t.Helper()
	assert.NotContains(t, body, `"phone"`)
	assert.NotContains(t, body, `"whatsapp"`)
	assert.NotContains(t, body, "11988880000")
}

// Critérios 1 e 2: só admin lista e abre contas; a lista filtra e pagina, o detalhe traz
// os números, e nenhuma das duas mostra telefone ou WhatsApp.
func TestAdminUsers_ListAndDetail(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	user, userID := api.signUp(t, "jose@example.com")
	_, pendingID := api.signUpUnconfirmed(t, "pendente@example.com")
	api.createListing(t, user, validListingBody())

	assert.Equal(t, http.StatusForbidden, api.do(t, http.MethodGet, "/admin/users", nil, user).Code)
	assert.Equal(t, http.StatusForbidden, api.do(t, http.MethodGet, adminUserPath(userID, ""), nil, user).Code)

	rec := api.do(t, http.MethodGet, "/admin/users", nil, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	noPhones(t, rec.Body.String())
	page := decodeBody[service.AdminUserPage](t, rec)
	assert.Len(t, page.Items, 3)
	assert.Equal(t, service.PageSize, page.PageSize)
	assert.False(t, page.HasMore)

	ids := func(query string) []uuid.UUID {
		t.Helper()
		rec := api.do(t, http.MethodGet, "/admin/users"+query, nil, admin)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		out := []uuid.UUID{}
		for _, u := range decodeBody[service.AdminUserPage](t, rec).Items {
			out = append(out, u.ID)
		}
		return out
	}
	assert.Equal(t, []uuid.UUID{userID}, ids("?q=JOSE"))
	assert.Equal(t, []uuid.UUID{pendingID}, ids("?status=nao_confirmado"))
	assert.Len(t, ids("?status=admin"), 1)
	assert.Len(t, ids("?status=ativo&page=2"), 0)

	for query, field := range map[string]string{
		"?status=bloqueado": "status", "?neighborhood_id=x": "neighborhood_id", "?q=a": "q",
	} {
		rec := api.do(t, http.MethodGet, "/admin/users"+query, nil, admin)
		assert.Equal(t, http.StatusBadRequest, rec.Code, query)
		assert.Equal(t, field, decodeBody[map[string]string](t, rec)["field"], query)
	}

	rec = api.do(t, http.MethodGet, adminUserPath(userID, ""), nil, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	noPhones(t, rec.Body.String())
	d := decodeBody[domain.AdminUserDetail](t, rec)
	assert.Equal(t, "jose@example.com", d.Email)
	assert.Equal(t, "Maria", d.Name)
	assert.True(t, d.EmailConfirmed)
	assert.Equal(t, cepCecap, d.CEP)
	require.NotNil(t, d.NeighborhoodName)
	assert.Equal(t, "Parque Cecap", *d.NeighborhoodName)
	require.NotNil(t, d.NeighborhoodID)
	assert.Equal(t, 1, d.Listings[domain.ListingActive])
	assert.Empty(t, d.Suspensions)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
	for _, key := range []string{"suspensions", "listings", "reports_made", "reports_received", "suspended_at", "suspension_reason", "is_admin", "created_at"} {
		assert.Contains(t, raw, key)
	}

	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodGet, adminUserPath(uuid.New(), ""), nil, admin).Code)
	assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodGet, "/admin/users/xyz", nil, admin).Code)
}

// Critério 5: promover vale na requisição seguinte (o /admin lê is_admin do banco), e
// rebaixar também, sem novo login; rebaixar a si mesmo é recusado, e promover conta
// suspensa também. Critério 7: cada ação fica no histórico.
func TestAdminUsers_PromoteAndDemote(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	me, err := api.auth.ValidateAccessToken(admin)
	require.NoError(t, err)
	user, userID := api.signUp(t, "jose@example.com")
	_, otherID := api.signUp(t, "outra@example.com")

	assert.Equal(t, http.StatusForbidden, api.do(t, http.MethodGet, "/admin/overview", nil, user).Code)
	assert.Equal(t, http.StatusForbidden, api.do(t, http.MethodPost, adminUserPath(otherID, "promote"), nil, user).Code)

	rec := api.do(t, http.MethodPost, adminUserPath(userID, "promote"), map[string]string{"reason": "Moderação"}, admin)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusOK, api.do(t, http.MethodGet, "/admin/overview", nil, user).Code, "vale com o mesmo token")
	assert.Equal(t, http.StatusConflict, api.do(t, http.MethodPost, adminUserPath(userID, "promote"), nil, admin).Code)

	assert.Equal(t, http.StatusForbidden, api.do(t, http.MethodPost, adminUserPath(me.UserID, "demote"), nil, admin).Code, "a si mesmo")
	assert.Equal(t, http.StatusConflict, api.do(t, http.MethodPost, adminUserPath(otherID, "demote"), nil, admin).Code, "não é admin")
	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodPost, adminUserPath(uuid.New(), "demote"), nil, admin).Code)

	rec = api.do(t, http.MethodPost, adminUserPath(userID, "demote"), nil, admin)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusForbidden, api.do(t, http.MethodGet, "/admin/overview", nil, user).Code, "perde na hora")

	require.Equal(t, http.StatusNoContent,
		api.do(t, http.MethodPost, suspendPath(otherID), map[string]string{"reason": "Golpe"}, admin).Code)
	assert.Equal(t, http.StatusConflict, api.do(t, http.MethodPost, adminUserPath(otherID, "promote"), nil, admin).Code, "suspensa")

	rec = api.do(t, http.MethodGet, "/admin/actions", nil, admin)
	require.Equal(t, http.StatusOK, rec.Code)
	var kinds []domain.AdminActionKind
	for _, a := range decodeBody[service.AdminActionPage](t, rec).Items {
		kinds = append(kinds, a.Action)
		if a.Action == domain.ActionPromoteUser {
			assert.Equal(t, "Moderação", a.Reason)
			assert.Equal(t, "Maria (jose@example.com)", a.TargetLabel)
		}
	}
	assert.Equal(t, []domain.AdminActionKind{domain.ActionSuspendUser, domain.ActionDemoteUser, domain.ActionPromoteUser}, kinds)
	rec = api.do(t, http.MethodGet, "/admin/actions?action=promote_user", nil, admin)
	assert.Equal(t, http.StatusOK, rec.Code, "o filtro do histórico conhece as ações novas")
}

// Critério 6: o admin reenvia a confirmação; 409 para quem já confirmou e 429 dentro do
// intervalo mínimo entre links.
func TestAdminUsers_ResendConfirmation(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	user, userID := api.signUp(t, "jose@example.com")
	_, pendingID := api.signUpUnconfirmed(t, "pendente@example.com")
	path := adminUserPath(pendingID, "resend-confirmation")

	assert.Equal(t, http.StatusForbidden, api.do(t, http.MethodPost, path, nil, user).Code)
	rec := api.do(t, http.MethodPost, path, nil, admin)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code, "o link do cadastro acabou de sair")
	assert.NotEmpty(t, rec.Header().Get("Retry-After"))

	// O link do cadastro saiu há mais que o intervalo: o reenvio passa.
	api.auth.Now = func() time.Time { return time.Now().Add(service.ConfirmResendDelay) }
	sent := len(api.mailer.Sent)
	rec = api.do(t, http.MethodPost, path, map[string]string{"reason": "pediu no suporte"}, admin)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	require.Len(t, api.mailer.Sent, sent+1)
	last := api.mailer.Sent[len(api.mailer.Sent)-1]
	assert.Equal(t, "pendente@example.com", last.To)
	assert.Equal(t, "email_confirmation", last.Kind)
	assert.True(t, strings.HasPrefix(last.Detail, testAppURL+"/confirm-email?token="))

	rec = api.do(t, http.MethodPost, adminUserPath(userID, "resend-confirmation"), nil, admin)
	assert.Equal(t, http.StatusConflict, rec.Code, "já confirmou")
	assert.Equal(t, http.StatusNotFound,
		api.do(t, http.MethodPost, adminUserPath(uuid.New(), "resend-confirmation"), nil, admin).Code)

	all := api.actions.All()
	require.Len(t, all, 1)
	assert.Equal(t, domain.ActionResendConfirmation, all[0].Action)
	assert.Equal(t, "pediu no suporte", all[0].Reason)
	assert.Equal(t, "Maria (pendente@example.com)", all[0].TargetLabel)

	rec = api.do(t, http.MethodGet, "/admin/actions?action=resend_confirmation_failed", nil, admin)
	assert.Equal(t, http.StatusOK, rec.Code, "o filtro do histórico conhece a falha")
}

// O SMTP falha no reenvio do admin: 503 com mensagem em português, não 500.
func TestAdminUsers_ResendConfirmationSMTPFalha(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	_, pendingID := api.signUpUnconfirmed(t, "pendente@example.com")
	api.auth.Now = func() time.Time { return time.Now().Add(service.ConfirmResendDelay) }
	api.mailer.FailEmailConfirmation = errors.New("smtp fora do ar")
	rec := api.do(t, http.MethodPost, adminUserPath(pendingID, "resend-confirmation"), nil, admin)
	require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "não foi possível enviar o e-mail")
}
