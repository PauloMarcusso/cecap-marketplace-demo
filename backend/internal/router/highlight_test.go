package router_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const highlightsPath = "/me/highlights"

func highlightPath(id uuid.UUID, rest ...string) string {
	return highlightsPath + "/" + id.String() + strings.Join(rest, "")
}

func validEventBody() map[string]any {
	return map[string]any{
		"kind": "event", "title": "Show do Zeca Pagodinho", "location": "Clube Recreativo",
		"ticket_price": "R$ 80", "description": "Noite de samba", "link_url": "https://ingressos.example.com/zeca",
		"starts_at": time.Now().Add(30 * 24 * time.Hour).UTC().Format(time.RFC3339),
	}
}

func (a *testAPI) createHighlight(t *testing.T, token string, body map[string]any) domain.Highlight {
	t.Helper()
	rec := a.do(t, http.MethodPost, highlightsPath, body, token)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	return decodeBody[domain.Highlight](t, rec)
}

// readyHighlight cria um evento com a foto de fundo, pronto para enviar.
func (a *testAPI) readyHighlight(t *testing.T, token string) domain.Highlight {
	t.Helper()
	h := a.createHighlight(t, token, validEventBody())
	rec := a.upload(t, highlightPath(h.ID, "/banner"), "photo", [][]byte{tinyPNG()}, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return decodeBody[domain.Highlight](t, rec)
}

func (a *testAPI) submitHighlight(t *testing.T, token string, id uuid.UUID, accept bool) *httptest.ResponseRecorder {
	t.Helper()
	return a.do(t, http.MethodPost, highlightPath(id, "/submit"), map[string]any{"accept_rules": accept}, token)
}

func TestHighlightRoutes_NeedLogin(t *testing.T) {
	api := newTestAPI(t)
	for _, c := range [][2]string{
		{http.MethodGet, highlightsPath}, {http.MethodPost, highlightsPath},
		{http.MethodGet, highlightPath(uuid.New())}, {http.MethodPatch, highlightPath(uuid.New())},
		{http.MethodPost, highlightPath(uuid.New(), "/submit")}, {http.MethodPost, highlightPath(uuid.New(), "/end")},
		{http.MethodDelete, highlightPath(uuid.New())}, {http.MethodPost, highlightPath(uuid.New(), "/banner")},
		{http.MethodPost, highlightPath(uuid.New(), "/photos")}, {http.MethodDelete, highlightPath(uuid.New(), "/photos/0")},
	} {
		assert.Equal(t, http.StatusUnauthorized, api.do(t, c[0], c[1], nil, "").Code, c[0]+" "+c[1])
	}
}

func TestHighlightRoutes_IncompleteProfileIs403NamingTheFirstItem(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUpUnconfirmed(t, "novo@example.com")

	rec := api.do(t, http.MethodPost, highlightsPath, validEventBody(), token)

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.JSONEq(t, `{"error":"Confirme seu e-mail para anunciar"}`, rec.Body.String())
}

func TestHighlightRoutes_FullRequestFlow(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUpIn(t, "dono@example.com", cepBarros)
	body := validEventBody()
	body["neighborhood_id"] = uuid.NewString() // o bairro do cliente é ignorado
	body["phone"] = "11999999999"

	rec := api.do(t, http.MethodPost, highlightsPath, body, token)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	h := decodeBody[domain.Highlight](t, rec)
	assert.Equal(t, domain.HighlightDraft, h.Status)
	require.NotNil(t, h.NeighborhoodName)
	assert.Equal(t, "Vila Barros", *h.NeighborhoodName, "o bairro é o da conta")
	assert.NotContains(t, strings.ToLower(rec.Body.String()), "phone")
	assert.NotContains(t, strings.ToLower(rec.Body.String()), "whatsapp")

	// sem aceite: 400 no campo; com aceite: pendente com data e versão
	rec = api.submitHighlight(t, token, h.ID, false)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "accept_rules", decodeBody[map[string]string](t, rec)["field"])
	rec = api.upload(t, highlightPath(h.ID, "/banner"), "photo", [][]byte{tinyPNG()}, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = api.submitHighlight(t, token, h.ID, true)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	sent := decodeBody[domain.Highlight](t, rec)
	assert.Equal(t, domain.HighlightPending, sent.Status)
	require.NotNil(t, sent.RulesVersion)
	assert.Equal(t, service.HighlightRulesVersion, *sent.RulesVersion)
	assert.NotNil(t, sent.RulesAcceptedAt)

	rec = api.do(t, http.MethodGet, highlightsPath, nil, token)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Len(t, decodeBody[struct{ Items []domain.Highlight }](t, rec).Items, 1)
	rec = api.do(t, http.MethodGet, highlightPath(h.ID), nil, token)
	assert.Equal(t, http.StatusOK, rec.Code)

	rec = api.do(t, http.MethodPost, highlightPath(h.ID, "/end"), nil, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, domain.HighlightEnded, decodeBody[domain.Highlight](t, rec).Status)
	assert.Equal(t, http.StatusConflict, api.do(t, http.MethodPost, highlightPath(h.ID, "/end"), nil, token).Code)
}

func TestHighlightRoutes_ValidationFields(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "dono@example.com")
	cases := map[string]struct {
		edit  func(map[string]any)
		field string
	}{
		"link sem https":  {func(b map[string]any) { b["link_url"] = "http://x.example.com" }, "link_url"},
		"HTTPS maiúsculo": {func(b map[string]any) { b["link_url"] = "HTTPS://x.example.com" }, "link_url"},
		"sem início":      {func(b map[string]any) { delete(b, "starts_at") }, "starts_at"},
		"fim antes":       {func(b map[string]any) { b["ends_at"] = time.Now().Format(time.RFC3339) }, "ends_at"},
		"tipo inválido":   {func(b map[string]any) { b["kind"] = "outro" }, "kind"},
	}
	for name, c := range cases {
		b := validEventBody()
		c.edit(b)
		rec := api.do(t, http.MethodPost, highlightsPath, b, token)
		assert.Equal(t, http.StatusBadRequest, rec.Code, name)
		assert.Equal(t, c.field, decodeBody[map[string]string](t, rec)["field"], name)
	}
}

