package router_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func adminHighlightPath(id uuid.UUID, rest string) string {
	return "/admin/highlights/" + id.String() + rest
}

// pendingHighlight cria e envia um pedido de quem tem o token.
func (a *testAPI) pendingHighlight(t *testing.T, token string) domain.Highlight {
	t.Helper()
	h := a.readyHighlight(t, token)
	rec := a.submitHighlight(t, token, h.ID, true)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return decodeBody[domain.Highlight](t, rec)
}

// seen é o updated_at que o painel mostra do destaque id, como veio no JSON do detalhe.
func (a *testAPI) seen(t *testing.T, admin string, id uuid.UUID) string {
	t.Helper()
	rec := a.do(t, http.MethodGet, adminHighlightPath(id, ""), nil, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	v, ok := decodeBody[map[string]any](t, rec)["updated_at"].(string)
	require.True(t, ok, rec.Body.String())
	return v
}

func TestAdminHighlightRoutes_NonAdminGets403(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "dono@example.com")
	h := api.pendingHighlight(t, token)
	for _, c := range [][2]string{
		{http.MethodGet, "/admin/highlights"}, {http.MethodGet, adminHighlightPath(h.ID, "")},
		{http.MethodPost, adminHighlightPath(h.ID, "/approve")}, {http.MethodPost, adminHighlightPath(h.ID, "/reject")},
		{http.MethodPost, adminHighlightPath(h.ID, "/remove")}, {http.MethodPost, "/admin/highlights/price-notice"},
	} {
		assert.Equal(t, http.StatusForbidden, api.do(t, c[0], c[1], map[string]any{"reason": "x", "mode": "free", "text": "x"}, token).Code, c[0]+" "+c[1])
		assert.Equal(t, http.StatusUnauthorized, api.do(t, c[0], c[1], nil, "").Code, c[0]+" "+c[1])
	}
	rec := api.do(t, http.MethodGet, highlightPath(h.ID), nil, token)
	assert.Equal(t, domain.HighlightPending, decodeBody[domain.Highlight](t, rec).Status, "nada mudou")
}

func TestAdminHighlightRoutes_QueueApproveRejectRemove(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	admin := api.signUpAdmin(t, "admin@example.com")
	a := api.pendingHighlight(t, owner)
	b := api.pendingHighlight(t, owner)

	rec := api.do(t, http.MethodGet, "/admin/highlights", nil, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	queue := decodeBody[struct{ Items []service.AdminHighlight }](t, rec).Items
	require.Len(t, queue, 2)
	assert.Equal(t, "dono@example.com", queue[0].Owner.Email)
	assert.NotContains(t, strings.ToLower(rec.Body.String()), "phone")
	assert.NotContains(t, strings.ToLower(rec.Body.String()), "whatsapp")

	seenA := api.seen(t, admin, a.ID)
	rec = api.do(t, http.MethodPost, adminHighlightPath(a.ID, "/approve"), map[string]any{"updated_at": seenA}, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, domain.HighlightApproved, decodeBody[domain.Highlight](t, rec).Status)
	assert.Equal(t, http.StatusConflict, api.do(t, http.MethodPost, adminHighlightPath(a.ID, "/approve"), map[string]any{"updated_at": seenA}, admin).Code)

	// recusar exige motivo
	rec = api.do(t, http.MethodPost, adminHighlightPath(b.ID, "/reject"), nil, admin)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "reason", decodeBody[map[string]string](t, rec)["field"])
	rec = api.do(t, http.MethodPost, adminHighlightPath(b.ID, "/reject"), map[string]any{"reason": "Foto ilegível", "updated_at": api.seen(t, admin, b.ID)}, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = api.do(t, http.MethodGet, highlightPath(b.ID), nil, owner)
	got := decodeBody[domain.Highlight](t, rec)
	assert.Equal(t, domain.HighlightRejected, got.Status)
	assert.Equal(t, "Foto ilegível", got.RejectionReason, "quem pediu vê o motivo")

	// tirar do ar exige motivo e é definitivo
	assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodPost, adminHighlightPath(a.ID, "/remove"), map[string]any{"reason": " "}, admin).Code)
	rec = api.do(t, http.MethodPost, adminHighlightPath(a.ID, "/remove"), map[string]any{"reason": "Golpe"}, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, domain.HighlightRemoved, decodeBody[domain.Highlight](t, rec).Status)
	assert.Equal(t, http.StatusConflict, api.do(t, http.MethodPost, adminHighlightPath(a.ID, "/remove"), map[string]any{"reason": "Golpe"}, admin).Code)
	b2 := validEventBody()
	b2["accept_rules"] = true
	assert.Equal(t, http.StatusConflict, api.do(t, http.MethodPatch, highlightPath(a.ID), b2, owner).Code)

	// o histórico tem as três ações, com o título
	rec = api.do(t, http.MethodGet, "/admin/actions", nil, admin)
	require.Equal(t, http.StatusOK, rec.Code)
	items := decodeBody[struct{ Items []domain.AdminAction }](t, rec).Items
	require.Len(t, items, 3)
	for _, it := range items {
		assert.Equal(t, domain.TargetHighlight, it.TargetType)
		assert.Equal(t, "Show do Zeca Pagodinho", it.TargetLabel)
	}
	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodGet, adminHighlightPath(uuid.New(), ""), nil, admin).Code)
}

