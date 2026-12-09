package service_test

import (
	"os"
	"regexp"
	"testing"

	"example.com/cecap-marketplace/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A versão das regras do destaque que o app mostra e a que o backend grava no destaque
// precisam ser a mesma; e mudá-la não troca a dos termos.
func TestHighlightRulesVersion_MatchesTheApp(t *testing.T) {
	src, err := os.ReadFile("../../../frontend/src/lib/terms.ts")
	require.NoError(t, err)
	m := regexp.MustCompile(`HIGHLIGHT_RULES_VERSION = '([^']+)'`).FindSubmatch(src)
	require.NotNil(t, m, "terms.ts precisa exportar HIGHLIGHT_RULES_VERSION")
	assert.Equal(t, service.HighlightRulesVersion, string(m[1]))
	assert.NotEqual(t, service.TermsVersion, service.HighlightRulesVersion)
}
