package router_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func reportPath(id uuid.UUID) string { return "/listings/" + id.String() + "/reports" }

type reportGroupPage struct {
	Items    []domain.ReportGroup `json:"items"`
	HasMore  bool                 `json:"has_more"`
	PageSize int                  `json:"page_size"`
}

type resolvedPage struct {
	Items    []domain.ResolvedReport `json:"items"`
	HasMore  bool                    `json:"has_more"`
	PageSize int                     `json:"page_size"`
}

func (a *testAPI) report(t *testing.T, id uuid.UUID, reason, details, token string) {
	t.Helper()
	rec := a.do(t, http.MethodPost, reportPath(id), map[string]string{"reason": reason, "details": details}, token)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
}

func (a *testAPI) openCount(t *testing.T, admin string) int {
	t.Helper()
	rec := a.do(t, http.MethodGet, "/admin/reports/open-count", nil, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return decodeBody[map[string]int](t, rec)["open"]
}

// Critério 1: sem conta, 401; sem e-mail confirmado, 403 dizendo por quê; o dono, 403.
func TestReportRoute_WhoCannotReport(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	l := api.createListing(t, owner, validListingBody())
	body := map[string]string{"reason": "golpe"}

	assert.Equal(t, http.StatusUnauthorized, api.do(t, http.MethodPost, reportPath(l.ID), body, "").Code)

	unconfirmed, _ := api.signUpUnconfirmed(t, "nova@example.com")
	rec := api.do(t, http.MethodPost, reportPath(l.ID), body, unconfirmed)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.JSONEq(t, `{"error":"Confirme seu e-mail para denunciar"}`, rec.Body.String())

	rec = api.do(t, http.MethodPost, reportPath(l.ID), body, owner)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.JSONEq(t, `{"error":"Você não pode denunciar o seu próprio anúncio"}`, rec.Body.String())

	other, _ := api.signUp(t, "outra@example.com")
	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodPost, reportPath(uuid.New()), body, other).Code)
	assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodPost, "/listings/abc/reports", body, other).Code)
	assert.Empty(t, api.reports.All())
}

