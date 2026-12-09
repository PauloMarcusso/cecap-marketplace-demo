package router_test

import (
	"net/http"
	"strings"
	"testing"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func publicHighlightPath(id uuid.UUID) string { return "/highlights/" + id.String() }

// approveHighlight cria, envia e aprova um destaque; devolve o ID.
func (a *testAPI) approveHighlight(t *testing.T, owner, admin string) uuid.UUID {
	t.Helper()
	h := a.pendingHighlight(t, owner)
	rec := a.do(t, http.MethodPost, adminHighlightPath(h.ID, "/approve"), map[string]any{"updated_at": a.seen(t, admin, h.ID)}, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return h.ID
}

// A página pública do destaque aprovado abre sem conta e nunca traz quem pediu; o que não
// está aprovado dá 404, e um id que não é UUID também.
func TestHighlightPublicRoute_VisitorSeesApprovedAndNothingOfTheOwner(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	admin := api.signUpAdmin(t, "admin@example.com")
	pending := api.pendingHighlight(t, owner)
	id := api.approveHighlight(t, owner, admin)

	rec := api.do(t, http.MethodGet, publicHighlightPath(id), nil, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := decodeBody[domain.HighlightPublic](t, rec)
	assert.Equal(t, id, got.ID)
	assert.True(t, got.Sponsored)
	assert.Equal(t, "Show do Zeca Pagodinho", got.Title)
	assert.NotNil(t, got.NeighborhoodName)
	body := strings.ToLower(rec.Body.String())
	for _, k := range []string{"email", "phone", "whatsapp", "address", "cep", "dono@example.com", "user_id", "status"} {
		assert.NotContains(t, body, k)
	}
	assert.Equal(t, http.StatusOK, api.do(t, http.MethodGet, publicHighlightPath(id), nil, owner).Code, "com conta também")

	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodGet, publicHighlightPath(pending.ID), nil, "").Code)
	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodGet, publicHighlightPath(uuid.New()), nil, "").Code)
	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodGet, "/highlights/nao-e-id", nil, "").Code)
	assert.Equal(t, http.StatusOK, api.do(t, http.MethodGet, "/highlights/price-notice", nil, "").Code, "a rota do aviso segue de pé")
}

// Suspender a conta esconde o destaque (404) sem mudar o status; reativar mostra de novo.
func TestHighlightPublicRoute_SuspendedOwnerIs404UntilReactivated(t *testing.T) {
	api := newTestAPI(t)
	owner, ownerID := api.signUp(t, "dono@example.com")
	admin := api.signUpAdmin(t, "admin@example.com")
	id := api.approveHighlight(t, owner, admin)

	require.Equal(t, http.StatusNoContent, api.do(t, http.MethodPost, suspendPath(ownerID), map[string]string{"reason": "Golpe"}, admin).Code)
	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodGet, publicHighlightPath(id), nil, "").Code)
	rec := api.do(t, http.MethodGet, adminHighlightPath(id, ""), nil, admin)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"status":"approved"`)

	require.Equal(t, http.StatusNoContent, api.do(t, http.MethodPost, reactivatePath(ownerID), nil, admin).Code)
	assert.Equal(t, http.StatusOK, api.do(t, http.MethodGet, publicHighlightPath(id), nil, "").Code)
}