func TestHighlightRoutes_KindDoesNotChangeAndEditApproved(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "dono@example.com")
	h := api.readyHighlight(t, token)

	b := validEventBody()
	b["kind"] = "promo"
	assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodPatch, highlightPath(h.ID), b, token).Code)

	require.Equal(t, http.StatusOK, api.submitHighlight(t, token, h.ID, true).Code)
	admin := api.signUpAdmin(t, "admin@example.com")
	rec := api.do(t, http.MethodPost, "/admin/highlights/"+h.ID.String()+"/approve", map[string]any{"updated_at": api.seen(t, admin, h.ID)}, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	b = validEventBody()
	b["title"] = "Título novo"
	b["accept_rules"] = true
	rec = api.do(t, http.MethodPatch, highlightPath(h.ID), b, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rev := decodeBody[domain.Highlight](t, rec)
	require.NotNil(t, rev.RevisionOf)
	assert.Equal(t, h.ID, *rev.RevisionOf)

	rec = api.do(t, http.MethodGet, highlightPath(h.ID), nil, token)
	got := decodeBody[domain.Highlight](t, rec)
	assert.Equal(t, domain.HighlightApproved, got.Status)
	assert.Equal(t, "Show do Zeca Pagodinho", got.Title)
	require.NotNil(t, got.Revision)
	assert.Equal(t, "Título novo", got.Revision.Title)

	// fotos do aprovado: 409; apagar o aprovado: 409; a revisão se descarta
	assert.Equal(t, http.StatusConflict, api.upload(t, highlightPath(h.ID, "/photos"), "photos", [][]byte{tinyPNG()}, token).Code)
	assert.Equal(t, http.StatusConflict, api.do(t, http.MethodDelete, highlightPath(h.ID), nil, token).Code)
	assert.Equal(t, http.StatusNoContent, api.do(t, http.MethodDelete, highlightPath(rev.ID), nil, token).Code)
}

func TestHighlightRoutes_DeleteOnlyBeforeLiveAndOthersGet404(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "dono@example.com")
	other, _ := api.signUp(t, "outro@example.com")
	h := api.readyHighlight(t, token)

	for _, r := range [][2]string{
		{http.MethodGet, highlightPath(h.ID)}, {http.MethodPatch, highlightPath(h.ID)},
		{http.MethodPost, highlightPath(h.ID, "/submit")}, {http.MethodPost, highlightPath(h.ID, "/end")},
		{http.MethodDelete, highlightPath(h.ID)}, {http.MethodDelete, highlightPath(h.ID, "/photos/0")},
	} {
		var body any
		if r[0] == http.MethodPatch || r[0] == http.MethodPost {
			body = validEventBody()
		}
		assert.Equal(t, http.StatusNotFound, api.do(t, r[0], r[1], body, other).Code, r[0]+" "+r[1])
	}
	assert.Equal(t, http.StatusNotFound, api.upload(t, highlightPath(h.ID, "/banner"), "photo", [][]byte{tinyPNG()}, other).Code)
	assert.Equal(t, http.StatusNotFound, api.upload(t, highlightPath(h.ID, "/photos"), "photos", [][]byte{tinyPNG()}, other).Code)
	rec := api.do(t, http.MethodGet, highlightsPath, nil, other)
	assert.Empty(t, decodeBody[struct{ Items []domain.Highlight }](t, rec).Items)

	assert.Equal(t, http.StatusNoContent, api.do(t, http.MethodDelete, highlightPath(h.ID), nil, token).Code)
	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodGet, highlightPath(h.ID), nil, token).Code)
}

