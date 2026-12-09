package router_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func cepBody(cep string, move any) map[string]any {
	b := map[string]any{"cep": cep, "street": "Rua Nova", "number": "20", "current_password": "senha123"}
	if move != nil {
		b["move_listings"] = move
	}
	return b
}

func moveListingPath(id uuid.UUID) string {
	return "/listings/" + id.String() + "/move-to-my-neighborhood"
}

func adminNeighborhoodPath(id uuid.UUID) string {
	return "/admin/users/" + id.String() + "/neighborhood"
}

// Critérios 1 e 2: troca com a senha certa; CEP inexistente 400, ViaCEP fora 503, senha
// errada 400 em current_password, sem trocar nada.
func TestChangeCEPRoute_LinksAndRefuses(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "troca@example.com")

	assert.Equal(t, http.StatusUnauthorized, api.do(t, http.MethodPost, "/me/cep", cepBody(cepBarros, nil), "").Code)

	rec := api.do(t, http.MethodPost, "/me/cep", cepBody("99999999", nil), token)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "cep", decodeBody[map[string]string](t, rec)["field"])
	assert.Equal(t, http.StatusServiceUnavailable, api.do(t, http.MethodPost, "/me/cep", cepBody(cepLookupDown, nil), token).Code)

	wrong := cepBody(cepBarros, nil)
	wrong["current_password"] = "errada123"
	rec = api.do(t, http.MethodPost, "/me/cep", wrong, token)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "current_password", decodeBody[map[string]string](t, rec)["field"])
	me := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, token))
	assert.Equal(t, "Parque Cecap", me["neighborhood_name"], "nada mudou")

	rec = api.do(t, http.MethodPost, "/me/cep", cepBody(cepBarros, nil), token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := decodeBody[map[string]any](t, rec)
	assert.Equal(t, "Vila Barros", got["neighborhood_name"])
	assert.Equal(t, cepBarros, got["cep"])
	assert.Contains(t, got, "neighborhood_change_available_at")
	me = decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, token))
	assert.Equal(t, "Vila Barros", me["neighborhood_name"])

	general, _ := api.signUp(t, "geral@example.com")
	rec = api.do(t, http.MethodPost, "/me/cep", cepBody(cepGeneral, nil), general)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got = decodeBody[map[string]any](t, rec)
	assert.Equal(t, "cidade", got["neighborhood_kind"])
}

// O bairro só vem do CEP: campos de bairro no corpo são ignorados.
func TestChangeCEPRoute_IgnoresNeighborhoodFromClient(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "fraude@example.com")
	body := cepBody(cepBarros, nil)
	body["neighborhood"], body["neighborhood_id"], body["city"] = "Parque Cecap", uuid.NewString(), "Outra"

	rec := api.do(t, http.MethodPost, "/me/cep", body, token)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := decodeBody[map[string]any](t, rec)
	assert.Equal(t, "Vila Barros", got["neighborhood_name"])
	assert.Equal(t, "Guarulhos", got["city"])
}

// Critério 3: segunda troca antes de 30 dias é 409 com a data; mesmo bairro vale sempre.
func TestChangeCEPRoute_ThirtyDayInterval(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "prazo@example.com")
	require.Equal(t, http.StatusOK, api.do(t, http.MethodPost, "/me/cep", cepBody(cepBarros, nil), token).Code)

	rec := api.do(t, http.MethodPost, "/me/cep", cepBody(cepCecap, nil), token)

	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	body := decodeBody[map[string]any](t, rec)
	assert.Contains(t, body["error"], "A próxima troca fica liberada em ")
	until, err := time.Parse(time.RFC3339, body["available_at"].(string))
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(30*24*time.Hour), until, time.Minute)

	assert.Equal(t, http.StatusOK, api.do(t, http.MethodPost, "/me/cep", cepBody(cepBarros, nil), token).Code,
		"outro CEP do mesmo bairro não tem prazo")
	me := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, token))
	assert.Equal(t, "Vila Barros", me["neighborhood_name"])
}

