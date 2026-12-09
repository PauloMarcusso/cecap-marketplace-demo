// Package address consulta endereços por CEP em serviços externos.
package address

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"

	"example.com/cecap-marketplace/internal/service"
)

// ViaCEP implementa service.AddressLookup sobre a API pública do ViaCEP.
type ViaCEP struct {
	baseURL string
	client  *http.Client
}

func NewViaCEP(baseURL string) *ViaCEP {
	return &ViaCEP{baseURL: strings.TrimRight(baseURL, "/"), client: &http.Client{Timeout: 3 * time.Second}}
}

type viaCEPResponse struct {
	Bairro     string `json:"bairro"`
	Localidade string `json:"localidade"`
	UF         string `json:"uf"`
	// O ViaCEP responde "erro": true (às vezes "true") para CEP inexistente.
	Erro any `json:"erro"`
}

func (r viaCEPResponse) failed() bool {
	switch v := r.Erro.(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(v, "true")
	}
	return false
}

func (v *ViaCEP) Lookup(ctx context.Context, cep string) (service.Address, error) {
	digits := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, cep)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.baseURL+"/ws/"+digits+"/json/", nil)
	if err != nil {
		return service.Address{}, err
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return service.Address{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return service.Address{}, fmt.Errorf("viacep: status %d", resp.StatusCode)
	}
	var body viaCEPResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return service.Address{}, fmt.Errorf("viacep: resposta inválida: %w", err)
	}
	if body.failed() {
		return service.Address{}, service.ErrCEPNotFound
	}
	return service.Address{Neighborhood: body.Bairro, City: body.Localidade, State: body.UF}, nil
}
