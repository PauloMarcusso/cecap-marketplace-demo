package router_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Critério 1: o token ainda diz admin, mas o banco não; a próxima requisição dá 403.
func TestAdminRoutes_DemotedAdminLosesAccessWithOldToken(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	admin := api.signUpAdmin(t, "admin@example.com")
	claims, err := api.auth.ValidateAccessToken(admin)
	require.NoError(t, err)
	require.True(t, claims.IsAdmin, "o token foi emitido quando ainda era admin")
	l := api.createListing(t, owner, validListingBody())

	require.Equal(t, http.StatusOK, api.do(t, http.MethodGet, "/admin/actions", nil, admin).Code)
	api.users.SetAdmin(claims.UserID, false)

	assert.Equal(t, http.StatusForbidden, api.do(t, http.MethodGet, "/admin/actions", nil, admin).Code)
	rec := api.do(t, http.MethodPost, "/admin/listings/"+l.ID.String()+"/remove", map[string]string{"reason": "Golpe"}, admin)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, http.StatusOK, api.do(t, http.MethodGet, "/listings/"+l.ID.String(), nil, "").Code, "nada foi removido")
}

// O contrário também vale: promovido no banco, entra com o token que já tinha.
func TestAdminRoutes_PromotedInStoreGetsAccess(t *testing.T) {
	api := newTestAPI(t)
	token, id := api.signUp(t, "maria@example.com")
	assert.Equal(t, http.StatusForbidden, api.do(t, http.MethodGet, "/admin/actions", nil, token).Code)
	api.users.SetAdmin(id, true)
	assert.Equal(t, http.StatusOK, api.do(t, http.MethodGet, "/admin/actions", nil, token).Code)
}

// Critério 7: usuário comum recebe 403 em toda rota /admin; sem token, 401.
func TestAdminRoutes_CommonUserForbidden(t *testing.T) {
	api := newTestAPI(t)
	user, _ := api.signUp(t, "maria@example.com")
	l := api.createListing(t, user, validListingBody())
	routes := []struct{ method, path string }{
		{http.MethodGet, "/admin/actions"},
		{http.MethodPost, "/admin/listings/" + l.ID.String() + "/remove"},
	}
	for _, r := range routes {
		rec := api.do(t, r.method, r.path, map[string]string{"reason": "x"}, user)
		assert.Equal(t, http.StatusForbidden, rec.Code, r.path)
		assert.JSONEq(t, `{"error":"acesso restrito a administradores"}`, rec.Body.String())
		assert.Equal(t, http.StatusUnauthorized, api.do(t, r.method, r.path, nil, "").Code, r.path)
	}
}

type historyPage struct {
	Items    []domain.AdminAction `json:"items"`
	HasMore  bool                 `json:"has_more"`
	PageSize int                  `json:"page_size"`
}

// Critérios 4 e 5: a remoção aparece no histórico com quem fez, motivo e título.
func TestAdminRoutes_RemoveShowsInHistory(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	admin := api.signUpAdmin(t, "admin@example.com")
	other := api.signUpAdmin(t, "outra@example.com")
	l := api.createListing(t, owner, validListingBody())

	rec := api.do(t, http.MethodPost, "/admin/listings/"+l.ID.String()+"/remove", map[string]string{"reason": "Golpe"}, admin)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	last := api.mailer.Sent[len(api.mailer.Sent)-1]
	assert.Equal(t, "listing_removed", last.Kind, "o dono continua recebendo o e-mail")
	assert.Equal(t, "dono@example.com", last.To)

	rec = api.do(t, http.MethodGet, "/admin/actions", nil, other)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	page := decodeBody[historyPage](t, rec)
	require.Len(t, page.Items, 1)
	assert.False(t, page.HasMore)
	assert.Equal(t, service.PageSize, page.PageSize)
	got := page.Items[0]
	require.NotNil(t, got.AdminEmail)
	assert.Equal(t, "admin@example.com", *got.AdminEmail)
	require.NotNil(t, got.AdminName)
	assert.Equal(t, "Maria", *got.AdminName)
	assert.Equal(t, domain.ActionRemoveListing, got.Action)
	assert.Equal(t, domain.TargetListing, got.TargetType)
	assert.Equal(t, l.ID, *got.TargetID)
	assert.Equal(t, "Golpe", got.Reason)
	assert.Equal(t, "Sofá 3 lugares", got.TargetLabel)
	assert.WithinDuration(t, time.Now(), got.CreatedAt, time.Minute)

	// Campos em snake_case.
	raw := decodeBody[struct {
		Items []map[string]any `json:"items"`
	}](t, rec)
	for _, k := range []string{"id", "admin_id", "admin_name", "admin_email", "action", "target_type", "target_id", "reason", "target_label", "created_at"} {
		assert.Contains(t, raw.Items[0], k)
	}

	// Filtros pela query.
	adminID := *got.AdminID
	today := time.Now().In(time.FixedZone("BRT", -3*3600)).Format("2006-01-02")
	for _, q := range []string{
		"?admin_id=" + adminID.String(), "?action=remove_listing", "?from=" + today + "&to=" + today, "?page=1",
	} {
		rec = api.do(t, http.MethodGet, "/admin/actions"+q, nil, other)
		require.Equal(t, http.StatusOK, rec.Code, q)
		assert.Len(t, decodeBody[historyPage](t, rec).Items, 1, q)
	}
	rec = api.do(t, http.MethodGet, "/admin/actions?admin_id="+uuid.NewString(), nil, other)
	assert.Empty(t, decodeBody[historyPage](t, rec).Items)
}

func TestAdminRoutes_HistoryEmptyIsList(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	rec := api.do(t, http.MethodGet, "/admin/actions", nil, admin)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"items":[],"has_more":false,"page_size":20}`, rec.Body.String())
}

func TestAdminRoutes_HistoryInvalidFilters(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	cases := map[string]string{
		"?admin_id=abc":                  "admin_id",
		"?action=apagar":                 "action",
		"?from=ontem":                    "from",
		"?to=2026-02-30":                 "to",
		"?from=2026-08-02&to=2026-08-01": "to",
	}
	for q, field := range cases {
		rec := api.do(t, http.MethodGet, "/admin/actions"+q, nil, admin)
		require.Equal(t, http.StatusBadRequest, rec.Code, q)
		assert.Equal(t, field, decodeBody[map[string]string](t, rec)["field"], q)
	}
}

// Critério 5: não existe rota para apagar nem editar registros.
func TestAdminRoutes_HistoryIsReadOnly(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	admin := api.signUpAdmin(t, "admin@example.com")
	l := api.createListing(t, owner, validListingBody())
	require.Equal(t, http.StatusNoContent,
		api.do(t, http.MethodPost, "/admin/listings/"+l.ID.String()+"/remove", map[string]string{"reason": "Golpe"}, admin).Code)
	id := api.actions.All()[0].ID.String()

	for _, m := range []string{http.MethodDelete, http.MethodPatch, http.MethodPut, http.MethodPost} {
		assert.Equal(t, http.StatusNotFound, api.do(t, m, "/admin/actions/"+id, map[string]string{}, admin).Code, m)
	}
	for _, m := range []string{http.MethodDelete, http.MethodPatch, http.MethodPut, http.MethodPost} {
		code := api.do(t, m, "/admin/actions", map[string]string{}, admin).Code
		assert.Contains(t, []int{http.StatusNotFound, http.StatusMethodNotAllowed}, code, m)
	}
	assert.Len(t, api.actions.All(), 1)
}
