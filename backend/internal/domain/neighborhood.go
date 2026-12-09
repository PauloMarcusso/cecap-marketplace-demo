package domain

import "github.com/google/uuid"

// NeighborhoodKind diz se o bairro é um bairro de fato ou a cidade toda (CEP sem bairro,
// como em cidades com CEP único).
type NeighborhoodKind string

const (
	NeighborhoodBairro NeighborhoodKind = "bairro"
	NeighborhoodCidade NeighborhoodKind = "cidade"
)

type Neighborhood struct {
	ID    uuid.UUID        `json:"id"`
	Name  string           `json:"name"`
	City  string           `json:"city"`
	State string           `json:"state"`
	Kind  NeighborhoodKind `json:"kind"`
}

// Label é o nome do bairro como o admin o lê: a cidade toda vem como "Cunha (cidade toda)".
func (n Neighborhood) Label() string {
	if n.Kind == NeighborhoodCidade {
		return n.Name + " (cidade toda)"
	}
	return n.Name
}

// AdminNeighborhood é uma linha da lista de bairros do admin, com os números do bairro.
type AdminNeighborhood struct {
	Neighborhood
	// Users são as contas ligadas ao bairro; ActiveListings, os anúncios ativos nele;
	// Borders, as fronteiras (pares) em que ele entra.
	Users          int `json:"users"`
	ActiveListings int `json:"active_listings"`
	Borders        int `json:"borders"`
}

// NeighborhoodMerge é o que a junção de dois bairros faz, com os números que o admin vê
// antes de confirmar. Keep é o bairro que fica e Leaving o que sai.
type NeighborhoodMerge struct {
	Keep    Neighborhood `json:"keep"`
	Leaving Neighborhood `json:"leaving"`
	// Users e Listings (em qualquer status) são os que passam de Leaving para Keep.
	Users    int `json:"users"`
	Listings int `json:"listings"`
	// BordersMoved são as fronteiras de Leaving que Keep passa a ter; BordersDiscarded,
	// as que se perdem por já existirem em Keep ou por serem o par entre os dois.
	BordersMoved     int `json:"borders_moved"`
	BordersDiscarded int `json:"borders_discarded"`
}
