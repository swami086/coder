package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/forge/aibridge/config"
)

func TestLoad_Defaults(t *testing.T) {
	t.Parallel()
	cfg := config.Load()
	require.False(t, cfg.Enabled, "FORGE_AIBRIDGE unset => disabled")
	require.False(t, cfg.BudgetEnforce)
	require.Empty(t, cfg.AtomicURL)
	require.Empty(t, cfg.OTelEndpoint)
	require.Empty(t, cfg.MCPPolicyPath)
}

func TestLoad_Enabled(t *testing.T) {
	// t.Parallel() omitted: Go 1.26 forbids t.Setenv with t.Parallel.
	t.Setenv("FORGE_AIBRIDGE", "1")
	t.Setenv("FORGE_AI_BUDGET_ENFORCE", "1")
	t.Setenv("FORGE_ATOMIC_URL", "http://atomic.example.com")
	t.Setenv("FORGE_OTEL_ENDPOINT", "http://otel.example.com:4318")
	t.Setenv("FORGE_MCP_POLICY_PATH", "/etc/forge/mcp-policy.yaml")

	cfg := config.Load()
	require.True(t, cfg.Enabled)
	require.True(t, cfg.BudgetEnforce)
	require.Equal(t, "http://atomic.example.com", cfg.AtomicURL)
	require.Equal(t, "http://otel.example.com:4318", cfg.OTelEndpoint)
	require.Equal(t, "/etc/forge/mcp-policy.yaml", cfg.MCPPolicyPath)
}
