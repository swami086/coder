package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseDuration(t *testing.T) {
	t.Setenv("TEST_DUR", "10m")
	require.Equal(t, 10*time.Minute, parseDuration("TEST_DUR", time.Hour))
}

func TestParseDuration_Default(t *testing.T) {
	// Unset env var returns the default.
	t.Setenv("TEST_DUR2", "")
	require.Equal(t, time.Hour, parseDuration("TEST_DUR2", time.Hour))
}

func TestParseDuration_Invalid(t *testing.T) {
	t.Setenv("TEST_DUR3", "not-a-duration")
	require.Equal(t, time.Hour, parseDuration("TEST_DUR3", time.Hour))
}
