package router_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// lastConfirmToken é o token do último e-mail de confirmação enviado.
func (a *testAPI) lastConfirmToken(t *testing.T) string {
	t.Helper()
	require.NotEmpty(t, a.mailer.Sent)
	last := a.mailer.Sent[len(a.mailer.Sent)-1]
	require.Equal(t, "email_confirmation", last.Kind)
	u, err := url.Parse(last.Detail)
	require.NoError(t, err)
	return u.Query().Get("token")
}

func (a *testAPI) emailConfirmed(t *testing.T, token string) any {
	t.Helper()
	rec := a.do(t, http.MethodGet, "/me", nil, token)
	require.Equal(t, http.StatusOK, rec.Code)
	return decodeBody[map[string]any](t, rec)["email_confirmed"]
}

func TestEmailConfirmation_RegisterSendsLinkAndMeShowsFlag(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUpUnconfirmed(t, "conf@example.com")

	require.Len(t, api.mailer.Sent, 1)
	assert.Equal(t, "conf@example.com", api.mailer.Sent[0].To)
	assert.True(t, strings.HasPrefix(api.mailer.Sent[0].Detail, testAppURL+"/confirm-email?token="))
	assert.Equal(t, false, api.emailConfirmed(t, token))
}

func TestEmailConfirmation_ConfirmOnce(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUpUnconfirmed(t, "once@example.com")
	link := api.lastConfirmToken(t)

	rec := api.do(t, http.MethodPost, "/auth/confirm-email", map[string]string{"token": link}, "")
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	assert.Equal(t, true, api.emailConfirmed(t, token))

	rec = api.do(t, http.MethodPost, "/auth/confirm-email", map[string]string{"token": link}, "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "link de confirmação inválido, expirado ou já usado; peça um novo", decodeBody[map[string]string](t, rec)["error"])
}

func TestEmailConfirmation_InvalidAndExpired400(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUpUnconfirmed(t, "exp@example.com")
	link := api.lastConfirmToken(t)

	rec := api.do(t, http.MethodPost, "/auth/confirm-email", map[string]string{"token": "lixo"}, "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	rec = api.do(t, http.MethodPost, "/auth/confirm-email", map[string]string{}, "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	later := time.Now().Add(24*time.Hour + time.Minute)
	api.auth.Now = func() time.Time { return later }
	rec = api.do(t, http.MethodPost, "/auth/confirm-email", map[string]string{"token": link}, "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	api.auth.Now = time.Now
	assert.Equal(t, false, api.emailConfirmed(t, token))
}

func TestEmailConfirmation_Resend(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUpUnconfirmed(t, "re@example.com")
	old := api.lastConfirmToken(t)

	assert.Equal(t, http.StatusUnauthorized, api.do(t, http.MethodPost, "/auth/resend-confirmation", nil, "").Code)

	rec := api.do(t, http.MethodPost, "/auth/resend-confirmation", nil, token)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, "aguarde 1 minuto antes de pedir um novo link", decodeBody[map[string]string](t, rec)["error"])
	assert.Equal(t, "60", rec.Header().Get("Retry-After"), "todo 429 diz quando tentar de novo")

	later := time.Now().Add(2 * time.Minute)
	api.auth.Now = func() time.Time { return later }
	rec = api.do(t, http.MethodPost, "/auth/resend-confirmation", nil, token)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	require.Len(t, api.mailer.Sent, 2)
	fresh := api.lastConfirmToken(t)

	rec = api.do(t, http.MethodPost, "/auth/confirm-email", map[string]string{"token": old}, "")
	assert.Equal(t, http.StatusBadRequest, rec.Code, "o link anterior foi invalidado")
	rec = api.do(t, http.MethodPost, "/auth/confirm-email", map[string]string{"token": fresh}, "")
	assert.Equal(t, http.StatusNoContent, rec.Code)

	evenLater := later.Add(2 * time.Minute) // ainda dentro dos 15 min do access token
	api.auth.Now = func() time.Time { return evenLater }
	rec = api.do(t, http.MethodPost, "/auth/resend-confirmation", nil, token)
	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, "e-mail já confirmado", decodeBody[map[string]string](t, rec)["error"])
}

const confirmToPublish = "Confirme seu e-mail para anunciar"

// feedContacts cria, de um dono confirmado do Parque Cecap, um anúncio de cada visibilidade e
// devolve os itens do feed visto com token, pela visibilidade.
func (a *testAPI) feedContacts(t *testing.T, owner, token string) map[string]map[string]any {
	t.Helper()
	if owner != "" {
		for _, v := range []string{"registered", "neighborhood_only"} {
			body := validListingBody()
			body["contact_visibility"] = v
			a.createListing(t, owner, body)
		}
	}
	feed := decodeBody[map[string]any](t, a.do(t, http.MethodGet, "/listings", nil, token))
	got := map[string]map[string]any{}
	for _, it := range feed["items"].([]any) {
		item := it.(map[string]any)
		got[item["contact_visibility"].(string)] = item
	}
	require.Len(t, got, 2)
	return got
}

func TestUnconfirmed_IsVisitorUntilConfirmedWithoutNewLogin(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	token, _ := api.signUpUnconfirmed(t, "novo@example.com")
	link := api.lastConfirmToken(t)

	got := api.feedContacts(t, owner, token)
	for _, v := range []string{"registered", "neighborhood_only"} {
		assert.NotContains(t, got[v], "contact_phone", v)
		assert.Equal(t, "email_unconfirmed", got[v]["contact_hidden_reason"], v)
		assert.Equal(t, "Sofá 3 lugares", got[v]["title"], v+": o anúncio aparece inteiro")
	}

	rec := api.do(t, http.MethodPost, "/listings", validListingBody(), token)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, confirmToPublish, decodeBody[map[string]string](t, rec)["error"])
	assert.NotContains(t, decodeBody[map[string]any](t, rec), "code", "só o 403 de conta suspensa leva code")
	me := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, token))
	assert.Equal(t, confirmToPublish, me["publish_refusal"])

	rec = api.do(t, http.MethodPost, "/auth/confirm-email", map[string]string{"token": link}, "")
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())

	// O mesmo token: a confirmação é lida do banco a cada requisição.
	got = api.feedContacts(t, "", token)
	for _, v := range []string{"registered", "neighborhood_only"} {
		assert.NotContains(t, got[v], "contact_phone", v, "o feed nunca traz contato")
		assert.NotContains(t, got[v], "contact_hidden_reason", v)
	}
	api.createListing(t, token, validListingBody())
	me = decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, token))
	assert.NotContains(t, me, "publish_refusal")
}

