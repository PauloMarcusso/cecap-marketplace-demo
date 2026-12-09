package router_test

import (
	"encoding/xml"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type sitemapDoc struct {
	URLs []struct {
		Loc     string `xml:"loc"`
		LastMod string `xml:"lastmod"`
	} `xml:"url"`
}

func TestSitemap_SoAtivosDeDonosNaoSuspensos(t *testing.T) {
	api := newTestAPI(t)
	token, ownerID := api.signUp(t, "dono@example.com")
	otherToken, _ := api.signUp(t, "outro@example.com")
	admin := api.signUpAdmin(t, "admin@example.com")

	active := api.createListing(t, otherToken, validListingBody())
	paused := api.createListing(t, otherToken, validListingBody())
	require.Equal(t, http.StatusOK, api.do(t, http.MethodPatch, "/listings/"+paused.ID.String()+"/status", map[string]any{"status": "paused"}, otherToken).Code)
	sold := api.createListing(t, otherToken, validListingBody())
	require.Equal(t, http.StatusOK, api.do(t, http.MethodPatch, "/listings/"+sold.ID.String()+"/status", map[string]any{"status": "sold"}, otherToken).Code)
	susp := api.createListing(t, token, validListingBody())
	require.Equal(t, http.StatusNoContent, api.do(t, http.MethodPost, suspendPath(ownerID), map[string]string{"reason": "Golpe"}, admin).Code)

	rec := api.do(t, http.MethodGet, "/sitemap.xml", nil, "")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/xml; charset=utf-8", rec.Header().Get("Content-Type"))
	var doc sitemapDoc
	require.NoError(t, xml.Unmarshal(rec.Body.Bytes(), &doc))
	var locs []string
	for _, u := range doc.URLs {
		locs = append(locs, u.Loc)
		if u.Loc != testAppURL+"/" {
			_, err := time.Parse("2006-01-02", u.LastMod)
			assert.NoError(t, err, "lastmod W3C")
		}
	}
	assert.ElementsMatch(t, []string{testAppURL + "/", testAppURL + "/listings/" + active.ID.String()}, locs)
	body := rec.Body.String()
	assert.NotContains(t, body, paused.ID.String())
	assert.NotContains(t, body, sold.ID.String())
	assert.NotContains(t, body, susp.ID.String())
}

func TestRobots(t *testing.T) {
	api := newTestAPI(t)
	rec := api.do(t, http.MethodGet, "/robots.txt", nil, "")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "text/plain; charset=utf-8", rec.Header().Get("Content-Type"))
	body := rec.Body.String()
	assert.Contains(t, body, "User-agent: *\n")
	for _, p := range []string{"/account", "/my-listings", "/admin", "/listings/new", "/confirm-email", "/confirm-email-change", "/reset-password", "/apagar-conta"} {
		assert.Contains(t, body, "Disallow: "+p+"\n")
	}
	assert.Contains(t, body, "Sitemap: "+testAppURL+"/sitemap.xml\n")
}

func TestSitemap_FicaEmCacheAteVencerOPrazo(t *testing.T) {
	api := newTestAPI(t)
	api.now = time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	token, _ := api.signUp(t, "dono@example.com")
	first := api.createListing(t, token, validListingBody())

	rec := api.do(t, http.MethodGet, "/sitemap.xml", nil, "")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "public, max-age=900", rec.Header().Get("Cache-Control"))
	assert.Contains(t, rec.Body.String(), first.ID.String())

	second := api.createListing(t, token, validListingBody())
	api.now = api.now.Add(14 * time.Minute)
	assert.NotContains(t, api.do(t, http.MethodGet, "/sitemap.xml", nil, "").Body.String(), second.ID.String(), "dentro do prazo vem do cache")

	api.now = api.now.Add(2 * time.Minute)
	assert.Contains(t, api.do(t, http.MethodGet, "/sitemap.xml", nil, "").Body.String(), second.ID.String(), "vencido, recalcula")
}

func TestHead_RobotsSitemapEPrevia(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "dono@example.com")
	l := api.createListing(t, token, validListingBody())
	for _, p := range []string{"/robots.txt", "/llms.txt", "/sitemap.xml", "/s/" + l.ID.String()} {
		assert.Equal(t, http.StatusOK, api.do(t, http.MethodHead, p, nil, "").Code, p)
	}
}

func TestLLMsTxt(t *testing.T) {
	api := newTestAPI(t)
	rec := api.do(t, http.MethodGet, "/llms.txt", nil, "")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "text/plain; charset=utf-8", rec.Header().Get("Content-Type"))
	body := rec.Body.String()
	require.True(t, strings.HasPrefix(body, "# Cecap Marketplace\n"))
	lines := strings.Split(body, "\n")
	assert.True(t, strings.HasPrefix(lines[2], "> "), "resumo em citação")
	for _, l := range []string{"/", "/login", "/register", "/termos", "/privacidade", "/sitemap.xml"} {
		assert.Contains(t, body, "]("+testAppURL+l+")")
	}
	for _, h := range []string{"## Para quem é", "## Como anunciar", "## Categorias", "## Feed, bairros e vizinhos", "## Contato e segurança", "## Destaques", "## Perguntas frequentes", "## Links"} {
		assert.Contains(t, body, h)
	}
	assert.NotContains(t, body, "Quem decide é o servidor")
	assert.NotContains(t, body, "@")
	assert.False(t, regexp.MustCompile(`\d{4,}`).MatchString(body), "sem sequência com cara de telefone")
}

func TestLLMsTxt_SemBarraDuplaEComContaSuspensa(t *testing.T) {
	api := newTestAPI(t)
	token, id := api.signUp(t, "dono@example.com")
	admin := api.signUpAdmin(t, "admin@example.com")
	require.Equal(t, http.StatusNoContent, api.do(t, http.MethodPost, suspendPath(id), map[string]string{"reason": "Golpe"}, admin).Code)
	rec := api.do(t, http.MethodGet, "/llms.txt", nil, token)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, strings.ReplaceAll(rec.Body.String(), "://", ""), "//")
}