// Critérios 4 e 5: a escolha dos anúncios, e o feed e o contato já usam o bairro novo.
func TestChangeCEPRoute_ListingsChoiceFeedAndContact(t *testing.T) {
	api := newTestAPI(t)
	mover, _ := api.signUp(t, "mudou@example.com")
	neighbor, _ := api.signUpIn(t, "vizinha@example.com", cepBarros)
	mine := api.createListing(t, mover, validListingBody())
	theirs := api.createListing(t, neighbor, map[string]any{
		"title": "Mesa", "category": "giveaway", "contact_whatsapp": "11977776666", "contact_visibility": "neighborhood_only",
	})
	hidden := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/listings/"+theirs.ID.String(), nil, mover))
	assert.Equal(t, "neighborhood_only", hidden["contact_hidden_reason"])

	rec := api.do(t, http.MethodPost, "/me/cep", cepBody(cepBarros, true), mover)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	got := decodeBody[domain.Listing](t, api.do(t, http.MethodGet, "/listings/"+mine.ID.String(), nil, mover))
	assert.Equal(t, "Vila Barros", *got.NeighborhoodName, "o anúncio foi junto")
	shown := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/listings/"+theirs.ID.String(), nil, mover))
	assert.Equal(t, "11977776666", shown["contact_whatsapp"], "a regra do contato já usa o bairro novo")
	hoods, _ := api.feedHoods(t, "?scope=bairro", mover)
	assert.Equal(t, []string{"Vila Barros", "Vila Barros"}, hoods, "e o feed Meu bairro também")
}

func TestChangeCEPRoute_LeaveListingsBehind(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "deixa@example.com")
	l := api.createListing(t, token, validListingBody())

	rec := api.do(t, http.MethodPost, "/me/cep", cepBody(cepBarros, false), token)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := decodeBody[domain.Listing](t, api.do(t, http.MethodGet, "/listings/"+l.ID.String(), nil, token))
	assert.Equal(t, "Parque Cecap", *got.NeighborhoodName)
}

// A senha errada conta no mesmo balde da troca de senha e do login; as outras recusas não.
func TestRateLimit_ChangeCEPSharesLoginFailures(t *testing.T) {
	api := newLimitedAPI(t)
	token, _ := api.signUp(t, "limitecep@example.com")
	change := func(password, cep string, ip int) int {
		b := cepBody(cep, nil)
		b["current_password"] = password
		return api.doWith(t, http.MethodPost, "/me/cep", b, token, from(fmt.Sprintf("203.0.113.%d", ip))).Code
	}
	for i := 0; i < 4; i++ {
		require.Equal(t, http.StatusBadRequest, change("errada99", cepBarros, i), "falha %d", i+1)
	}
	for i := 0; i < 3; i++ {
		require.Equal(t, http.StatusBadRequest, change("senha123", "99999999", 20+i), "CEP inexistente não conta")
	}
	require.Equal(t, http.StatusBadRequest, change("errada99", cepBarros, 40), "5ª falha")
	assertLimited(t, api.do(t, http.MethodPost, "/me/cep", cepBody(cepBarros, nil), token), "900", limited15Min)
}

// Critério 6: mover para o bairro atual do dono.
func TestMoveListingRoute(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "move@example.com")
	other, _ := api.signUp(t, "outro@example.com")
	l := api.createListing(t, token, validListingBody())
	require.Equal(t, http.StatusOK, api.do(t, http.MethodPost, "/me/cep", cepBody(cepBarros, false), token).Code)

	assert.Equal(t, http.StatusUnauthorized, api.do(t, http.MethodPost, moveListingPath(l.ID), nil, "").Code)
	assert.Equal(t, http.StatusForbidden, api.do(t, http.MethodPost, moveListingPath(l.ID), nil, other).Code, "não é o dono")
	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodPost, moveListingPath(uuid.New()), nil, token).Code)
	assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodPost, "/listings/x/move-to-my-neighborhood", nil, token).Code)

	// Um bairro mandado no corpo não vale: o destino é o do dono, lido do banco.
	rec := api.do(t, http.MethodPost, moveListingPath(l.ID),
		map[string]any{"neighborhood_id": uuid.NewString(), "neighborhood": "Vila Miriam"}, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := decodeBody[domain.Listing](t, rec)
	assert.Equal(t, "Vila Barros", *got.NeighborhoodName)
	assert.Equal(t, l.Status, got.Status)
	assert.Equal(t, l.ExpiresAt, got.ExpiresAt)
	// O anúncio traz o id do bairro (campo aditivo) e é o mesmo que o /me do dono mostra.
	me := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, token))
	require.NotNil(t, got.NeighborhoodID)
	assert.Equal(t, me["neighborhood_id"], got.NeighborhoodID.String())
}

