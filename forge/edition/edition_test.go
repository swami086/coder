package edition_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/forge/edition"
)

func TestLoad_DefaultsCommunity(t *testing.T) {
	t.Setenv("FORGE_EDITION", "")
	require.Equal(t, edition.Community, edition.Load())
}

func TestLoad_Enterprise(t *testing.T) {
	t.Setenv("FORGE_EDITION", "enterprise")
	require.Equal(t, edition.Enterprise, edition.Load())
}

func TestIsEnterprise(t *testing.T) {
	t.Setenv("FORGE_EDITION", "enterprise")
	require.True(t, edition.IsEnterprise())
}

func TestIsCommunity(t *testing.T) {
	t.Setenv("FORGE_EDITION", "")
	require.False(t, edition.IsEnterprise())
}
