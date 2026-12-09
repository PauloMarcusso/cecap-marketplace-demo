package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/config"
	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/ratelimit"
	"example.com/cecap-marketplace/internal/router"
	"example.com/cecap-marketplace/internal/service"
	"example.com/cecap-marketplace/internal/service/memstore"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestMain silencia o modo debug do Gin (avisos de rota e log por requisição).
func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

type testAPI struct {
	h          http.Handler
	users      *memstore.Users
	hoods      *memstore.Neighborhoods
	auth       *service.AuthService
	listings   *memstore.Listings
	listingSvc *service.ListingService
	files      *memstore.Files
	mailer     *memstore.Notifier
	actions    *memstore.AdminActions
	reports    *memstore.Reports
	highlights *memstore.Highlights
	// now é o relógio dos limites de tentativas (zero = time.Now).
	now time.Time
}

const (
	testSecret = "test-secret-with-at-least-32-chars!!"
	testAppURL = "http://app.test"
)

// fakeLookup devolve o endereço de alguns CEPs reais, simula o ViaCEP fora do ar em
// cepLookupDown e CEP geral (sem bairro) em cepGeneral; qualquer outro não existe.
type fakeLookup struct{}

func (fakeLookup) Lookup(_ context.Context, cep string) (service.Address, error) {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, cep)
	switch digits {
	case "07190050":
		return service.Address{Neighborhood: "Parque Cecap", City: "Guarulhos", State: "SP"}, nil
	case "07192000":
		return service.Address{Neighborhood: "Vila Barros", City: "Guarulhos", State: "SP"}, nil
	case "07190000":
		return service.Address{Neighborhood: "Vila Miriam", City: "Guarulhos", State: "SP"}, nil
	case cepGeneral:
		return service.Address{City: "Guarulhos", State: "SP"}, nil
	case cepLookupDown:
		return service.Address{}, errors.New("viacep: status 503")
	}
	return service.Address{}, service.ErrCEPNotFound
}

// CEPs de teste: um por bairro, mais o CEP geral e o ViaCEP fora do ar.
const (
	cepCecap  = "07190050"
	cepBarros = "07192000"
	cepOther  = "07190000"
	// Fictícios, só para o fakeLookup.
	cepGeneral    = "07000000"
	cepLookupDown = "07199999"
)

// generousLimits deixa os testes que não tratam de limite cadastrarem e logarem à vontade
// do mesmo IP do httptest.
var generousLimits = config.RateLimits{
	LoginPerIP: 1000, LoginFailuresPerEmail: 1000, RegisterPerIP: 1000,
	EmailLinkPerEmail: 1000, EmailLinkPerIP: 1000, LinkUsePerIP: 1000, ListingCreatePerUser: 1000, HighlightSubmitPerUser: 1000, ContactViewsPerUser: 1000,
}

// apiOptions muda como o router é montado (limites e proxies confiáveis).
type apiOptions struct {
	limits         config.RateLimits
	trustedProxies []string
	// contactViewLimit > 0 liga o limite de contatos abertos por conta (30 min); 0 deixa sem limite.
	contactViewLimit int
}

func newTestAPI(t *testing.T) *testAPI {
	t.Helper()
	return newTestAPIWith(t, apiOptions{limits: generousLimits})
}

func newTestAPIWith(t *testing.T, opts apiOptions) *testAPI {
	t.Helper()
	a := &testAPI{}
	hoods := memstore.CecapNeighborhoods()
	a.hoods = hoods
	a.users = memstore.NewUsersIn(hoods)
	a.auth = service.NewAuthService(a.users, []byte(testSecret))
	a.auth.Lookup = fakeLookup{}
	a.auth.Neighborhoods = hoods
	a.listings = memstore.NewListings(a.users)
	a.files = memstore.NewFiles()
	a.mailer = memstore.NewNotifier()
	a.auth.Links = memstore.NewLinks(a.users)
	a.auth.Notifier = a.mailer
	a.auth.AppURL = testAppURL
	deps := service.ListingDeps{
		Listings: a.listings, Users: a.users, Borders: hoods, Files: a.files, Notifier: a.mailer,
	}
	if opts.contactViewLimit > 0 {
		deps.ContactViews = ratelimit.NewDistinct(opts.contactViewLimit, ratelimit.ContactViewWindow)
	}
	a.listingSvc = service.NewListingService(deps)
	a.actions = memstore.NewAdminActions(a.users, a.listings)
	a.reports = memstore.NewReports(a.users, a.listings)
	a.highlights = memstore.NewHighlights(a.users, hoods).WithAdminLog(a.listings)
	a.h = router.New(router.Deps{
		Auth: a.auth, Listings: a.listingSvc, AppURL: testAppURL,
		Admin: service.NewAdminService(service.AdminDeps{
			Users: a.users, Actions: a.actions, Overview: memstore.NewAdminOverview(a.users, a.listings),
			Neighborhoods: memstore.NewAdminNeighborhoods(hoods, a.users, a.listings), Notifier: a.mailer,
		}),
		Highlights: service.NewHighlightService(service.HighlightDeps{Highlights: a.highlights, Users: a.users, Files: a.files, Notice: a.highlights, Borders: hoods}),
		Reports:    service.NewReportService(service.ReportDeps{Reports: a.reports, Listings: a.listings, Users: a.users}),
		RateLimits: opts.limits, TrustedProxies: opts.trustedProxies,
		Now: func() time.Time {
			if a.now.IsZero() {
				return time.Now()
			}
			return a.now
		},
	})
	return a
}

