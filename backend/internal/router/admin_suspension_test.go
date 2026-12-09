package router_test

import (
	"net/http"
	"testing"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func suspendPath(id uuid.UUID) string    { return "/admin/users/" + id.String() + "/suspend" }
func reactivatePath(id uuid.UUID) string { return "/admin/users/" + id.String() + "/reactivate" }

// Critério 3: suspender exige motivo e manda e-mail; a conta suspensa tem o login recusado
// com a mensagem de suporte, o refresh recusado e o token de acesso recusado na requisição
// seguinte. Ao reativar, volta a entrar.
func TestAdminSuspension_BlocksLoginRefreshAndAccess(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	rec := api.do(t, http.MethodPost, "/auth/register", validRegisterBody("suspensa@example.com"), "")
	require.Equal(t, http.StatusCreated, rec.Code)
	tokens := decodeBody[service.TokenPair](t, rec)
	claims, err := api.auth.ValidateAccessToken(tokens.AccessToken)
	require.NoError(t, err)
	id := claims.UserID
	require.Equal(t, http.StatusOK, api.do(t, http.MethodGet, "/me", nil, tokens.AccessToken).Code)

	assert.Equal(t, http.StatusForbidden,
		api.do(t, http.MethodPost, suspendPath(id), map[string]string{"reason": "x"}, tokens.AccessToken).Code,
		"só admin suspende")
	rec = api.do(t, http.MethodPost, suspendPath(id), map[string]string{"reason": " "}, admin)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "reason", decodeBody[map[string]string](t, rec)["field"])
	assert.Equal(t, http.StatusNotFound,
		api.do(t, http.MethodPost, suspendPath(uuid.New()), map[string]string{"reason": "x"}, admin).Code)

	rec = api.do(t, http.MethodPost, suspendPath(id), map[string]string{"reason": "Golpe"}, admin)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusConflict,
		api.do(t, http.MethodPost, suspendPath(id), map[string]string{"reason": "Golpe"}, admin).Code, "já suspensa")

	last := api.mailer.Sent[len(api.mailer.Sent)-1]
	assert.Equal(t, "suspensa@example.com", last.To)
	assert.Equal(t, "account_suspended", last.Kind)
	assert.Empty(t, last.Detail, "o e-mail de suspensão não leva o motivo")

	suspended := `{"error":"Conta suspensa. Fale com o suporte pelo e-mail ` + service.DefaultSupportEmail + `","code":"account_suspended"}`
	rec = api.do(t, http.MethodGet, "/me", nil, tokens.AccessToken)
	assert.Equal(t, http.StatusForbidden, rec.Code, "token de acesso recusado na requisição seguinte")
	assert.JSONEq(t, suspended, rec.Body.String())

	rec = api.do(t, http.MethodPost, "/auth/login", map[string]string{"email": "suspensa@example.com", "password": "senha123"}, "")
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.JSONEq(t, suspended, rec.Body.String())
	rec = api.do(t, http.MethodPost, "/auth/login", map[string]string{"email": "suspensa@example.com", "password": "errada123"}, "")
	assert.Equal(t, http.StatusUnauthorized, rec.Code, "senha errada não revela a suspensão")

	rec = api.do(t, http.MethodPost, "/auth/refresh", map[string]string{"refresh_token": tokens.RefreshToken}, "")
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.JSONEq(t, suspended, rec.Body.String())

	rec = api.do(t, http.MethodPost, reactivatePath(id), nil, admin)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusConflict, api.do(t, http.MethodPost, reactivatePath(id), nil, admin).Code, "já ativa")
	assert.Equal(t, "account_reactivated", api.mailer.Sent[len(api.mailer.Sent)-1].Kind)

	assert.Equal(t, http.StatusOK, api.do(t, http.MethodGet, "/me", nil, tokens.AccessToken).Code)
	assert.Equal(t, http.StatusOK,
		api.do(t, http.MethodPost, "/auth/login", map[string]string{"email": "suspensa@example.com", "password": "senha123"}, "").Code)

	var kinds []domain.AdminActionKind
	for _, a := range api.actions.All() {
		kinds = append(kinds, a.Action)
	}
	assert.Equal(t, []domain.AdminActionKind{domain.ActionSuspendUser, domain.ActionReactivateUser}, kinds)
}

// Um admin não suspende a si mesmo nem outro admin.
func TestAdminSuspension_RefusesSelfAndAdmins(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	other := api.signUpAdmin(t, "outro@example.com")
	me, err := api.auth.ValidateAccessToken(admin)
	require.NoError(t, err)
	them, err := api.auth.ValidateAccessToken(other)
	require.NoError(t, err)

	assert.Equal(t, http.StatusForbidden,
		api.do(t, http.MethodPost, suspendPath(me.UserID), map[string]string{"reason": "x"}, admin).Code)
	assert.Equal(t, http.StatusForbidden,
		api.do(t, http.MethodPost, suspendPath(them.UserID), map[string]string{"reason": "x"}, admin).Code)
	assert.Empty(t, api.actions.All())
}

// Critério 4: os anúncios da conta suspensa somem do feed e o detalhe deles é 404; ao
// reativar, voltam como estavam.
func TestAdminSuspension_HidesListingsUntilReactivated(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	owner, ownerID := api.signUp(t, "dono@example.com")
	viewer, _ := api.signUp(t, "vizinho@example.com")
	l := api.createListing(t, owner, validListingBody())
	detail := "/listings/" + l.ID.String()

	feed := func(query string) []uuid.UUID {
		t.Helper()
		rec := api.do(t, http.MethodGet, "/listings"+query, nil, viewer)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		ids := []uuid.UUID{}
		for _, it := range decodeBody[service.FeedPage](t, rec).Items {
			ids = append(ids, it.ID)
		}
		return ids
	}
	for _, q := range []string{"", "?scope=bairro", "?scope=vizinhos", "?q=sofa"} {
		require.Equal(t, []uuid.UUID{l.ID}, feed(q), q)
	}

	require.Equal(t, http.StatusNoContent,
		api.do(t, http.MethodPost, suspendPath(ownerID), map[string]string{"reason": "Golpe"}, admin).Code)

	for _, q := range []string{"", "?scope=bairro", "?scope=vizinhos", "?q=sofa"} {
		assert.Empty(t, feed(q), q)
	}
	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodGet, detail, nil, viewer).Code)
	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodGet, detail, nil, "").Code)
	rec := api.do(t, http.MethodGet, "/admin/listings?user_id="+ownerID.String(), nil, admin)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Len(t, decodeBody[service.AdminListingPage](t, rec).Items, 1, "o admin continua vendo")

	require.Equal(t, http.StatusNoContent, api.do(t, http.MethodPost, reactivatePath(ownerID), nil, admin).Code)
	assert.Equal(t, []uuid.UUID{l.ID}, feed(""))
	rec = api.do(t, http.MethodGet, detail, nil, viewer)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, domain.ListingActive, decodeBody[domain.Listing](t, rec).Status)
}