func TestAdminHighlightRoutes_ListApproved(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	admin := api.signUpAdmin(t, "admin@example.com")
	a := api.pendingHighlight(t, owner)
	api.pendingHighlight(t, owner)
	require.Equal(t, http.StatusOK, api.do(t, http.MethodPost, adminHighlightPath(a.ID, "/approve"), map[string]any{"updated_at": api.seen(t, admin, a.ID)}, admin).Code)

	rec := api.do(t, http.MethodGet, "/admin/highlights?status=approved", nil, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	items := decodeBody[struct{ Items []service.AdminHighlight }](t, rec).Items
	require.Len(t, items, 1)
	assert.Equal(t, a.ID, items[0].ID)
	assert.Equal(t, "dono@example.com", items[0].Owner.Email)
	assert.NotContains(t, strings.ToLower(rec.Body.String()), "phone")
	assert.NotContains(t, strings.ToLower(rec.Body.String()), "whatsapp")

	rec = api.do(t, http.MethodGet, "/admin/highlights?status=pending", nil, admin)
	assert.Len(t, decodeBody[struct{ Items []service.AdminHighlight }](t, rec).Items, 1)
	rec = api.do(t, http.MethodGet, "/admin/highlights?status=xis", nil, admin)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "status", decodeBody[map[string]string](t, rec)["field"])
	assert.Equal(t, http.StatusForbidden, api.do(t, http.MethodGet, "/admin/highlights?status=approved", nil, owner).Code)
}

func TestAdminHighlightRoutes_NoSlotIs409(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	for i := 0; i < domain.MaxHighlightsPerNeighborhood; i++ {
		token, _ := api.signUp(t, fmt.Sprintf("dono%d@example.com", i))
		h := api.pendingHighlight(t, token)
		require.Equal(t, http.StatusOK, api.do(t, http.MethodPost, adminHighlightPath(h.ID, "/approve"), map[string]any{"updated_at": api.seen(t, admin, h.ID)}, admin).Code)
	}
	token, _ := api.signUpIn(t, "barros@example.com", cepBarros)
	h := api.pendingHighlight(t, token)

	rec := api.do(t, http.MethodPost, adminHighlightPath(h.ID, "/approve"), map[string]any{"updated_at": api.seen(t, admin, h.ID)}, admin)

	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Contains(t, decodeBody[map[string]string](t, rec)["error"], "Vila Barros")
}

func TestAdminHighlightRoutes_PriceNoticeIsPublicAndSetByTheAdmin(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")

	rec := api.do(t, http.MethodGet, "/highlights/price-notice", nil, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, domain.PriceFree, decodeBody[domain.HighlightPriceNotice](t, rec).Mode)

	rec = api.do(t, http.MethodPost, "/admin/highlights/price-notice", map[string]any{"mode": "negotiable", "text": "Combine o valor comigo"}, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = api.do(t, http.MethodGet, "/highlights/price-notice", nil, "")
	require.Equal(t, http.StatusOK, rec.Code)
	n := decodeBody[domain.HighlightPriceNotice](t, rec)
	assert.Equal(t, domain.PriceNegotiable, n.Mode)
	assert.Equal(t, "Combine o valor comigo", n.Text)

	for _, body := range []map[string]any{
		{"mode": "free", "text": ""},
		{"mode": "free", "text": strings.Repeat("a", service.MaxPriceNoticeText+1)},
		{"mode": "paid", "text": "x"},
	} {
		assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodPost, "/admin/highlights/price-notice", body, admin).Code, body)
	}
}

// Aprovar e recusar levam o updated_at que o painel mostrou: faltando, 400 (updated_at);
// velho (quem pediu editou depois), 409 e nada muda; o atual, passa.
func TestAdminHighlightRoutes_ApproveAndRejectNeedTheSeenVersion(t *testing.T) {
	for _, act := range []string{"/approve", "/reject"} {
		t.Run(act, func(t *testing.T) {
			api := newTestAPI(t)
			owner, _ := api.signUp(t, "dono@example.com")
			admin := api.signUpAdmin(t, "admin@example.com")
			h := api.pendingHighlight(t, owner)

			rec := api.do(t, http.MethodPost, adminHighlightPath(h.ID, act), map[string]any{"reason": "Foto ilegível"}, admin)
			assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Equal(t, "updated_at", decodeBody[map[string]string](t, rec)["field"])

			stale := api.seen(t, admin, h.ID)
			b := validEventBody()
			b["title"] = "Trocado depois"
			require.Equal(t, http.StatusOK, api.do(t, http.MethodPatch, highlightPath(h.ID), b, owner).Code)

			rec = api.do(t, http.MethodPost, adminHighlightPath(h.ID, act), map[string]any{"reason": "Foto ilegível", "updated_at": stale}, admin)
			assert.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
			assert.Equal(t, service.ErrHighlightChanged.Error(), decodeBody[map[string]string](t, rec)["error"])
			rec = api.do(t, http.MethodGet, "/admin/actions", nil, admin)
			require.Equal(t, http.StatusOK, rec.Code)
			assert.Empty(t, decodeBody[struct{ Items []domain.AdminAction }](t, rec).Items)

			rec = api.do(t, http.MethodPost, adminHighlightPath(h.ID, act), map[string]any{"reason": "Foto ilegível", "updated_at": api.seen(t, admin, h.ID)}, admin)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.Equal(t, "Trocado depois", decodeBody[domain.Highlight](t, rec).Title)
		})
	}
}