func validRegisterBody(email string) map[string]any {
	return map[string]any{
		"name": "Maria", "email": email, "password": "senha123", "phone": "11988880000",
		"cep": cepCecap, "street": "Rua B", "number": "2", "neighborhood": "Cecap",
		"city": "Guarulhos", "state": "SP", "terms_version": service.TermsVersion, "age_confirmed": true,
	}
}

// signUp cadastra um usuário pela API e devolve o access token e o ID.
// O CEP é o do Cecap; use signUpIn para outro bairro.
func (a *testAPI) signUp(t *testing.T, email string) (string, uuid.UUID) {
	t.Helper()
	return a.signUpIn(t, email, cepCecap)
}

// signUpIn cadastra um usuário com o CEP dado, confirma o e-mail e devolve o access
// token e o ID.
func (a *testAPI) signUpIn(t *testing.T, email, cep string) (string, uuid.UUID) {
	t.Helper()
	token, id := a.signUpUnconfirmedIn(t, email, cep)
	require.NoError(t, a.users.ConfirmEmail(context.Background(), id, time.Now()))
	return token, id
}

// signUpUnconfirmed cadastra pelo CEP do Cecap sem confirmar o e-mail.
func (a *testAPI) signUpUnconfirmed(t *testing.T, email string) (string, uuid.UUID) {
	t.Helper()
	return a.signUpUnconfirmedIn(t, email, cepCecap)
}

// signUpUnconfirmedIn cadastra com o CEP dado, sem confirmar o e-mail, e devolve o
// access token e o ID.
func (a *testAPI) signUpUnconfirmedIn(t *testing.T, email, cep string) (string, uuid.UUID) {
	t.Helper()
	body := validRegisterBody(email)
	body["cep"] = cep
	rec := a.do(t, http.MethodPost, "/auth/register", body, "")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	tokens := decodeBody[service.TokenPair](t, rec)
	claims, err := a.auth.ValidateAccessToken(tokens.AccessToken)
	require.NoError(t, err)
	return tokens.AccessToken, claims.UserID
}

// signUpAdmin cadastra, promove a admin e renova o token (o claim adm vem do refresh).
func (a *testAPI) signUpAdmin(t *testing.T, email string) string {
	t.Helper()
	rec := a.do(t, http.MethodPost, "/auth/register", validRegisterBody(email), "")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	tokens := decodeBody[service.TokenPair](t, rec)
	claims, err := a.auth.ValidateAccessToken(tokens.AccessToken)
	require.NoError(t, err)
	require.NoError(t, a.users.ConfirmEmail(context.Background(), claims.UserID, time.Now()))
	a.users.SetAdmin(claims.UserID, true)
	refreshed, err := a.auth.Refresh(context.Background(), tokens.RefreshToken)
	require.NoError(t, err)
	return refreshed.AccessToken
}

// do envia uma requisição JSON (body nil = sem corpo) com token Bearer opcional.
func (a *testAPI) do(t *testing.T, method, path string, body any, token string) *httptest.ResponseRecorder {
	t.Helper()
	return a.doWith(t, method, path, body, token, nil)
}

// doWith é o do com um ajuste na requisição antes de enviar (IP de origem, cabeçalhos).
func (a *testAPI) doWith(t *testing.T, method, path string, body any, token string, edit func(*http.Request)) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&buf).Encode(body))
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if edit != nil {
		edit(req)
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return rec
}

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &v), rec.Body.String())
	return v
}

func validListingBody() map[string]any {
	return map[string]any{
		"title": "Sofá 3 lugares", "category": "sale", "price": 350,
		"contact_phone": "11977776666", "contact_visibility": "registered",
	}
}

func (a *testAPI) createListing(t *testing.T, token string, body map[string]any) domain.Listing {
	t.Helper()
	rec := a.do(t, http.MethodPost, "/listings", body, token)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	return decodeBody[domain.Listing](t, rec)
}

// upload envia multipart com um arquivo por item de files, todos no campo `field`.
func (a *testAPI) upload(t *testing.T, path, field string, files [][]byte, token string) *httptest.ResponseRecorder {
	t.Helper()
	return a.uploadWith(t, http.MethodPost, path, field, files, token)
}

// uploadWith envia multipart com o método dado (PUT na troca de foto).
func (a *testAPI) uploadWith(t *testing.T, method, path, field string, files [][]byte, token string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for i, f := range files {
		part, err := mw.CreateFormFile(field, fmt.Sprintf("arquivo%d", i))
		require.NoError(t, err)
		_, _ = part.Write(f)
	}
	require.NoError(t, mw.Close())
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return rec
}
