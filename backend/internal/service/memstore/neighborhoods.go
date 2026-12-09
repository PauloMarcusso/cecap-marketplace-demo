package memstore

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
)

type Neighborhoods struct {
	mu    sync.Mutex
	items []domain.Neighborhood
	// borders guarda cada fronteira uma vez, com o menor ID primeiro, como a tabela
	// neighborhood_borders (migration 000014).
	borders map[[2]uuid.UUID]bool
}

// NewNeighborhoods guarda os bairros dados; IDs zerados ganham um novo e tipo vazio vira bairro.
func NewNeighborhoods(n ...domain.Neighborhood) *Neighborhoods {
	s := &Neighborhoods{borders: map[[2]uuid.UUID]bool{}}
	for _, h := range n {
		if h.Kind == "" {
			h.Kind = domain.NeighborhoodBairro
		}
		if h.ID == uuid.Nil {
			h.ID = uuid.New()
		}
		s.items = append(s.items, h)
	}
	return s
}

// CecapNeighborhoods devolve os 3 bairros cadastrados pela migration 000006, com as
// fronteiras da migration 000014: Parque Cecap–Vila Barros e Parque Cecap–Vila Fátima.
func CecapNeighborhoods() *Neighborhoods {
	s := NewNeighborhoods(
		domain.Neighborhood{Name: "Parque Cecap", City: "Guarulhos", State: "SP"},
		domain.Neighborhood{Name: "Vila Barros", City: "Guarulhos", State: "SP"},
		domain.Neighborhood{Name: "Vila Fátima", City: "Guarulhos", State: "SP"},
	)
	cecap, barros, fatima := s.items[0].ID, s.items[1].ID, s.items[2].ID
	_ = s.AddBorder(context.Background(), cecap, barros)
	_ = s.AddBorder(context.Background(), cecap, fatima)
	return s
}

func (s *Neighborhoods) List(context.Context) ([]domain.Neighborhood, error) {
	return s.All(), nil
}

// All é um atalho de teste para ler os bairros sem contexto nem erro.
func (s *Neighborhoods) All() []domain.Neighborhood {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]domain.Neighborhood{}, s.items...)
}

// Ensure faz o papel do INSERT ... ON CONFLICT do repositório: acha o bairro ignorando
// caixa, acentos e espaços nas pontas, ou o cria. A trava evita duplicados simultâneos.
func (s *Neighborhoods) Ensure(_ context.Context, n domain.Neighborhood) (domain.Neighborhood, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range s.items {
		if h.Kind == n.Kind && fold(h.Name) == fold(n.Name) && fold(h.City) == fold(n.City) && fold(h.State) == fold(n.State) {
			return h, nil
		}
	}
	n.ID = uuid.New()
	s.items = append(s.items, n)
	return n, nil
}

// accents espelha o translate da função fold_text (migration 000011): só os acentos do
// português, para o memstore casar exatamente o que o Postgres casa.
var accents = strings.NewReplacer(
	"Á", "A", "À", "A", "Â", "A", "Ã", "A", "Ä", "A", "É", "E", "È", "E", "Ê", "E", "Ë", "E",
	"Í", "I", "Ì", "I", "Î", "I", "Ï", "I", "Ó", "O", "Ò", "O", "Ô", "O", "Õ", "O", "Ö", "O",
	"Ú", "U", "Ù", "U", "Û", "U", "Ü", "U", "Ç", "C",
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u", "ç", "c",
)

// fold é a fold_text do Postgres: lower(translate(btrim(s))). O btrim do SQL só tira
// espaços, então aqui também.
func fold(s string) string {
	return strings.ToLower(accents.Replace(strings.Trim(s, " ")))
}

func (s *Neighborhoods) byID(id uuid.UUID) (domain.Neighborhood, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range s.items {
		if h.ID == id {
			return h, true
		}
	}
	return domain.Neighborhood{}, false
}

// AddBorder faz o papel do INSERT ... ON CONFLICT DO NOTHING do repositório: o par é
// guardado uma vez, na ordem dos IDs, e repetido ou invertido não duplica.
func (s *Neighborhoods) AddBorder(_ context.Context, a, b uuid.UUID) error {
	if a == b {
		return errors.New("um bairro não faz fronteira consigo mesmo")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.borders[borderKey(a, b)] = true
	return nil
}

// Neighbors devolve os bairros que fazem fronteira com id, nos dois sentidos.
func (s *Neighborhoods) Neighbors(_ context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := []uuid.UUID{}
	for k := range s.borders {
		switch id {
		case k[0]:
			result = append(result, k[1])
		case k[1]:
			result = append(result, k[0])
		}
	}
	return result, nil
}

// borderKey põe o menor ID primeiro, na mesma ordem de bytes do uuid no Postgres.
func borderKey(a, b uuid.UUID) [2]uuid.UUID {
	if bytes.Compare(a[:], b[:]) > 0 {
		a, b = b, a
	}
	return [2]uuid.UUID{a, b}
}
