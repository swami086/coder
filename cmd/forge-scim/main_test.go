package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetEnvOrDefault(t *testing.T) {
	t.Parallel()

	t.Run("returns default when env unset", func(t *testing.T) {
		t.Parallel()
		got := getEnvOrDefault("FORGE_SCIM_TEST_UNSET_VAR_XYZ", "fallback")
		require.Equal(t, "fallback", got)
	})
}
