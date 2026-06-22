package boundary_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/forge/boundary"
)

func TestRenderCiliumPolicy_DefaultDeny(t *testing.T) {
	t.Parallel()
	p := &boundary.AgentEgressPolicy{Org: "acme"}
	out := boundary.RenderCiliumPolicy("coder-workspaces", p)
	require.Contains(t, out, "egressDeny")
	require.Contains(t, out, "world", "default-deny must target world entity")
}

func TestRenderCiliumPolicy_DNSAlwaysAllowed(t *testing.T) {
	t.Parallel()
	p := &boundary.AgentEgressPolicy{Org: "acme"}
	out := boundary.RenderCiliumPolicy("coder-workspaces", p)
	require.Contains(t, out, "port: \"53\"", "DNS port must always be allowed")
}

func TestRenderCiliumPolicy_FQDNs(t *testing.T) {
	t.Parallel()
	p := &boundary.AgentEgressPolicy{
		Org:          "acme",
		AllowDomains: []string{"api.openai.com", "api.anthropic.com"},
	}
	out := boundary.RenderCiliumPolicy("coder-workspaces", p)
	require.Contains(t, out, "toFQDNs")
	require.Contains(t, out, "api.openai.com")
	require.Contains(t, out, "api.anthropic.com")
}

func TestRenderCiliumPolicy_CIDRs(t *testing.T) {
	t.Parallel()
	p := &boundary.AgentEgressPolicy{
		Org:        "acme",
		AllowCIDRs: []string{"10.0.0.0/8"},
	}
	out := boundary.RenderCiliumPolicy("coder-workspaces", p)
	require.Contains(t, out, "toCIDR")
	require.Contains(t, out, "10.0.0.0/8")
}

func TestRenderCiliumPolicy_Namespace(t *testing.T) {
	t.Parallel()
	p := &boundary.AgentEgressPolicy{Org: "acme"}
	out := boundary.RenderCiliumPolicy("my-namespace", p)
	require.Contains(t, out, "namespace: my-namespace")
}
