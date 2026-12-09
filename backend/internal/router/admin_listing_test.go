package router_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAdminListingRoutes_Remove(t *testing.T) {
	api := newTestAPI(t)
	owner, _ := api.signUp(t, "dono@example.com")
	admin := api.signUpAdmin(t, "admin@example.com")
	l := api.createListing(t, owner, validListingBody())
	path := "/admin/listings/" + l.ID.String() + "/remove"

	assert.Equal(t, http.StatusForbidden, api.do(t, http.MethodPost, path, map[string]string{"reason": "x"}, owner).Code)
	assert.Equal(t, http.StatusBadRequest, api.do(t, http.MethodPost, path, map[string]string{"reason": ""}, admin).Code)
	assert.Equal(t, http.StatusNoContent, api.do(t, http.MethodPost, path, map[string]string{"reason": "Golpe"}, admin).Code)
	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodGet, "/listings/"+l.ID.String(), nil, "").Code)
}

func TestVerificationRoutesAreGone(t *testing.T) {
	api := newTestAPI(t)
	admin := api.signUpAdmin(t, "admin@example.com")

	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodGet, "/me/verification", nil, admin).Code)
	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodPost, "/me/verification", nil, admin).Code)
	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodGet, "/admin/verifications", nil, admin).Code)
	assert.Equal(t, http.StatusNotFound, api.do(t, http.MethodPatch, "/admin/verifications/x/approve", nil, admin).Code)
}
