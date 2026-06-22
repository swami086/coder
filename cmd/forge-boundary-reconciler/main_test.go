package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestParseDuration does not use t.Parallel at the top level because subtests
// call t.Setenv, which is incompatible with parallel ancestors in Go 1.26.
func TestParseDuration(t *testing.T) {
	t.Run("default when unset", func(t *testing.T) {
		got := parseDuration("FORGE_TEST_NONEXISTENT_VAR_XYZ", 30*time.Second)
		require.Equal(t, 30*time.Second, got)
	})

	t.Run("parses valid duration", func(t *testing.T) {
		t.Setenv("FORGE_TEST_DURATION_VAR", "1m")
		got := parseDuration("FORGE_TEST_DURATION_VAR", 30*time.Second)
		require.Equal(t, time.Minute, got)
	})

	t.Run("falls back on invalid duration", func(t *testing.T) {
		t.Setenv("FORGE_TEST_DURATION_BAD", "not-a-duration")
		got := parseDuration("FORGE_TEST_DURATION_BAD", 30*time.Second)
		require.Equal(t, 30*time.Second, got)
	})
}
