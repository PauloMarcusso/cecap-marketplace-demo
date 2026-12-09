package ratelimit

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func newDistinctClock(limit int) (*Distinct, *time.Time) {
	clock := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	d := NewDistinct(limit, time.Hour)
	d.Now = func() time.Time { return clock }
	return d, &clock
}

func TestDistinct_ReopeningSameItemDoesNotSpend(t *testing.T) {
	d, _ := newDistinctClock(2)
	for i := 0; i < 20; i++ {
		assert.True(t, d.Allow("u", "a"), "abertura %d", i+1)
	}
	assert.True(t, d.Allow("u", "b"), "a segunda vaga continua livre")
}

func TestDistinct_RefusesNewItemOverLimitButKeepsOpenOnes(t *testing.T) {
	d, _ := newDistinctClock(3)
	assert.True(t, d.Allow("u", "a"))
	assert.True(t, d.Allow("u", "b"))
	assert.True(t, d.Allow("u", "c"))
	assert.False(t, d.Allow("u", "d"))
	assert.False(t, d.Allow("u", "d"), "recusa não gasta nem entra no conjunto")
	for _, item := range []string{"a", "b", "c", "a"} {
		assert.True(t, d.Allow("u", item), item)
	}
}

func TestDistinct_PerKey(t *testing.T) {
	d, _ := newDistinctClock(1)
	assert.True(t, d.Allow("u1", "a"))
	assert.False(t, d.Allow("u1", "b"))
	assert.True(t, d.Allow("u2", "b"))
}

func TestDistinct_WindowIsFixedAndResets(t *testing.T) {
	d, clock := newDistinctClock(1)
	assert.True(t, d.Allow("u", "a"))
	*clock = clock.Add(59 * time.Minute)
	assert.True(t, d.Allow("u", "a"), "reabrir não estende a janela")
	assert.False(t, d.Allow("u", "b"))
	*clock = clock.Add(2 * time.Minute)
	assert.True(t, d.Allow("u", "b"), "janela nova")
	assert.False(t, d.Allow("u", "a"), "conjunto recomeçou")
}

func TestDistinct_SweepsExpiredKeys(t *testing.T) {
	d, clock := newDistinctClock(1)
	d.Allow("u1", "a")
	d.Allow("u2", "a")
	assert.Equal(t, 2, d.Len())
	*clock = clock.Add(2 * time.Hour)
	d.Allow("u3", "a")
	assert.Equal(t, 1, d.Len())
}