// Critérios 2 e 3: denunciar devolve o agradecimento; os erros de texto e motivo são 400
// com o campo; a repetida é 409 amigável e não duplica.
func TestReportRoute_ReportAndRefusals(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	l := api.createListing(t, owner, validListingBody())
	user, _ := api.signUp(t, "maria@example.com")
	sentBefore := len(api.mailer.Sent)

	cases := []struct {
		body  map[string]string
		field string
	}{
		{map[string]string{"reason": "feio"}, "reason"},
		{map[string]string{}, "reason"},
		{map[string]string{"reason": "outro", "details": "  "}, "details"},
		{map[string]string{"reason": "golpe"}, "details"},
		{map[string]string{"reason": "spam", "details": "   "}, "details"},
		{map[string]string{"reason": "golpe", "details": strings.Repeat("a", 501)}, "details"},
	}
	for _, c := range cases {
		rec := api.do(t, http.MethodPost, reportPath(l.ID), c.body, user)
		require.Equal(t, http.StatusBadRequest, rec.Code, c.body)
		assert.Equal(t, c.field, decodeBody[map[string]string](t, rec)["field"], c.body)
	}

	rec := api.do(t, http.MethodPost, reportPath(l.ID), map[string]string{"reason": "outro", "details": "vende remédio"}, user)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"message":"Obrigado, vamos analisar"}`, rec.Body.String())

	rec = api.do(t, http.MethodPost, reportPath(l.ID), map[string]string{"reason": "spam", "details": "de novo"}, user)
	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.JSONEq(t, `{"error":"Você já denunciou este anúncio. Vamos analisar."}`, rec.Body.String())
	assert.Len(t, api.reports.All(), 1, "não duplica")
	assert.Len(t, api.mailer.Sent, sentBefore, "ninguém é avisado")
	assert.Equal(t, http.StatusOK, api.do(t, http.MethodGet, "/listings/"+l.ID.String(), nil, "").Code,
		"a denúncia não esconde o anúncio")
}

// Critério 4: a fila agrupa por anúncio, com contagem, motivos, dono e quem denunciou
// (nome e e-mail, sem telefone), ordenada por contagem.
func TestReportRoute_AdminQueue(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	one := api.createListing(t, owner, validListingBody())
	two := api.createListing(t, owner, validListingBody())
	ana, _ := api.signUp(t, "ana@example.com")
	bia, _ := api.signUp(t, "bia@example.com")
	api.report(t, one.ID, "golpe", "detalhes", ana)
	api.report(t, two.ID, "golpe", "detalhes", ana)
	api.report(t, two.ID, "ofensivo", "palavrão", bia)
	admin := api.signUpAdmin(t, "admin@example.com")

	rec := api.do(t, http.MethodGet, "/admin/reports", nil, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	page := decodeBody[reportGroupPage](t, rec)
	assert.False(t, page.HasMore)
	assert.Equal(t, service.PageSize, page.PageSize)
	require.Len(t, page.Items, 2)
	g := page.Items[0]
	assert.Equal(t, two.ID, g.Listing.ID, "mais denúncias primeiro")
	assert.Equal(t, 2, g.Count)
	assert.Equal(t, map[domain.ReportReason]int{domain.ReasonScam: 1, domain.ReasonOffensive: 1}, g.ByReason)
	assert.Equal(t, "dono@example.com", g.Listing.Owner.Email)
	require.Len(t, g.Reports, 2)
	assert.Equal(t, "ana@example.com", g.Reports[0].Reporter.Email)
	assert.Equal(t, "bia@example.com", g.Reports[1].Reporter.Email)
	assert.Equal(t, "palavrão", g.Reports[1].Details)
	assert.Equal(t, one.ID, page.Items[1].Listing.ID)

	assert.NotContains(t, rec.Body.String(), "11988880000", "o telefone do perfil não aparece")
	assert.NotContains(t, rec.Body.String(), "11977776666", "nem o do anúncio")
	raw := decodeBody[struct {
		Items []map[string]any `json:"items"`
	}](t, rec)
	assert.ElementsMatch(t, []string{"listing", "count", "by_reason", "oldest_at", "reports"}, keys(raw.Items[0]))
	assert.ElementsMatch(t, []string{"id", "title", "status", "owner", "photo"}, keys(raw.Items[0]["listing"].(map[string]any)))

	assert.Equal(t, http.StatusOK, api.do(t, http.MethodGet, "/admin/reports?status=open&page=2", nil, admin).Code)
	rec = api.do(t, http.MethodGet, "/admin/reports?status=fechada", nil, admin)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "status", decodeBody[map[string]string](t, rec)["field"])
	assert.Equal(t, 3, api.openCount(t, admin))
}

// Critério 5: arquivar resolve como improcedentes com a nota e vai para o histórico;
// remover resolve como procedentes. Critério 6: as resolvidas aparecem com o filtro, e o
// contador e a visão geral só contam as abertas.
func TestReportRoute_ArchiveRemoveAndResolved(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	kept := api.createListing(t, owner, validListingBody())
	removed := api.createListing(t, owner, validListingBody())
	ana, _ := api.signUp(t, "ana@example.com")
	api.report(t, kept.ID, "spam", "detalhes", ana)
	api.report(t, removed.ID, "golpe", "detalhes", ana)
	admin := api.signUpAdmin(t, "admin@example.com")
	require.Equal(t, 2, api.openCount(t, admin))

	rec := api.do(t, http.MethodPost, "/admin/listings/"+kept.ID.String()+"/reports/archive",
		map[string]string{"note": "Anúncio normal"}, admin)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusOK, api.do(t, http.MethodGet, "/listings/"+kept.ID.String(), nil, "").Code,
		"arquivar não mexe no anúncio")

	rec = api.do(t, http.MethodPost, "/admin/listings/"+kept.ID.String()+"/reports/archive", nil, admin)
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.JSONEq(t, `{"error":"Este anúncio não tem denúncias abertas"}`, rec.Body.String())

	rec = api.do(t, http.MethodPost, "/admin/listings/"+removed.ID.String()+"/remove", map[string]string{"reason": "Golpe"}, admin)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())

	assert.Equal(t, 0, api.openCount(t, admin))
	rec = api.do(t, http.MethodGet, "/admin/reports", nil, admin)
	assert.Empty(t, decodeBody[reportGroupPage](t, rec).Items)

	rec = api.do(t, http.MethodGet, "/admin/reports?status=resolved", nil, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	all := decodeBody[resolvedPage](t, rec).Items
	require.Len(t, all, 2)
	assert.Equal(t, domain.ReportUpheld, all[0].Status, "a resolvida mais recente primeiro")
	assert.Nil(t, all[0].ListingID)
	assert.Equal(t, "Sofá 3 lugares", all[0].ListingTitle)
	assert.Equal(t, "Golpe", all[0].ResolutionNote)
	assert.Equal(t, domain.ReportDismissed, all[1].Status)
	assert.Equal(t, "Anúncio normal", all[1].ResolutionNote)
	require.NotNil(t, all[1].ResolvedBy)
	assert.Equal(t, "admin@example.com", all[1].ResolvedBy.Email)
	assert.Equal(t, "ana@example.com", all[1].Reporter.Email)
	raw := decodeBody[struct {
		Items []map[string]any `json:"items"`
	}](t, rec)
	assert.ElementsMatch(t, []string{"id", "listing_id", "listing_title", "reason", "details", "created_at",
		"listing_owner", "reporter", "status", "resolved_at", "resolved_by", "resolution_note"}, keys(raw.Items[0]))
	require.NotNil(t, all[0].ListingOwner)
	assert.Equal(t, "dono@example.com", all[0].ListingOwner.Email)

	for status, want := range map[string]domain.ReportStatus{"procedente": domain.ReportUpheld, "improcedente": domain.ReportDismissed} {
		rec = api.do(t, http.MethodGet, "/admin/reports?status="+status, nil, admin)
		items := decodeBody[resolvedPage](t, rec).Items
		require.Len(t, items, 1, status)
		assert.Equal(t, want, items[0].Status)
	}

	rec = api.do(t, http.MethodGet, "/admin/actions?action=archive_reports", nil, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	history := decodeBody[historyPage](t, rec).Items
	require.Len(t, history, 1)
	assert.Equal(t, "Anúncio normal", history[0].Reason)
	assert.Equal(t, "Sofá 3 lugares", history[0].TargetLabel)
	require.NotNil(t, history[0].TargetID)
	assert.Equal(t, kept.ID, *history[0].TargetID)

	// A mesma pessoa pode denunciar de novo depois de arquivada.
	api.report(t, kept.ID, "spam", "detalhes", ana)
	rec = api.do(t, http.MethodGet, "/admin/overview", nil, admin)
	assert.Equal(t, 1, decodeBody[overviewBody](t, rec).Reports.Open)
	assert.Equal(t, 1, api.openCount(t, admin))
}

// O dono apagar um anúncio denunciado não apaga as denúncias: elas saem da fila como
// apagado_pelo_dono e ficam no histórico com quem anunciou, sem admin em resolved_by.
func TestReportRoute_OwnerDeletionKeepsHistory(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	l := api.createListing(t, owner, validListingBody())
	ana, _ := api.signUp(t, "ana@example.com")
	api.report(t, l.ID, "golpe", "detalhes", ana)
	admin := api.signUpAdmin(t, "admin@example.com")

	rec := api.do(t, http.MethodDelete, "/listings/"+l.ID.String(), nil, owner)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())

	assert.Equal(t, 0, api.openCount(t, admin))
	rec = api.do(t, http.MethodGet, "/admin/reports?status=apagado_pelo_dono", nil, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	items := decodeBody[resolvedPage](t, rec).Items
	require.Len(t, items, 1)
	assert.Equal(t, domain.ReportOwnerDeleted, items[0].Status)
	assert.Nil(t, items[0].ListingID)
	assert.Nil(t, items[0].ResolvedBy)
	require.NotNil(t, items[0].ListingOwner)
	assert.Equal(t, "dono@example.com", items[0].ListingOwner.Email)
	assert.Equal(t, "ana@example.com", items[0].Reporter.Email)
}

// As rotas de denúncia do admin: usuário comum recebe 403; sem token, 401.
func TestReportRoute_AdminRoutesForbiddenForCommonUser(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	l := api.createListing(t, owner, validListingBody())
	user, _ := api.signUp(t, "maria@example.com")
	api.report(t, l.ID, "golpe", "detalhes", user)
	routes := []struct{ method, path string }{
		{http.MethodGet, "/admin/reports"},
		{http.MethodGet, "/admin/reports/open-count"},
		{http.MethodPost, "/admin/listings/" + l.ID.String() + "/reports/archive"},
	}
	for _, r := range routes {
		rec := api.do(t, r.method, r.path, nil, user)
		assert.Equal(t, http.StatusForbidden, rec.Code, r.path)
		assert.Equal(t, http.StatusUnauthorized, api.do(t, r.method, r.path, nil, "").Code, r.path)
	}
	admin := api.signUpAdmin(t, "admin@example.com")
	assert.Equal(t, 1, api.openCount(t, admin), "nada foi arquivado")
}

// A nota de arquivar é opcional: corpo vazio sem Content-Length (chunked) vale como sem
// nota; JSON quebrado continua 400.
func TestReportRoute_ArchiveEmptyChunkedBody(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	l := api.createListing(t, owner, validListingBody())
	ana, _ := api.signUp(t, "ana@example.com")
	api.report(t, l.ID, "spam", "detalhes", ana)
	admin := api.signUpAdmin(t, "admin@example.com")
	path := "/admin/listings/" + l.ID.String() + "/reports/archive"

	rec := api.doWith(t, http.MethodPost, path, nil, admin, func(r *http.Request) {
		r.Body = io.NopCloser(strings.NewReader("{"))
		r.ContentLength = -1
	})
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	rec = api.doWith(t, http.MethodPost, path, nil, admin, func(r *http.Request) {
		r.Body = io.NopCloser(strings.NewReader(""))
		r.ContentLength = -1
	})
	assert.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	assert.Equal(t, 0, api.openCount(t, admin))
}

// As duas listas da pessoa logada: sem conta 401; "feitas" só as dela; "recebidas" só as
// procedentes, sem quem denunciou nem detalhes.
func TestReportRoute_MadeAndReceived(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	upheld := api.createListing(t, owner, validListingBody())
	open := api.createListing(t, owner, validListingBody())
	ana, _ := api.signUp(t, "ana@example.com")
	bia, _ := api.signUp(t, "bia@example.com")
	api.report(t, upheld.ID, "golpe", "texto da ana", ana)
	api.report(t, open.ID, "spam", "texto da ana 2", ana)
	api.report(t, upheld.ID, "ofensivo", "texto da bia", bia)
	admin := api.signUpAdmin(t, "admin@example.com")
	rec := api.do(t, http.MethodPost, "/admin/listings/"+upheld.ID.String()+"/remove", map[string]string{"reason": "Golpe"}, admin)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())

	for _, p := range []string{"/me/reports/made", "/me/reports/received"} {
		assert.Equal(t, http.StatusUnauthorized, api.do(t, http.MethodGet, p, nil, "").Code, p)
	}

	rec = api.do(t, http.MethodGet, "/me/reports/made", nil, ana)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	made := decodeBody[struct {
		Items []domain.MadeReport `json:"items"`
	}](t, rec)
	require.Len(t, made.Items, 2)
	for _, m := range made.Items {
		assert.Contains(t, m.Details, "texto da ana")
	}
	assert.NotContains(t, rec.Body.String(), "texto da bia")

	rec = api.do(t, http.MethodGet, "/me/reports/received", nil, owner)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	recv := decodeBody[struct {
		Items []domain.ReceivedReport `json:"items"`
	}](t, rec)
	require.Len(t, recv.Items, 2, "as duas procedentes sobre o anúncio removido; a aberta não aparece")
	for _, s := range []string{"texto da", "reporter", "ana@", "bia@", "details", "Maria"} {
		assert.NotContains(t, rec.Body.String(), s)
	}

	rec = api.do(t, http.MethodGet, "/me/reports/received", nil, ana)
	assert.Empty(t, decodeBody[struct {
		Items []domain.ReceivedReport `json:"items"`
	}](t, rec).Items, "outra conta não vê nada")
}

// Conta suspensa: 403 como nas outras rotas autenticadas.
func TestReportRoute_MadeAndReceivedSuspended(t *testing.T) {
	api := newTestAPI(t)
	tok, id := api.signUp(t, "sus@example.com")
	admin := api.signUpAdmin(t, "admin@example.com")
	require.Equal(t, http.StatusNoContent, api.do(t, http.MethodPost, suspendPath(id), map[string]string{"reason": "Golpe"}, admin).Code)
	for _, p := range []string{"/me/reports/made", "/me/reports/received"} {
		assert.Equal(t, http.StatusForbidden, api.do(t, http.MethodGet, p, nil, tok).Code, p)
	}
}
