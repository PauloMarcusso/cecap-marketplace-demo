package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Palavra repetida (com outra caixa também) entra uma vez só no filtro.
func TestSearchWords_RepeatedWordsOnce(t *testing.T) {
	words, err := searchWords("  aro Bicicleta ARO bicicleta aro ")
	require.NoError(t, err)
	assert.Equal(t, []string{"aro", "Bicicleta"}, words)
}
