package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGuardSeed(t *testing.T) {
	for _, env := range []string{"", "production", " Production ", "Foo", "staging"} {
		err := guardSeed(env)
		if assert.Error(t, err, "%q deve recusar", env) {
			assert.Contains(t, err.Error(), "APP_ENV")
		}
	}
	for _, env := range []string{"development", " Development ", "DEVELOPMENT"} {
		assert.NoError(t, guardSeed(env), "%q deve aceitar", env)
	}
}
