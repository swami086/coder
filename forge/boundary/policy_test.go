package boundary_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/forge/boundary"
)

func TestRenderBoundaryAllowlist_Empty(t *testing.T) {
	t.Parallel()
	p := &boundary.AgentEgressPolicy{Org: "acme"}
	out := p.RenderBoundaryAllowlist()
	require.Contains(t, out, "deny-by-default")
	require.NotContains(t, out, "api.openai.com")
}

func TestRenderBoundaryAllowlist_Domains(t *testing.T) {
	t.Parallel()
	p := &boundary.AgentEgressPolicy{
		Org:          "acme",
		AllowDomains: []string{"api.openai.com", "api.anthropic.com"},
	}
	out := p.RenderBoundaryAllowlist()
	require.Contains(t, out, "api.openai.com")
	require.Contains(t, out, "api.anthropic.com")
}

func TestRenderBoundaryAllowlist_Deduplicate(t *testing.T) {
	t.Parallel()
	p := &boundary.AgentEgressPolicy{
		Org:          "acme",
		AllowDomains: []string{"api.openai.com", "api.openai.com"},
	}
	out := p.RenderBoundaryAllowlist()
	count := strings.Count(out, "api.openai.com")
	require.Equal(t, 1, count, "duplicates must be collapsed")
}

func TestRenderBoundaryAllowlist_Sorted(t *testing.T) {
	t.Parallel()
	p := &boundary.AgentEgressPolicy{
		Org:          "acme",
		AllowDomains: []string{"zzz.example.com", "aaa.example.com"},
	}
	out := p.RenderBoundaryAllowlist()
	idxA := strings.Index(out, "aaa")
	idxZ := strings.Index(out, "zzz")
	require.Less(t, idxA, idxZ, "entries must be sorted")
}

func TestValidate_InvalidDomain(t *testing.T) {
	t.Parallel()
	p := &boundary.AgentEgressPolicy{
		Org:          "acme",
		AllowDomains: []string{"has space.com"},
	}
	require.Error(t, p.Validate())
}

func TestValidate_InvalidCIDR(t *testing.T) {
	t.Parallel()
	p := &boundary.AgentEgressPolicy{
		Org:        "acme",
		AllowCIDRs: []string{"not-a-cidr"},
	}
	require.Error(t, p.Validate())
}

func TestValidate_OK(t *testing.T) {
	t.Parallel()
	p := &boundary.AgentEgressPolicy{
		Org:          "acme",
		AllowDomains: []string{"api.openai.com"},
		AllowCIDRs:   []string{"10.0.0.0/8"},
	}
	require.NoError(t, p.Validate())
}
