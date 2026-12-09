package router_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// GET /listings/:id pelo HTTP com o limite de contatos ligado: acima dele, 200 sem telefone/WhatsApp.
func TestGetListing_ContactLimitOverHTTP(t *testing.T) {
	api := newTestAPIWith(t, apiOptions{limits: generousLimits, contactViewLimit: 2})
	owner, _ := api.signUp(t, "dono@example.com")
	viewer, _ := api.signUp(t, "vizinha@example.com")
	var paths []string
	for i := 0; i < 3; i++ {
		l := api.createListing(t, owner, validListingBody())
		paths = append(paths, "/listings/"+l.ID.String())
	}

	// reabrir o mesmo anúncio muitas vezes não gasta vaga
	for i := 0; i < 6; i++ {
		rec := api.do(t, http.MethodGet, paths[0], nil, viewer)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"contact_phone":"11977776666"`, "abertura %d", i+1)
	}
	rec := api.do(t, http.MethodGet, paths[1], nil, viewer)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"contact_phone":"11977776666"`)

	// o terceiro anúncio diferente passa do limite de 2
	rec = api.do(t, http.MethodGet, paths[2], nil, viewer)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"contact_hidden_reason":"contact_limit"`)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
	assert.NotContains(t, raw, "contact_phone")
	assert.NotContains(t, raw, "contact_whatsapp")

	// com a cota cheia, os já abertos seguem com contato
	for _, p := range paths[:2] {
		rec := api.do(t, http.MethodGet, p, nil, viewer)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"contact_phone":"11977776666"`)
	}

	for i := 0; i < 4; i++ {
		rec := api.do(t, http.MethodGet, paths[2], nil, owner)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"contact_phone":"11977776666"`)
	}
}
