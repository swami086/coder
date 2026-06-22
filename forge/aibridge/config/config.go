// Package config loads Forge AI Bridge configuration from environment variables.
package config

import "os"

// Config holds Forge AI Bridge runtime settings. All fields have safe defaults:
// disabled means no-op, empty sink URLs mean no fan-out.
type Config struct {
	// Enabled activates the ForgeRecorder when true (FORGE_AIBRIDGE=1).
	Enabled bool
	// BudgetEnforce causes RecordInterception to return an error when the
	// budget is exceeded, aborting the upstream LLM call. When false the
	// event is recorded but the call proceeds (observe-only mode).
	BudgetEnforce bool
	// AtomicURL is the provenance sink endpoint (FORGE_ATOMIC_URL).
	AtomicURL string
	// OTelEndpoint is the OpenTelemetry collector endpoint (FORGE_OTEL_ENDPOINT).
	OTelEndpoint string
	// MCPPolicyPath is the path to the MCP allow-list YAML (FORGE_MCP_POLICY_PATH).
	MCPPolicyPath string
}

// Load reads Forge AI Bridge configuration from environment variables.
// Missing or invalid values fall back to safe defaults (all features off).
func Load() Config {
	return Config{
		Enabled:       os.Getenv("FORGE_AIBRIDGE") == "1",
		BudgetEnforce: os.Getenv("FORGE_AI_BUDGET_ENFORCE") == "1",
		AtomicURL:     os.Getenv("FORGE_ATOMIC_URL"),
		OTelEndpoint:  os.Getenv("FORGE_OTEL_ENDPOINT"),
		MCPPolicyPath: os.Getenv("FORGE_MCP_POLICY_PATH"),
	}
}
