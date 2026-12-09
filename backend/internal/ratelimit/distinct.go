package ratelimit

import (
	"sync"
	"time"
)

// ContactViewWindow é a janela fixa do limite de contatos abertos por conta; main.go e os
// testes usam esta única fonte.
const ContactViewWindow = 30 * time.Minute

// Distinct deixa cada chave (conta) ver até Limit itens diferentes (anúncios) por janela.
// Repetir um item já liberado na janela não gasta vaga e é sempre liberado, mesmo com a
// cota cheia. A janela de uma chave começa no primeiro item contado e é fixa. Em memória,
// instância única da API.
type Distinct struct {
	limit  int
	window time.Duration
	Now    func() time.Time // substituível nos testes

	mu        sync.Mutex
	entries   map[string]distinctEntry
	nextSweep time.Time
}

type distinctEntry struct {
	items map[string]struct{}
	reset time.Time
}

func NewDistinct(limit int, window time.Duration) *Distinct {
	return &Distinct{limit: limit, window: window, Now: time.Now, entries: map[string]distinctEntry{}}
}

// Allow diz se a chave pode ver o item: sim se já viu na janela (sem gastar), ou se ainda
// há vaga (e então o item entra no conjunto). Item novo com a cota cheia: false, sem guardar.
func (d *Distinct) Allow(key, item string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.Now()
	if !now.Before(d.nextSweep) {
		for k, e := range d.entries {
			if !now.Before(e.reset) {
				delete(d.entries, k)
			}
		}
		d.nextSweep = now.Add(d.window)
	}
	e, ok := d.entries[key]
	if !ok || !now.Before(e.reset) {
		e = distinctEntry{items: map[string]struct{}{}, reset: now.Add(d.window)}
	}
	if _, seen := e.items[item]; seen {
		return true
	}
	if len(e.items) >= d.limit {
		return false
	}
	e.items[item] = struct{}{}
	d.entries[key] = e
	return true
}

// Len é o número de chaves guardadas (para os testes da limpeza).
func (d *Distinct) Len() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.entries)
}
