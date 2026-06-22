package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetEnvOrDefault(t *testing.T) {
	t.Setenv("TEST_KEY_FORGE", "hello")
	require.Equal(t, "hello", getEnvOrDefault("TEST_KEY_FORGE", "default"))
}

func TestGetEnvOrDefault_FallsBack(t *testing.T) {
	t.Setenv("NONEXISTENT_FORGE_KEY", "")
	require.Equal(t, "default", getEnvOrDefault("NONEXISTENT_FORGE_KEY", "default"))
}

func TestParseDuration_Default(t *testing.T) {
	t.Setenv("FORGE_TEST_DURATION", "")
	d := parseDuration("FORGE_TEST_DURATION", 42)
	require.Equal(t, 42, int(d))
}

func TestParseIntEnv_Default(t *testing.T) {
	t.Setenv("FORGE_TEST_INT", "")
	require.Equal(t, 7, parseIntEnv("FORGE_TEST_INT", 7))
}

func TestParseWarnAt_Default(t *testing.T) {
	t.Setenv("FORGE_WARN_AT", "")
	durations := parseWarnAt()
	require.Len(t, durations, 3)
}
