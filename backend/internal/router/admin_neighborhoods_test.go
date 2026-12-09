package router_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (a *testAPI) hoodID(t *testing.T, name string) uuid.UUID {
	t.Helper()
	for _, h := range a.hoods.All() {
		if h.Name == name {
			return h.ID
		}
	}
	t.Fatalf("bairro %q não existe no fixture", name)
	return uuid.Nil
}

func bordersPath(id uuid.UUID, suffix string) string {
	return "/admin/neighborhoods/" + id.String() + "/borders" + suffix
}

// Critério 1: a lista traz nome, cidade, UF, tipo e os três números, com busca.
func TestAdminNeighborhoods_ListWithCountsAndSearch(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com") // mora no Parque Cecap
	owner, _ := api.signUp(t, "dono@example.com")
	api.createListing(t, owner, validListingBody())

	rec := api.do(t, http.MethodGet, "/admin/neighborhoods", nil, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := decodeBody[struct{ Items []map[string]any }](t, rec)
	require.Len(t, body.Items, 3)
	assert.Equal(t, "Parque Cecap", body.Items[0]["name"])
	assert.Equal(t, "Guarulhos", body.Items[0]["city"])
	assert.Equal(t, "SP", body.Items[0]["state"])
	assert.Equal(t, "bairro", body.Items[0]["kind"])
	assert.EqualValues(t, 2, body.Items[0]["users"])
	assert.EqualValues(t, 1, body.Items[0]["active_listings"])
	assert.EqualValues(t, 2, body.Items[0]["borders"])
	assert.EqualValues(t, 1, body.Items[1]["borders"])

	rec = api.do(t, http.MethodGet, "/admin/neighborhoods?q=fatima", nil, admin)
	body = decodeBody[struct{ Items []map[string]any }](t, rec)
	require.Len(t, body.Items, 1)
	assert.Equal(t, "Vila Fátima", body.Items[0]["name"])

	assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodGet, "/admin/neighborhoods?q=a", nil, admin).Code)
}

// Critério 2: adicionar faz os dois bairros se verem no feed "Bairros vizinhos"; remover
// desfaz. Critério 5: cada ação vai para o histórico com o retrato legível.
func TestAdminNeighborhoods_AddAndRemoveBorderChangesFeedAndWritesHistory(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	barros, _ := api.signUpIn(t, "barros@example.com", cepBarros)
	barrosID, fatimaID := api.hoodID(t, "Vila Barros"), api.hoodID(t, "Vila Fátima")
	fatima, fatimaUser := api.signUpIn(t, "fatima@example.com", cepOther)
	api.users.Edit(fatimaUser, func(u *domain.User) { u.NeighborhoodID = &fatimaID }) // sem CEP de teste na Vila Fátima
	api.createListing(t, barros, validListingBody())
	api.createListing(t, fatima, validListingBody())

	hoods, _ := api.feedHoods(t, "?scope=vizinhos", barros)
	assert.Equal(t, []string{"Vila Barros"}, hoods, "ainda sem fronteira")

	rec := api.do(t, http.MethodPost, bordersPath(barrosID, ""), map[string]string{"neighbor_id": fatimaID.String(), "reason": "Fazem divisa"}, admin)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	for token, want := range map[string][]string{barros: {"Vila Barros", "Vila Fátima"}, fatima: {"Vila Fátima", "Vila Barros"}} {
		got, _ := api.feedHoods(t, "?scope=vizinhos", token)
		assert.ElementsMatch(t, want, got)
	}

	rec = api.do(t, http.MethodGet, bordersPath(fatimaID, ""), nil, admin)
	require.Equal(t, http.StatusOK, rec.Code)
	list := decodeBody[struct{ Items []domain.Neighborhood }](t, rec)
	assert.ElementsMatch(t, []string{"Parque Cecap", "Vila Barros"}, []string{list.Items[0].Name, list.Items[1].Name})

	rec = api.do(t, http.MethodPost, bordersPath(fatimaID, "/remove"), map[string]string{"neighbor_id": barrosID.String()}, admin)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	got, _ := api.feedHoods(t, "?scope=vizinhos", barros)
	assert.Equal(t, []string{"Vila Barros"}, got, "remover desfaz")

	actions := api.actions.All()
	require.Len(t, actions, 2)
	assert.Equal(t, domain.ActionAddBorder, actions[0].Action)
	assert.Equal(t, domain.TargetNeighborhood, actions[0].TargetType)
	assert.Equal(t, "Vila Barros – Vila Fátima", actions[0].TargetLabel)
	assert.Equal(t, "Fazem divisa", actions[0].Reason)
	assert.Equal(t, domain.ActionRemoveBorder, actions[1].Action)
	assert.Equal(t, "Vila Fátima – Vila Barros", actions[1].TargetLabel)

	rec = api.do(t, http.MethodGet, "/admin/actions?action=add_border", nil, admin)
	require.Equal(t, http.StatusOK, rec.Code, "o filtro do histórico aceita a ação nova")
	assert.Contains(t, rec.Body.String(), "Vila Barros – Vila Fátima")
}

