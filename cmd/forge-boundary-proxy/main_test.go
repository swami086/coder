package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMatchHost_Exact(t *testing.T) {
	t.Parallel()
	require.True(t, matchHost("api.example.com", "api.example.com"))
	require.False(t, matchHost("api.example.com", "other.example.com"))
}

func TestMatchHost_Wildcard(t *testing.T) {
	t.Parallel()
	require.True(t, matchHost("*.example.com", "api.example.com"))
	require.True(t, matchHost("*.example.com", "sub.api.example.com"))
	require.False(t, matchHost("*.example.com", "example.com"))
}

func TestEgressPolicy_IsAllowed(t *testing.T) {
	t.Parallel()
	policy := &EgressPolicy{AllowedHosts: []string{"ai-gateway.forge.internal", "*.pypi.org"}}
	require.True(t, policy.IsAllowed("ai-gateway.forge.internal"))
	require.True(t, policy.IsAllowed("pypi.org.pypi.org")) // suffix match
	require.False(t, policy.IsAllowed("api.openai.com"))
}

func TestLoadPolicy_Empty(t *testing.T) {
	t.Parallel()
	p, err := loadPolicy("")
	require.NoError(t, err)
	require.Empty(t, p.AllowedHosts)
}
