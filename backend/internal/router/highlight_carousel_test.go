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

func (a *testAPI) carousel(t *testing.T, token string) []domain.HighlightBanner {
	t.Helper()
	rec := a.do(t, http.MethodGet, "/highlights/carousel", nil, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return decodeBody[struct {
		Items []domain.HighlightBanner `json:"items"`
	}](t, rec).Items
}

func bannerIDs(items []domain.HighlightBanner) []uuid.UUID {
	out := []uuid.UUID{}
	for _, b := range items {
		out = append(out, b.ID)
	}
	return out
}

// Visitante vê todos os aprovados; quem tem conta vê o próprio bairro e os vizinhos diretos
// (Cecap–Barros), não o de uma vila sem fronteira. A resposta não traz quem pediu.
func TestHighlightCarouselRoute_ScopeByAccountAndNoOwnerData(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	cecap, _ := api.signUp(t, "cecap@example.com")
	miriam, _ := api.signUpIn(t, "miriam@example.com", cepOther)
	hCecap := api.approveHighlight(t, cecap, admin)
	hMiriam := api.approveHighlight(t, miriam, admin)
	pending := api.pendingHighlight(t, cecap)
	barros, _ := api.signUpIn(t, "barros@example.com", cepBarros)

	rec := api.do(t, http.MethodGet, "/highlights/carousel", nil, "")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.ElementsMatch(t, []uuid.UUID{hCecap, hMiriam}, bannerIDs(api.carousel(t, "")))
	body := strings.ToLower(rec.Body.String())
	for _, k := range []string{"email", "phone", "whatsapp", "cep\"", "user_id", "status", "cecap@example.com", "link_url"} {
		assert.NotContains(t, body, k)
	}
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))

	assert.Equal(t, []uuid.UUID{hMiriam}, bannerIDs(api.carousel(t, miriam)))
	assert.Equal(t, []uuid.UUID{hCecap}, bannerIDs(api.carousel(t, barros)), "vizinho direto sim, pendente não")
	assert.NotContains(t, bannerIDs(api.carousel(t, "")), pending.ID)
}

// Conta suspensa: o destaque some, e o token dela vale como visitante (sem 403).
func TestHighlightCarouselRoute_SuspendedOwnerHiddenAndSuspendedTokenIsVisitor(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	cecap, cecapID := api.signUp(t, "cecap@example.com")
	miriam, _ := api.signUpIn(t, "miriam@example.com", cepOther)
	hCecap := api.approveHighlight(t, cecap, admin)
	hMiriam := api.approveHighlight(t, miriam, admin)

	require.Equal(t, http.StatusNoContent, api.do(t, http.MethodPost, suspendPath(cecapID), map[string]string{"reason": "Golpe"}, admin).Code)
	assert.Equal(t, []uuid.UUID{hMiriam}, bannerIDs(api.carousel(t, "")))
	assert.Equal(t, []uuid.UUID{hMiriam}, bannerIDs(api.carousel(t, cecap)), "token suspenso = visitante: vê todos")

	require.Equal(t, http.StatusNoContent, api.do(t, http.MethodPost, reactivatePath(cecapID), nil, admin).Code)
	assert.ElementsMatch(t, []uuid.UUID{hCecap, hMiriam}, bannerIDs(api.carousel(t, "")))
}

// O caminho fixo não é engolido por /highlights/:id.
func TestHighlightCarouselRoute_EmptyListAndRouteCoexistsWithPublicPage(t *testing.T) {
	api := newTestAPI(t)
	assert.Empty(t, api.carousel(t, ""))
	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodGet, "/highlights/"+uuid.New().String(), nil, "").Code)
	assert.Equal(t, http.StatusOK, api.do(t, http.MethodGet, "/highlights/price-notice", nil, "").Code)
}