// Critério 2: par repetido (em qualquer ordem) é 409; bairro com ele mesmo, 400; bairro
// ou par inexistente, 404. Nada disso grava histórico.
func TestAdminNeighborhoods_BorderRefusals(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	cecap, barros, fatima := api.hoodID(t, "Parque Cecap"), api.hoodID(t, "Vila Barros"), api.hoodID(t, "Vila Fátima")
	add := func(from, to uuid.UUID) (int, string) {
		rec := api.do(t, http.MethodPost, bordersPath(from, ""), map[string]string{"neighbor_id": to.String()}, admin)
		return rec.Code, rec.Body.String()
	}

	code, _ := add(cecap, barros)
	assert.Equal(t, 409, code, "par que a migration já criou")
	code, _ = add(barros, cecap)
	assert.Equal(t, 409, code, "ordem invertida")
	code, body := add(barros, barros)
	assert.Equal(t, 400, code)
	assert.Contains(t, body, `"field":"neighbor_id"`)
	code, _ = add(barros, uuid.New())
	assert.Equal(t, 404, code)
	code, _ = add(uuid.New(), barros)
	assert.Equal(t, 404, code)

	rec := api.do(t, http.MethodPost, bordersPath(barros, ""), map[string]string{"neighbor_id": "xyz"}, admin)
	assert.Equal(t, 400, rec.Code)
	assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodGet, "/admin/neighborhoods/xyz/borders", nil, admin).Code)

	rm := api.do(t, http.MethodPost, bordersPath(barros, "/remove"), map[string]string{"neighbor_id": fatima.String()}, admin)
	assert.Equal(t, 404, rm.Code, "par que não existe")
	assert.Equal(t, 400, api.do(t, http.MethodPost, bordersPath(barros, "/remove"), map[string]string{"neighbor_id": barros.String()}, admin).Code)
	assert.Equal(t, 404, api.do(t, http.MethodGet, bordersPath(uuid.New(), ""), nil, admin).Code)
	assert.Empty(t, api.actions.All())
}

func TestAdminNeighborhoods_OnlyAdmin(t *testing.T) {
	api := newTestAPI(t)
	user, _ := api.signUp(t, "maria@example.com")
	id := api.hoodID(t, "Vila Barros").String()
	for _, tok := range []string{user, ""} {
		want := http.StatusForbidden
		if tok == "" {
			want = http.StatusUnauthorized
		}
		assert.Equal(t, want, api.do(t, http.MethodGet, "/admin/neighborhoods", nil, tok).Code)
		assert.Equal(t, want, api.do(t, http.MethodPost, "/admin/neighborhoods/"+id+"/borders", map[string]string{"neighbor_id": id}, tok).Code)
		assert.Equal(t, want, api.do(t, http.MethodPost, "/admin/neighborhoods/"+id+"/borders/remove", map[string]string{"neighbor_id": id}, tok).Code)
	}
}

func mergePath(id uuid.UUID, suffix string) string {
	return "/admin/neighborhoods/" + id.String() + suffix
}

