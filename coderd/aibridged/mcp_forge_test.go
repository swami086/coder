package aibridged

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"

	forgemcp "github.com/coder/coder/v2/forge/aibridge/mcp"
	"github.com/coder/coder/v2/testutil"
)

// TestMCPProxyFactory_PolicyFieldLoaded verifies that NewMCPProxyFactory
// loads a policy from FORGE_MCP_POLICY_PATH when set.
func TestMCPProxyFactory_PolicyFieldLoaded(t *testing.T) {
	policyYAML := []byte("rules:\n  - server: coder\n    tools: [\"*\"]\n")
	dir := t.TempDir()
	policyFile := filepath.Join(dir, "policy.yaml")
	require.NoError(t, os.WriteFile(policyFile, policyYAML, 0o600))

	t.Setenv("FORGE_MCP_POLICY_PATH", policyFile)
	factory := NewMCPProxyFactory(testutil.Logger(t), otel.Tracer("aibridged_test"), nil)

	require.True(t, factory.policy.Allowed("coder", "any-tool"),
		"expected 'coder' server with wildcard tools to be allowed")
	require.False(t, factory.policy.Allowed("unknown-server", "any-tool"),
		"expected unknown server to be denied")
}

// TestMCPProxyFactory_PolicyFilter verifies that proxiers for servers not in
// the policy are removed from the result.
func TestMCPProxyFactory_PolicyFilter(t *testing.T) {
	t.Parallel()

	policyYAML := []byte("rules:\n  - server: allowed\n    tools: [\"*\"]\n")
	dir := t.TempDir()
	policyFile := filepath.Join(dir, "policy.yaml")
	require.NoError(t, os.WriteFile(policyFile, policyYAML, 0o600))

	policy, err := forgemcp.LoadPolicy(policyFile)
	require.NoError(t, err)

	proxiers := map[string]struct{}{
		"allowed":  {},
		"blocked":  {},
		"internal": {},
	}
	filtered := filterProxiersByPolicy(proxiers, policy)
	require.Contains(t, filtered, "allowed")
	require.NotContains(t, filtered, "blocked")
	require.NotContains(t, filtered, "internal")
}
