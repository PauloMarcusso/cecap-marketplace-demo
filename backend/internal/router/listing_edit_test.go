package router_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func editListingBody() map[string]any {
	return map[string]any{
		"title": "Sofá 2 lugares", "description": "pouco uso", "category": "sale", "price": 200,
		"contact_whatsapp": "11955554444", "contact_visibility": "neighborhood_only",
	}
}

func TestListingRoutes_EditByOwner(t *testing.T) {
	api := newTestAPI(t)
	token, _ := api.signUp(t, "edita@example.com")
	l := api.createListing(t, token, validListingBody())
	path := "/listings/" + l.ID.String()

	rec := api.do(t, http.MethodPatch, path, editListingBody(), token)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := decodeBody[domain.Listing](t, rec)
	assert.Equal(t, "Sofá 2 lugares", got.Title)
	assert.Equal(t, "Parque Cecap", *got.NeighborhoodName)
	assert.Equal(t, l.ExpiresAt, got.ExpiresAt)

	detail := decodeBody[map[string]any](t, api.do(t, http.MethodGet, path, nil, token))
	assert.Equal(t, "Sofá 2 lugares", detail["title"])
	assert.Equal(t, "pouco uso", detail["description"])
	assert.Equal(t, 200.0, detail["price"])
	assert.Equal(t, "11955554444", detail["contact_whatsapp"])
	assert.NotContains(t, detail, "contact_phone", "telefone que não veio é removido")
	assert.Equal(t, "neighborhood_only", detail["contact_visibility"])
	assert.Equal(t, "active", detail["status"])
}

func TestListingRoutes_EditValidationAuthAndOwnership(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	intruder, _ := api.signUp(t, "intruso@example.com")
	l := api.createListing(t, owner, validListingBody())
	path := "/listings/" + l.ID.String()

	noPrice := editListingBody()
	delete(noPrice, "price")
	rec := api.do(t, http.MethodPatch, path, noPrice, owner)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "price", decodeBody[map[string]string](t, rec)["field"])

	assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodPatch, path, "não é objeto", owner).Code)
	assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodPatch, "/listings/nao-e-uuid", editListingBody(), owner).Code)
	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodPatch, "/listings/00000000-0000-0000-0000-000000000000", editListingBody(), owner).Code)
	assert.Equal(t, http.StatusUnauthorized, api.do(t, http.MethodPatch, path, editListingBody(), "").Code)

	rec = api.do(t, http.MethodPatch, path, editListingBody(), intruder)
	assert.Equal(t, http.StatusForbidden, rec.Code, "a mesma resposta de renovar anúncio alheio")
	assert.Equal(t, service.ErrForbidden.Error(), decodeBody[map[string]string](t, rec)["error"])

	detail := decodeBody[map[string]any](t, api.do(t, http.MethodGet, path, nil, owner))
	assert.Equal(t, "Sofá 3 lugares", detail["title"], "nenhuma tentativa recusada mudou o anúncio")
}

// Editar exige cadastro completo (403 com a recusa do /me); remover foto não, nem em
// anúncio vendido.
func TestListingRoutes_IncompleteOwnerEditRefusedButCanRemovePhoto(t *testing.T) {
	api := newTestAPI(t)
	token, id := api.signUp(t, "incompleto@example.com")
	l := api.createListing(t, token, validListingBody())
	path := "/listings/" + l.ID.String()
	png := tinyPNG()
	require.Equal(t, http.StatusOK, api.upload(t, path+"/photos", "photos", [][]byte{png}, token).Code)
	require.Equal(t, http.StatusOK, api.do(t, http.MethodPatch, path+"/status", map[string]string{"status": "sold"}, token).Code)
	api.users.Edit(id, func(u *domain.User) { u.EmailConfirmedAt = nil })

	rec := api.do(t, http.MethodPatch, path, editListingBody(), token)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, service.ConfirmEmailToPublish, decodeBody[map[string]string](t, rec)["error"])

	rec = api.do(t, http.MethodDelete, path+"/photos/0", nil, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Empty(t, decodeBody[domain.Listing](t, rec).Photos)
	assert.Empty(t, api.files.Keys(), "o arquivo sai do armazenamento")
}

func TestListingRoutes_RemovePhoto(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "fotos@example.com")
	intruder, _ := api.signUp(t, "outro@example.com")
	l := api.createListing(t, owner, validListingBody())
	path := "/listings/" + l.ID.String()
	png := tinyPNG()
	six := [][]byte{png, png, png, png, png, png}
	rec := api.upload(t, path+"/photos", "photos", six, owner)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	photos := decodeBody[domain.Listing](t, rec).Photos

	for _, n := range []string{"6", "-1", "abc", "1.5"} {
		rec := api.do(t, http.MethodDelete, path+"/photos/"+n, nil, owner)
		assert.Equal(t, http.StatusBadRequest, rec.Code, n)
		assert.Equal(t, "photo", decodeBody[map[string]string](t, rec)["field"], n)
	}
	assert.Equal(t, http.StatusForbidden, api.do(t, http.MethodDelete, path+"/photos/0", nil, intruder).Code)
	assert.Equal(t, http.StatusUnauthorized, api.do(t, http.MethodDelete, path+"/photos/0", nil, "").Code)
	assert.Len(t, api.files.Keys(), 6, "nenhuma tentativa recusada apagou arquivo")

	rec = api.do(t, http.MethodDelete, path+"/photos/2", nil, owner)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, append(append([]string{}, photos[:2]...), photos[3:]...), decodeBody[domain.Listing](t, rec).Photos)
	assert.NotContains(t, api.files.Keys(), strings.TrimPrefix(photos[2], "http://files.test/"))

	// Com uma vaga, dá para enviar de novo até o limite de 6.
	rec = api.upload(t, path+"/photos", "photos", [][]byte{png}, owner)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Len(t, decodeBody[domain.Listing](t, rec).Photos, 6)
	assert.Equal(t, http.StatusBadRequest, api.upload(t, path+"/photos", "photos", [][]byte{png}, owner).Code)
}

