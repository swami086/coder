package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseDuration_Default(t *testing.T) {
	t.Setenv("FORGE_TEST_DUR", "")
	d := parseDuration("FORGE_TEST_DUR", time.Hour)
	require.Equal(t, time.Hour, d)
}

func TestParseDuration_Custom(t *testing.T) {
	t.Setenv("FORGE_TEST_DUR2", "2h")
	d := parseDuration("FORGE_TEST_DUR2", time.Hour)
	require.Equal(t, 2*time.Hour, d)
}

func TestParseWarnAt_Default(t *testing.T) {
	t.Setenv("FORGE_WARN_AT", "")
	w := parseWarnAt()
	require.Len(t, w, 3)
}

func TestSplitTrim(t *testing.T) {
	t.Parallel()
	require.Equal(t, []string{"a", "b", "c"}, splitTrim("a, b, c", ","))
}