// Para outro bairro, confirmar não resolveria o "só do meu bairro": o motivo continua
// sendo o bairro. Qualquer bairro publica: o que falta é só confirmar.
func TestUnconfirmed_OtherNeighborhoodKeepsNeighborhoodReason(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	barros, _ := api.signUpUnconfirmedIn(t, "sat@example.com", cepBarros)
	other, _ := api.signUpUnconfirmedIn(t, "fora@example.com", cepOther)

	got := api.feedContacts(t, owner, barros)
	assert.Equal(t, "email_unconfirmed", got["registered"]["contact_hidden_reason"])
	assert.Equal(t, "neighborhood_only", got["neighborhood_only"]["contact_hidden_reason"])
	me := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, barros))
	assert.Equal(t, confirmToPublish, me["publish_refusal"])

	got = api.feedContacts(t, "", other)
	assert.Equal(t, "neighborhood_only", got["neighborhood_only"]["contact_hidden_reason"])
	me = decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, other))
	assert.Equal(t, confirmToPublish, me["publish_refusal"], "qualquer bairro publica: falta só confirmar")
	rec := api.do(t, http.MethodPost, "/listings", validListingBody(), other)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, confirmToPublish, decodeBody[map[string]string](t, rec)["error"])
}

// Quem não confirmou não mantém anúncio no ar (renovar, reativar, fotos), mas pausa,
// marca como vendido, apaga e continua vendo o próprio contato.
func TestUnconfirmedOwner_CanWindDownButNotKeepListingAlive(t *testing.T) {
	api := newTestAPI(t)
	token, id := api.signUpUnconfirmed(t, "antigo@example.com")
	l := domain.Listing{
		ID: uuid.New(), UserID: id, Title: "Anúncio antigo", Category: domain.CategoryGiveaway,
		Photos: []string{}, ContactPhone: ptr("11977776666"), ContactVisibility: domain.ContactNeighborhoodOnly,
		Status: domain.ListingActive, ExpiresAt: time.Now().Add(24 * time.Hour), CreatedAt: time.Now(),
	}
	require.NoError(t, api.listings.Create(context.Background(), l))
	path := "/listings/" + l.ID.String()
	refused := func(rec *httptest.ResponseRecorder, what string) {
		t.Helper()
		assert.Equal(t, http.StatusForbidden, rec.Code, what)
		assert.Equal(t, confirmToPublish, decodeBody[map[string]string](t, rec)["error"], what)
	}

	own := decodeBody[map[string]any](t, api.do(t, http.MethodGet, path, nil, token))
	assert.Equal(t, "11977776666", own["contact_phone"], "o dono vê o próprio contato")

	refused(api.do(t, http.MethodPatch, path+"/renew", nil, token), "renovar")
	png := tinyPNG()
	refused(api.upload(t, path+"/photos", "photos", [][]byte{png}, token), "enviar fotos")
	assert.Empty(t, api.files.Keys())

	rec := api.do(t, http.MethodPatch, path+"/status", map[string]string{"status": "paused"}, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	refused(api.do(t, http.MethodPatch, path+"/status", map[string]string{"status": "active"}, token), "reativar")
	rec = api.do(t, http.MethodPatch, path+"/status", map[string]string{"status": "sold"}, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusNoContent, api.do(t, http.MethodDelete, path, nil, token).Code)
}

func ptr[T any](v T) *T { return &v }