// Critérios 3 e 5: a prévia mostra os números sem mudar nada; confirmar move usuários e
// anúncios, soma as fronteiras e apaga o que sai; o histórico leva os dois bairros.
func TestAdminNeighborhoods_MergePreviewAndMerge(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com") // Parque Cecap
	barros, fatima := api.hoodID(t, "Vila Barros"), api.hoodID(t, "Vila Fátima")
	cecap := api.hoodID(t, "Parque Cecap")
	owner, _ := api.signUp(t, "dono@example.com")
	api.createListing(t, owner, validListingBody())

	// Juntar Parque Cecap (sai) em Vila Barros (fica): 2 usuários, 1 anúncio; a fronteira
	// com Vila Barros é o par entre os dois e a com Vila Fátima passa para Vila Barros.
	rec := api.do(t, http.MethodGet, mergePath(barros, "/merge-preview?from_id="+cecap.String()), nil, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	prev := decodeBody[map[string]any](t, rec)
	assert.EqualValues(t, 2, prev["users"])
	assert.EqualValues(t, 1, prev["listings"])
	assert.EqualValues(t, 1, prev["borders_moved"])
	assert.EqualValues(t, 1, prev["borders_discarded"])
	assert.Len(t, api.hoods.All(), 3, "a prévia não muda nada")
	assert.Empty(t, api.actions.All())

	rec = api.do(t, http.MethodPost, mergePath(barros, "/merge"), map[string]string{"from_id": cecap.String(), "reason": "Duplicado"}, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.EqualValues(t, 2, decodeBody[map[string]any](t, rec)["users"])
	assert.Len(t, api.hoods.All(), 2)

	rec = api.do(t, http.MethodGet, "/me", nil, owner)
	assert.Contains(t, rec.Body.String(), "Vila Barros")
	rec = api.do(t, http.MethodGet, bordersPath(barros, ""), nil, admin)
	list := decodeBody[struct{ Items []domain.Neighborhood }](t, rec)
	require.Len(t, list.Items, 1)
	assert.Equal(t, fatima, list.Items[0].ID)

	actions := api.actions.All()
	require.Len(t, actions, 1)
	assert.Equal(t, domain.ActionMergeNeighborhoods, actions[0].Action)
	assert.Equal(t, domain.TargetNeighborhood, actions[0].TargetType)
	assert.Contains(t, actions[0].TargetLabel, "Parque Cecap")
	assert.Contains(t, actions[0].TargetLabel, "Vila Barros")
	assert.Contains(t, actions[0].Reason, "2 usuários, 1 anúncios")
	assert.Contains(t, actions[0].Reason, "Duplicado")
	rec = api.do(t, http.MethodGet, "/admin/actions?action=merge_neighborhoods", nil, admin)
	assert.Equal(t, http.StatusOK, rec.Code)
}

// Bairro com ele mesmo é 400, inexistente 404, nota longa 400; nada grava histórico.
func TestAdminNeighborhoods_MergeRefusals(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	barros, fatima := api.hoodID(t, "Vila Barros"), api.hoodID(t, "Vila Fátima")
	merge := func(keep uuid.UUID, body map[string]string) *httptest.ResponseRecorder {
		return api.do(t, http.MethodPost, mergePath(keep, "/merge"), body, admin)
	}

	rec := merge(barros, map[string]string{"from_id": barros.String()})
	assert.Equal(t, 400, rec.Code)
	assert.Contains(t, rec.Body.String(), `"field":"from_id"`)
	assert.Equal(t, 400, api.do(t, http.MethodGet, mergePath(barros, "/merge-preview?from_id="+barros.String()), nil, admin).Code)
	assert.Equal(t, 404, merge(barros, map[string]string{"from_id": uuid.NewString()}).Code)
	assert.Equal(t, 404, merge(uuid.New(), map[string]string{"from_id": barros.String()}).Code)
	assert.Equal(t, 404, api.do(t, http.MethodGet, mergePath(barros, "/merge-preview?from_id="+uuid.NewString()), nil, admin).Code)
	assert.Equal(t, 400, merge(barros, map[string]string{"from_id": "xyz"}).Code)
	assert.Equal(t, 400, api.do(t, http.MethodGet, mergePath(barros, "/merge-preview"), nil, admin).Code)
	assert.Equal(t, 400, merge(barros, map[string]string{"from_id": fatima.String(), "reason": strings.Repeat("a", 501)}).Code)
	assert.Len(t, api.hoods.All(), 3)
	assert.Empty(t, api.actions.All())
}

// Só se juntam bairros da mesma cidade, UF e tipo: senão 400 (from_id), na prévia e na junção.
func TestAdminNeighborhoods_MergeRefusesIncompatibleHoods(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")
	barros := api.hoodID(t, "Vila Barros")
	ctx := context.Background()
	outraCidade, err := api.hoods.Ensure(ctx, domain.Neighborhood{Name: "Vila Miriam", City: "Santos", State: "SP", Kind: domain.NeighborhoodBairro})
	require.NoError(t, err)
	outraUF, err := api.hoods.Ensure(ctx, domain.Neighborhood{Name: "Vila Nova", City: "Guarulhos", State: "RJ", Kind: domain.NeighborhoodBairro})
	require.NoError(t, err)
	cidade, err := api.hoods.Ensure(ctx, domain.Neighborhood{Name: "Guarulhos", City: "Guarulhos", State: "SP", Kind: domain.NeighborhoodCidade})
	require.NoError(t, err)
	before := len(api.hoods.All())

	for _, from := range []uuid.UUID{outraCidade.ID, outraUF.ID, cidade.ID} {
		rec := api.do(t, http.MethodPost, mergePath(barros, "/merge"), map[string]string{"from_id": from.String()}, admin)
		assert.Equal(t, 400, rec.Code)
		assert.Contains(t, rec.Body.String(), `"field":"from_id"`)
		assert.Contains(t, rec.Body.String(), "mesma cidade, UF e tipo")
		rec = api.do(t, http.MethodGet, mergePath(barros, "/merge-preview?from_id="+from.String()), nil, admin)
		assert.Equal(t, 400, rec.Code)
		assert.Contains(t, rec.Body.String(), `"field":"from_id"`)
	}
	assert.Len(t, api.hoods.All(), before)
	assert.Empty(t, api.actions.All())
}

func TestAdminNeighborhoods_MergeOnlyAdmin(t *testing.T) {
	api := newTestAPI(t)
	user, _ := api.signUp(t, "maria@example.com")
	id := api.hoodID(t, "Vila Barros")
	other := api.hoodID(t, "Vila Fátima")
	for _, tok := range []string{user, ""} {
		want := http.StatusForbidden
		if tok == "" {
			want = http.StatusUnauthorized
		}
		assert.Equal(t, want, api.do(t, http.MethodGet, mergePath(id, "/merge-preview?from_id="+other.String()), nil, tok).Code)
		assert.Equal(t, want, api.do(t, http.MethodPost, mergePath(id, "/merge"), map[string]string{"from_id": other.String()}, tok).Code)
	}
	assert.Len(t, api.hoods.All(), 3)
}
