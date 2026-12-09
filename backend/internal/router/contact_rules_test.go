package router_test

import (
	"net/http"
	"strings"
	"testing"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Regras de telefone, nome e complemento (história #126) pela API.

const phoneMsg = "informe o telefone com DDD (10 ou 11 dígitos)"

func badField(t *testing.T, code int, body map[string]string, field, msg string, what string) {
	t.Helper()
	assert.Equal(t, http.StatusBadRequest, code, what)
	assert.Equal(t, field, body["field"], what)
	assert.Equal(t, msg, body["error"], what)
}

func TestRegisterRoute_PhoneNameAndComplementRules(t *testing.T) {
	cases := map[string]struct {
		edit  func(map[string]any)
		field string
		msg   string
	}{
		"telefone com 1 dígito":   {func(b map[string]any) { b["phone"] = "1" }, "phone", phoneMsg},
		"telefone com 7 dígitos":  {func(b map[string]any) { b["phone"] = "1199999" }, "phone", phoneMsg},
		"telefone com 12 dígitos": {func(b map[string]any) { b["phone"] = "111133334444" }, "phone", phoneMsg},
		"WhatsApp fora da regra":  {func(b map[string]any) { b["whatsapp"] = "1199999" }, "whatsapp", phoneMsg},
		"nome com 1 caractere":    {func(b map[string]any) { b["name"] = "A" }, "name", "o nome precisa ter de 2 a 80 caracteres"},
		"nome com 81 caracteres":  {func(b map[string]any) { b["name"] = strings.Repeat("a", 81) }, "name", "o nome precisa ter de 2 a 80 caracteres"},
		"complemento com 101":     {func(b map[string]any) { b["complement"] = strings.Repeat("a", 101) }, "complement", "o complemento pode ter até 100 caracteres"},
	}
	for name, tc := range cases {
		api := newTestAPI(t)
		body := validRegisterBody("reg@example.com")
		tc.edit(body)
		rec := api.do(t, http.MethodPost, "/auth/register", body, "")
		badField(t, rec.Code, decodeBody[map[string]string](t, rec), tc.field, tc.msg, name)
	}
}

func TestRegisterRoute_StoresOnlyDigitsAndAcceptsExactLimits(t *testing.T) {
	api := newTestAPI(t)
	body := validRegisterBody("ok@example.com")
	body["phone"], body["whatsapp"] = "+55 (11) 98888-7777", "(11) 3333-4444"
	body["name"], body["complement"] = "Jo", strings.Repeat("a", 100)
	rec := api.do(t, http.MethodPost, "/auth/register", body, "")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	token := decodeBody[map[string]any](t, rec)["access_token"].(string)

	me := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, token))
	assert.Equal(t, "11988887777", me["phone"])
	assert.Equal(t, "1133334444", me["whatsapp"])

	body = validRegisterBody("ok2@example.com")
	body["name"], body["phone"] = strings.Repeat("a", 80), "1133334444"
	assert.Equal(t, http.StatusCreated, api.do(t, http.MethodPost, "/auth/register", body, "").Code)
}

func TestProfileRoutes_PhoneNameAndComplementRules(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "regras@example.com")

	cases := map[string]struct {
		edit  func(map[string]any)
		field string
		msg   string
	}{
		"telefone curto":      {func(b map[string]any) { b["phone"] = "1" }, "phone", phoneMsg},
		"telefone longo":      {func(b map[string]any) { b["phone"] = "119999999999" }, "phone", phoneMsg},
		"WhatsApp curto":      {func(b map[string]any) { b["whatsapp"] = "1199999" }, "whatsapp", phoneMsg},
		"nome com 1":          {func(b map[string]any) { b["name"] = "A" }, "name", "o nome precisa ter de 2 a 80 caracteres"},
		"nome com 81":         {func(b map[string]any) { b["name"] = strings.Repeat("a", 81) }, "name", "o nome precisa ter de 2 a 80 caracteres"},
		"complemento com 101": {func(b map[string]any) { b["complement"] = strings.Repeat("a", 101) }, "complement", "o complemento pode ter até 100 caracteres"},
	}
	for name, tc := range cases {
		body := validProfileBody()
		tc.edit(body)
		rec := api.do(t, http.MethodPatch, "/me", body, token)
		badField(t, rec.Code, decodeBody[map[string]string](t, rec), tc.field, tc.msg, name)
	}

	body := validProfileBody()
	body["phone"], body["whatsapp"] = "+55 (11) 3333-4444", "5511988887777"
	body["name"], body["complement"] = "Jo", strings.Repeat("a", 100)
	rec := api.do(t, http.MethodPatch, "/me", body, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	me := decodeBody[map[string]any](t, rec)
	assert.Equal(t, "1133334444", me["phone"])
	assert.Equal(t, "11988887777", me["whatsapp"])

	body["name"] = strings.Repeat("a", 80)
	assert.Equal(t, http.StatusOK, api.do(t, http.MethodPatch, "/me", body, token).Code)
}

