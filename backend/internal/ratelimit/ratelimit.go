// Package ratelimit conta tentativas por chave (IP, e-mail, conta) em janela fixa, em
// memória. Assume uma instância só da API, como o job de expiração.
package ratelimit

import (
	"fmt"
	"strconv"
	"sync"
	"time"
)

// Limiter deixa passar até Limit chamadas por chave a cada janela. A janela de uma chave
// começa na primeira chamada contada e não se estende com as recusadas.
type Limiter struct {
	limit  int
	window time.Duration
	Now    func() time.Time // substituível nos testes

	mu        sync.Mutex
	entries   map[string]entry
	nextSweep time.Time
}

type entry struct {
	count int
	reset time.Time // fim da janela
}

func New(limit int, window time.Duration) *Limiter {
	return &Limiter{limit: limit, window: window, Now: time.Now, entries: map[string]entry{}}
}

// Allow conta uma chamada da chave. Passando do limite, recusa sem contar e devolve
// quanto falta para a janela acabar.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.Now()
	e := l.current(key, now)
	if e.count >= l.limit {
		return false, e.reset.Sub(now)
	}
	e.count++
	l.entries[key] = e
	return true, 0
}

// Reserve conta uma chamada como Allow e devolve release, que desfaz essa contagem quando
// a chamada não deve gastar a cota (ex.: anúncio recusado pela validação). Reservar antes
// e devolver depois fecha a corrida de uma rajada em paralelo, que passaria toda por uma
// checagem feita antes de contar. release só mexe na janela em que reservou: virada a
// janela, não há o que devolver. Recusada, release é uma função que não faz nada.
func (l *Limiter) Reserve(key string) (release func(), ok bool, retry time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.Now()
	e := l.current(key, now)
	if e.count >= l.limit {
		return func() {}, false, e.reset.Sub(now)
	}
	e.count++
	l.entries[key] = e
	window := e.reset
	var once sync.Once
	return func() { once.Do(func() { l.release(key, window) }) }, true, 0
}

func (l *Limiter) release(key string, window time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.entries[key]
	if !ok || !e.reset.Equal(window) {
		return
	}
	if e.count > 1 {
		e.count--
		l.entries[key] = e
		return
	}
	// Sem nada contado, a janela recomeça na próxima chamada contada.
	delete(l.entries, key)
}

// Reset zera a contagem da chave (ex.: login certo).
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}

// Len é o número de chaves guardadas (para os testes da limpeza).
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.entries)
}

// current devolve a contagem viva da chave (janela nova se não houver ou se venceu) e,
// no máximo uma vez por janela, apaga as chaves vencidas para a memória não crescer sem
// fim. Chamar com o mutex travado.
func (l *Limiter) current(key string, now time.Time) entry {
	if !now.Before(l.nextSweep) {
		for k, e := range l.entries {
			if !now.Before(e.reset) {
				delete(l.entries, k)
			}
		}
		l.nextSweep = now.Add(l.window)
	}
	e, ok := l.entries[key]
	if !ok || !now.Before(e.reset) {
		return entry{reset: now.Add(l.window)}
	}
	return e
}

// Message é o texto da recusa, com os minutos arredondados para cima (mínimo 1).
func Message(retry time.Duration) string {
	n := int((retry + time.Minute - 1) / time.Minute)
	if n <= 1 {
		return "Muitas tentativas. Tente de novo em 1 minuto."
	}
	return fmt.Sprintf("Muitas tentativas. Tente de novo em %d minutos.", n)
}

// RetryAfterSeconds é o valor do cabeçalho Retry-After: segundos arredondados para cima,
// mínimo 1.
func RetryAfterSeconds(retry time.Duration) string {
	n := int64((retry + time.Second - 1) / time.Second)
	if n < 1 {
		n = 1
	}
	return strconv.FormatInt(n, 10)
}
