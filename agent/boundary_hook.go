package agent

import (
	"os"

	"cdr.dev/slog/v3"
	blp "github.com/coder/coder/v2/agent/boundarylogproxy"
	forgeboundary "github.com/coder/coder/v2/forge/boundary"
)

// MaybeTee wraps base with a TeeReporter when FORGE_BOUNDARY_SIEM or
// FORGE_BOUNDARY_WAZUH is set. Returns base unchanged when both env vars are
// absent (zero overhead on default path).
// Single upstream call site: one flag-guarded line before RunForwarder.
func MaybeTee(base blp.Reporter, logger slog.Logger) blp.Reporter {
	otlpEndpoint := os.Getenv("FORGE_BOUNDARY_SIEM")
	wazuhEndpoint := os.Getenv("FORGE_BOUNDARY_WAZUH")
	if otlpEndpoint == "" && wazuhEndpoint == "" {
		return base
	}
	sink := forgeboundary.NewSIEMSink(otlpEndpoint, wazuhEndpoint, logger.Named("forge"))
	return forgeboundary.NewTeeReporter(base, sink, logger.Named("forge"))
}