// Conta antiga com telefone fora da regra: o /me responde, a pessoa ainda anuncia, e
// salvar o perfil sem corrigir o telefone dá 400 phone.
func TestProfileRoutes_OldPhoneOutsideTheRule(t *testing.T) {
	api := newTestAPI(t)
	token, id := api.signUp(t, "antigo@example.com")
	api.users.Edit(id, func(u *domain.User) { u.Phone = "1199" })

	me := api.do(t, http.MethodGet, "/me", nil, token)
	require.Equal(t, http.StatusOK, me.Code)
	assert.Equal(t, "1199", decodeBody[map[string]any](t, me)["phone"])
	assert.Equal(t, http.StatusCreated, api.do(t, http.MethodPost, "/listings", validListingBody(), token).Code,
		"o telefone antigo não muda quem pode anunciar")

	rec := api.do(t, http.MethodPatch, "/me", map[string]any{"name": "Maria Lima"}, token)
	badField(t, rec.Code, decodeBody[map[string]string](t, rec), "phone", phoneMsg, "salvar sem corrigir")

	rec = api.do(t, http.MethodPatch, "/me", map[string]any{"phone": "(11) 98888-0000"}, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "11988880000", decodeBody[map[string]any](t, rec)["phone"])
}

func TestListingRoutes_ContactRule(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "contato@example.com")
	l := api.createListing(t, token, validListingBody())
	path := "/listings/" + l.ID.String()

	for _, field := range []string{"contact_phone", "contact_whatsapp"} {
		for _, bad := range []string{"1", "1199999", "111133334444"} {
			body := validListingBody()
			delete(body, "contact_phone")
			body[field] = bad

			rec := api.do(t, http.MethodPost, "/listings", body, token)
			badField(t, rec.Code, decodeBody[map[string]string](t, rec), field, phoneMsg, "criar "+field+" "+bad)
			rec = api.do(t, http.MethodPatch, path, body, token)
			badField(t, rec.Code, decodeBody[map[string]string](t, rec), field, phoneMsg, "editar "+field+" "+bad)
		}
	}

	body := validListingBody()
	body["contact_phone"], body["contact_whatsapp"] = "(11) 3333-4444", "+55 (11) 98888-7777"
	created := api.createListing(t, token, body)
	require.NotNil(t, created.ContactPhone)
	assert.Equal(t, "1133334444", *created.ContactPhone)
	assert.Equal(t, "11988887777", *created.ContactWhatsApp)

	body["contact_phone"], body["contact_whatsapp"] = "5511955554444", ""
	rec := api.do(t, http.MethodPatch, path, body, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	detail := decodeBody[map[string]any](t, api.do(t, http.MethodGet, path, nil, token))
	assert.Equal(t, "11955554444", detail["contact_phone"])
	assert.NotContains(t, detail, "contact_whatsapp")
}

// Anúncio antigo com contato fora da regra: feed, detalhe, pausar e renovar funcionam.
func TestListingRoutes_OldContactOutsideTheRuleKeepsWorking(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "velho@example.com")
	l := api.createListing(t, token, validListingBody())
	old := "1199"
	l.ContactPhone = &old
	require.NoError(t, api.listings.Update(t.Context(), l))
	path := "/listings/" + l.ID.String()

	detail := api.do(t, http.MethodGet, path, nil, token)
	require.Equal(t, http.StatusOK, detail.Code)
	assert.Equal(t, "1199", decodeBody[map[string]any](t, detail)["contact_phone"])
	assert.Equal(t, http.StatusOK, api.do(t, http.MethodGet, "/listings", nil, token).Code)
	assert.Equal(t, http.StatusOK, api.do(t, http.MethodPatch, path+"/status", map[string]any{"status": "paused"}, token).Code)
	assert.Equal(t, http.StatusOK, api.do(t, http.MethodPatch, path+"/renew", nil, token).Code)
}