func TestMoveListingRoute_NeedsCompleteProfile(t *testing.T) {
	api := newTestAPI(t)
	token, id := api.signUp(t, "incompleto@example.com")
	l := api.createListing(t, token, validListingBody())
	api.users.Edit(id, func(u *domain.User) { u.EmailConfirmedAt = nil })

	rec := api.do(t, http.MethodPost, moveListingPath(l.ID), nil, token)

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "Confirme seu e-mail para anunciar", decodeBody[map[string]string](t, rec)["error"])
}

// Critério 9: o admin corrige o bairro por CEP, sem senha, sem prazo, sem mover anúncios,
// e fica no histórico.
func TestAdminChangeNeighborhoodRoute(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	user, id := api.signUp(t, "alvo@example.com")
	l := api.createListing(t, user, validListingBody())
	require.Equal(t, http.StatusOK, api.do(t, http.MethodPost, "/me/cep", cepBody(cepBarros, false), user).Code)

	assert.Equal(t, http.StatusForbidden,
		api.do(t, http.MethodPost, adminNeighborhoodPath(id), map[string]string{"cep": cepCecap}, user).Code, "só admin")
	assert.Equal(t, http.StatusUnauthorized,
		api.do(t, http.MethodPost, adminNeighborhoodPath(id), map[string]string{"cep": cepCecap}, "").Code)
	rec := api.do(t, http.MethodPost, adminNeighborhoodPath(id), map[string]string{"cep": "99999999"}, admin)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "cep", decodeBody[map[string]string](t, rec)["field"])
	assert.Equal(t, http.StatusServiceUnavailable,
		api.do(t, http.MethodPost, adminNeighborhoodPath(id), map[string]string{"cep": cepLookupDown}, admin).Code)
	assert.Equal(t, http.StatusNotFound,
		api.do(t, http.MethodPost, adminNeighborhoodPath(uuid.New()), map[string]string{"cep": cepCecap}, admin).Code)

	rec = api.do(t, http.MethodPost, adminNeighborhoodPath(id), map[string]string{"cep": cepCecap, "reason": "CEP errado"}, admin)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())

	me := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, user))
	assert.Equal(t, "Parque Cecap", me["neighborhood_name"], "sem o prazo de 30 dias, que a pessoa acabou de gastar")
	got := decodeBody[domain.Listing](t, api.do(t, http.MethodGet, "/listings/"+l.ID.String(), nil, user))
	assert.Equal(t, "Parque Cecap", *got.NeighborhoodName, "os anúncios não mudaram de bairro")

	actions := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/admin/actions", nil, admin))["items"].([]any)
	require.Len(t, actions, 1)
	a := actions[0].(map[string]any)
	assert.Equal(t, "change_user_neighborhood", a["action"])
	assert.Equal(t, "user", a["target_type"])
	assert.Equal(t, id.String(), a["target_id"])
	assert.Equal(t, "Maria (alvo@example.com)", a["target_label"])
	assert.Contains(t, a["reason"], "CEP errado")
}

// Sem move_listings no corpo, a troca é feita e os anúncios ficam no bairro antigo.
func TestChangeCEPRoute_MissingMoveListingsLeavesListings(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "deixa@example.com")
	mine := api.createListing(t, token, validListingBody())

	rec := api.do(t, http.MethodPost, "/me/cep", cepBody(cepBarros, nil), token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	me := decodeBody[map[string]any](t, api.do(t, http.MethodGet, "/me", nil, token))
	assert.Equal(t, "Vila Barros", me["neighborhood_name"])
	got := decodeBody[domain.Listing](t, api.do(t, http.MethodGet, "/listings/"+mine.ID.String(), nil, token))
	assert.NotEqual(t, "Vila Barros", *got.NeighborhoodName, "o anúncio ficou no bairro antigo")
}