// O app manda a URL da foto junto do índice: duplo clique ou tela desatualizada dá 409
// e não apaga outra foto.
func TestListingRoutes_RemovePhotoStaleIndex409(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "duplo@example.com")
	l := api.createListing(t, owner, validListingBody())
	path := "/listings/" + l.ID.String()
	png := tinyPNG()
	rec := api.upload(t, path+"/photos", "photos", [][]byte{png, png}, owner)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	photos := decodeBody[domain.Listing](t, rec).Photos
	del := path + "/photos/0?url=" + url.QueryEscape(photos[0])

	rec = api.do(t, http.MethodDelete, del, nil, owner)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, []string{photos[1]}, decodeBody[domain.Listing](t, rec).Photos)

	rec = api.do(t, http.MethodDelete, del, nil, owner)
	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, "As fotos do anúncio mudaram; recarregue a página", decodeBody[map[string]string](t, rec)["error"])
	got := decodeBody[domain.Listing](t, api.do(t, http.MethodGet, path, nil, owner))
	assert.Equal(t, []string{photos[1]}, got.Photos, "a outra foto fica")
	assert.Len(t, api.files.Keys(), 1)
}

// PUT /listings/:id/photos/:n troca a foto no mesmo lugar (campo multipart `photo`); o
// ?url= confere a posição, como na remoção.
func TestListingRoutes_ReplacePhoto(t *testing.T) {
	api := newTestAPI(t)
	owner, ownerID := api.signUp(t, "troca@example.com")
	intruder, _ := api.signUp(t, "intruso@example.com")
	l := api.createListing(t, owner, validListingBody())
	path := "/listings/" + l.ID.String()
	png := tinyPNG()
	rec := api.upload(t, path+"/photos", "photos", [][]byte{png, png, png}, owner)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	photos := decodeBody[domain.Listing](t, rec).Photos
	put := func(n, at, field string, files [][]byte, token string) *httptest.ResponseRecorder {
		return api.uploadWith(t, http.MethodPut, path+"/photos/"+n+"?url="+at, field, files, token)
	}
	at1 := url.QueryEscape(photos[1])

	assert.Equal(t, http.StatusUnauthorized, put("1", at1, "photo", [][]byte{png}, "").Code)
	assert.Equal(t, http.StatusForbidden, put("1", at1, "photo", [][]byte{png}, intruder).Code)
	for _, n := range []string{"3", "-1", "abc"} {
		rec := put(n, "", "photo", [][]byte{png}, owner)
		assert.Equal(t, http.StatusBadRequest, rec.Code, n)
		assert.Equal(t, "photo", decodeBody[map[string]string](t, rec)["field"], n)
	}
	rec = api.do(t, http.MethodPut, path+"/photos/1?url="+at1, nil, owner)
	assert.Equal(t, http.StatusBadRequest, rec.Code, "sem multipart")
	assert.Equal(t, "photos", decodeBody[map[string]string](t, rec)["field"])
	rec = put("1", at1, "photo", nil, owner)
	assert.Equal(t, http.StatusBadRequest, rec.Code, "sem arquivo")
	assert.Equal(t, "photos", decodeBody[map[string]string](t, rec)["field"])
	rec = put("1", at1, "photo", [][]byte{png, png}, owner)
	assert.Equal(t, http.StatusBadRequest, rec.Code, "mais de um arquivo")
	assert.Equal(t, "photos", decodeBody[map[string]string](t, rec)["field"])
	assert.Equal(t, http.StatusConflict, put("0", at1, "photo", [][]byte{png}, owner).Code, "URL de outra posição")
	assert.Len(t, api.files.Keys(), 3, "nenhuma recusa deixou arquivo novo")

	rec = put("1", at1, "photo", [][]byte{png}, owner)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := decodeBody[domain.Listing](t, rec).Photos
	require.Len(t, got, 3)
	assert.Equal(t, photos[0], got[0])
	assert.Equal(t, photos[2], got[2])
	assert.NotEqual(t, photos[1], got[1])
	assert.NotContains(t, api.files.Keys(), strings.TrimPrefix(photos[1], "http://files.test/"))
	assert.Len(t, api.files.Keys(), 3)

	// Cadastro incompleto não troca foto (como adicionar).
	api.users.Edit(ownerID, func(u *domain.User) { u.EmailConfirmedAt = nil })
	rec = put("0", url.QueryEscape(got[0]), "photo", [][]byte{png}, owner)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, service.ConfirmEmailToPublish, decodeBody[map[string]string](t, rec)["error"])
}
