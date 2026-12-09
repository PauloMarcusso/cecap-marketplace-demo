package ratelimit_test

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/ratelimit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// clock é um relógio controlável: o teste anda com ele sem esperar.
type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func newLimiter(limit int, window time.Duration) (*ratelimit.Limiter, *clock) {
	c := &clock{now: time.Date(2026, 11, 5, 10, 0, 0, 0, time.UTC)}
	l := ratelimit.New(limit, window)
	l.Now = c.Now
	return l, c
}

func TestAllow_CountsUpToLimitThenRefusesUntilWindowEnds(t *testing.T) {
	l, c := newLimiter(3, time.Minute)
	for i := 0; i < 3; i++ {
		ok, _ := l.Allow("a")
		require.True(t, ok, "tentativa %d", i+1)
	}

	c.now = c.now.Add(20 * time.Second)
	ok, retry := l.Allow("a")
	assert.False(t, ok, "a 4ª passa do limite")
	assert.Equal(t, 40*time.Second, retry, "o tempo que falta para a janela acabar")

	ok, _ = l.Allow("b")
	assert.True(t, ok, "outra chave tem contador próprio")

	c.now = c.now.Add(40 * time.Second)
	ok, _ = l.Allow("a")
	assert.True(t, ok, "janela nova")
}

func TestAllow_RefusedCallsDoNotExtendTheWindow(t *testing.T) {
	l, c := newLimiter(1, time.Minute)
	l.Allow("a")
	for i := 0; i < 5; i++ {
		c.now = c.now.Add(10 * time.Second)
		ok, _ := l.Allow("a")
		require.False(t, ok)
	}
	c.now = c.now.Add(10 * time.Second)
	ok, _ := l.Allow("a")
	assert.True(t, ok)
}

// Falhas: Add conta sem checar, Check consulta sem contar, Reset zera.
func TestReserveReleaseAndReset(t *testing.T) {
	l, c := newLimiter(2, 15*time.Minute)

	release, ok, _ := l.Reserve("e")
	require.True(t, ok)
	release()
	assert.Equal(t, 0, l.Len(), "devolvida a única vaga, a chave sai do mapa")
	c.now = c.now.Add(2 * time.Minute)
	ok, _ = l.Allow("e")
	require.True(t, ok, "a vaga devolvida volta a valer")
	c.now = c.now.Add(5 * time.Minute)
	release, ok, _ = l.Reserve("e")
	require.True(t, ok, "segunda vaga")
	refused, ok, retry := l.Reserve("e")
	assert.False(t, ok, "chegou ao limite")
	assert.Equal(t, 10*time.Minute, retry, "a janela conta da primeira chamada que ficou contada")
	refused() // a recusada não contou: devolver não faz nada

	release()
	release() // devolver duas vezes vale uma
	ok, _ = l.Allow("e")
	assert.True(t, ok, "devolver libera uma vaga no limite")
	ok, _ = l.Allow("e")
	assert.False(t, ok, "só uma: a segunda devolução e a da recusada não criaram vaga")

	l.Reset("e")
	for i := 0; i < 2; i++ {
		ok, _ = l.Allow("e")
		require.True(t, ok, "Reset zera (%d)", i+1)
	}
	c.now = c.now.Add(15 * time.Minute)
	ok, _ = l.Allow("e")
	assert.True(t, ok, "a janela venceu")
}

// Uma vaga reservada no fim de uma janela e devolvida já na seguinte não pode desfazer a
// contagem da janela nova.
func TestReleaseAfterWindowRolledOverDoesNothing(t *testing.T) {
	l, c := newLimiter(1, time.Minute)
	release, ok, _ := l.Reserve("e")
	require.True(t, ok)

	c.now = c.now.Add(time.Minute) // janela nova
	ok, _ = l.Allow("e")
	require.True(t, ok, "chamada contada na janela nova")
	release()

	ok, _ = l.Allow("e")
	assert.False(t, ok, "a devolução da janela velha não libera vaga na nova")
}

// Chaves vencidas saem do mapa na varredura, que roda no máximo uma vez por janela.
func TestSweepRemovesExpiredKeys(t *testing.T) {
	l, c := newLimiter(5, time.Minute)
	for i := 0; i < 100; i++ {
		l.Allow(fmt.Sprintf("ip-%d", i))
	}
	assert.Equal(t, 100, l.Len())

	c.now = c.now.Add(30 * time.Second)
	l.Allow("novo")
	assert.Equal(t, 101, l.Len(), "nada venceu ainda")

	c.now = c.now.Add(time.Minute)
	l.Allow("outro")
	assert.Equal(t, 1, l.Len(), "só a chave desta janela fica")
}

func TestConcurrentUseCountsEveryCall(t *testing.T) {
	l, _ := newLimiter(50, time.Minute)
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, _ := l.Allow("a")
			release, _, _ := l.Reserve("b")
			release()
			if ok {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	assert.Equal(t, 50, allowed)
}

func TestMessage(t *testing.T) {
	cases := map[time.Duration]string{
		time.Second:                  "Muitas tentativas. Tente de novo em 1 minuto.",
		time.Minute:                  "Muitas tentativas. Tente de novo em 1 minuto.",
		time.Minute + time.Second:    "Muitas tentativas. Tente de novo em 2 minutos.",
		14*time.Minute + time.Second: "Muitas tentativas. Tente de novo em 15 minutos.",
		0:                            "Muitas tentativas. Tente de novo em 1 minuto.",
	}
	for d, want := range cases {
		assert.Equal(t, want, ratelimit.Message(d), d.String())
	}
}

func TestRetryAfterSeconds(t *testing.T) {
	assert.Equal(t, "40", ratelimit.RetryAfterSeconds(40*time.Second))
	assert.Equal(t, "41", ratelimit.RetryAfterSeconds(40*time.Second+time.Millisecond), "arredonda para cima")
	assert.Equal(t, "1", ratelimit.RetryAfterSeconds(0), "nunca menos de 1")
}