func TestHighlightRoutes_FakePhotoIs400AndGalleryWorks(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "dono@example.com")
	h := api.createHighlight(t, token, validEventBody())

	rec := api.upload(t, highlightPath(h.ID, "/banner"), "photo", [][]byte{[]byte("não sou imagem")}, token)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "photos", decodeBody[map[string]string](t, rec)["field"])
	rec = api.upload(t, highlightPath(h.ID, "/photos"), "photos", [][]byte{tinyPNG(), []byte("falsa")}, token)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Empty(t, api.files.Keys())

	rec = api.upload(t, highlightPath(h.ID, "/photos"), "photos", [][]byte{tinyPNG(), tinyPNG()}, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := decodeBody[domain.Highlight](t, rec)
	require.Len(t, got.Photos, 2)
	rec = api.do(t, http.MethodDelete, highlightPath(h.ID, "/photos/0?url="+got.Photos[0]), nil, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Len(t, decodeBody[domain.Highlight](t, rec).Photos, 1)
}

// O limite é do envio para aprovação, por usuário; recusas que não enviam não gastam a cota.
func TestRateLimit_HighlightSubmitPerUser(t *testing.T) {
	api := newLimitedAPI(t)
	token, _ := api.signUp(t, "dono@example.com")
	other, _ := api.signUp(t, "outro@example.com")

	h := api.readyHighlight(t, token)
	for i := 0; i < 8; i++ {
		require.Equal(t, http.StatusBadRequest, api.submitHighlight(t, token, h.ID, false).Code, "sem aceite não gasta a cota")
	}
	require.Equal(t, http.StatusOK, api.submitHighlight(t, token, h.ID, true).Code)
	for i := 1; i < 5; i++ {
		x := api.readyHighlight(t, token)
		require.Equal(t, http.StatusOK, api.submitHighlight(t, token, x.ID, true).Code, "envio %d", i+1)
	}
	last := api.readyHighlight(t, token)
	assertLimited(t, api.submitHighlight(t, token, last.ID, true), "3600", limitedHour)
	assert.Equal(t, http.StatusOK, api.submitHighlight(t, other, api.readyHighlight(t, other).ID, true).Code, "outro usuário tem contador próprio")

	api.tick(61 * time.Minute)
	rec := api.do(t, http.MethodPost, "/auth/login", map[string]string{"email": "dono@example.com", "password": "senha123"}, "")
	token = decodeBody[service.TokenPair](t, rec).AccessToken
	assert.Equal(t, http.StatusOK, api.submitHighlight(t, token, last.ID, true).Code, "passada a janela volta")
}

// Editar um aprovado reenvia a versão para aprovação: gasta a mesma cota do envio, e a
// recusa que vem antes de gravar (sem aceite) devolve a vaga.
func TestRateLimit_HighlightEditApprovedSpendsSubmitQuota(t *testing.T) {
	api := newLimitedAPI(t)
	token, _ := api.signUp(t, "dono@example.com")
	admin := api.signUpAdmin(t, "admin@example.com")
	id := api.approveHighlight(t, token, admin) // o envio gastou 1 das 5 vagas

	edit := func(accept bool) *httptest.ResponseRecorder {
		b := validEventBody()
		b["accept_rules"] = accept
		return api.do(t, http.MethodPatch, highlightPath(id), b, token)
	}
	for i := 0; i < 8; i++ {
		require.Equal(t, http.StatusBadRequest, edit(false).Code, "sem aceite não gasta a cota")
	}
	for i := 0; i < 4; i++ {
		require.Equal(t, http.StatusOK, edit(true).Code, "edição %d", i+1)
	}
	assertLimited(t, edit(true), "3600", limitedHour)
	assertLimited(t, api.submitHighlight(t, token, api.readyHighlight(t, token).ID, true), "3600", limitedHour)
}
