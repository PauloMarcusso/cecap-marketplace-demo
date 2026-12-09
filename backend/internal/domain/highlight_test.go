package domain_test

import (
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/stretchr/testify/assert"
)

func TestMaxConcurrent(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	day := func(n int) *time.Time { v := base.AddDate(0, 0, n); return &v }
	p := func(from, until *time.Time) domain.HighlightPeriod {
		return domain.HighlightPeriod{From: from, Until: until}
	}
	from, until := *day(0), *day(10)

	assert.Equal(t, 0, domain.MaxConcurrent(nil, from, until))
	// dois em sequência (um acaba quando o outro começa) não contam juntos
	assert.Equal(t, 1, domain.MaxConcurrent([]domain.HighlightPeriod{p(day(0), day(3)), p(day(3), day(6))}, from, until))
	// três que se cruzam num dia só
	assert.Equal(t, 3, domain.MaxConcurrent([]domain.HighlightPeriod{
		p(day(0), day(4)), p(day(2), day(5)), p(day(3), day(8)), p(day(6), day(9)),
	}, from, until))
	// fora da janela não conta; sem limite conta a janela inteira
	assert.Equal(t, 1, domain.MaxConcurrent([]domain.HighlightPeriod{p(day(-5), day(0)), p(day(10), day(12)), p(nil, nil)}, from, until))
	// muitos no total, mas nunca mais de 2 ao mesmo tempo
	assert.Equal(t, 2, domain.MaxConcurrent([]domain.HighlightPeriod{
		p(day(0), day(2)), p(day(1), day(3)), p(day(2), day(4)), p(day(3), day(5)), p(day(4), day(6)), p(day(5), day(7)),
	}, from, until))
}
