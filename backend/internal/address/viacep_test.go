package address_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/cecap-marketplace/internal/address"
	"example.com/cecap-marketplace/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestViaCEP_ReturnsAddress(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"bairro":"Parque Cecap","localidade":"Guarulhos","uf":"SP"}`))
	}))
	defer srv.Close()

	got, err := address.NewViaCEP(srv.URL).Lookup(context.Background(), "07190-050")

	require.NoError(t, err)
	assert.Equal(t, service.Address{Neighborhood: "Parque Cecap", City: "Guarulhos", State: "SP"}, got)
	assert.Equal(t, "/ws/07190050/json/", gotPath)
}

func TestViaCEP_ErroIsNotFound(t *testing.T) {
	for name, body := range map[string]string{
		"bool":   `{"erro": true}`,
		"string": `{"erro": "true"}`,
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(body))
			}))
			defer srv.Close()

			_, err := address.NewViaCEP(srv.URL).Lookup(context.Background(), "99999999")

			assert.ErrorIs(t, err, service.ErrCEPNotFound)
		})
	}
}

func TestViaCEP_ServerErrorIsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	_, err := address.NewViaCEP(srv.URL).Lookup(context.Background(), "07190050")

	require.Error(t, err)
	assert.NotErrorIs(t, err, service.ErrCEPNotFound)
}
