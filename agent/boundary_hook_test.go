package agent_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3/sloggers/slogtest"
	"github.com/coder/coder/v2/agent"
	blp "github.com/coder/coder/v2/agent/boundarylogproxy"
	agentproto "github.com/coder/coder/v2/agent/proto"
)

// stubReporter satisfies blp.Reporter for use in unit tests.
type stubReporter struct{}

func (s *stubReporter) ReportBoundaryLogs(_ context.Context, _ *agentproto.ReportBoundaryLogsRequest) (*agentproto.ReportBoundaryLogsResponse, error) {
	return &agentproto.ReportBoundaryLogsResponse{}, nil
}

var _ blp.Reporter = (*stubReporter)(nil)

func TestMaybeTee_NoEnv_ReturnsBase(t *testing.T) {
	t.Parallel()

	t.Setenv("FORGE_BOUNDARY_SIEM", "")
	t.Setenv("FORGE_BOUNDARY_WAZUH", "")

	base := &stubReporter{}
	logger := slogtest.Make(t, nil)
	got := agent.MaybeTee(base, logger)

	require.Same(t, base, got, "MaybeTee must return base unchanged when env vars are absent")
}

func TestMaybeTee_WithSIEM_ReturnsTeeReporter(t *testing.T) {
	t.Parallel()

	t.Setenv("FORGE_BOUNDARY_SIEM", "http://siem.example.com")
	t.Setenv("FORGE_BOUNDARY_WAZUH", "")

	base := &stubReporter{}
	logger := slogtest.Make(t, nil)
	got := agent.MaybeTee(base, logger)

	require.NotSame(t, base, got, "MaybeTee must return a TeeReporter when FORGE_BOUNDARY_SIEM is set")
}

func TestMaybeTee_WithWazuh_ReturnsTeeReporter(t *testing.T) {
	t.Parallel()

	t.Setenv("FORGE_BOUNDARY_SIEM", "")
	t.Setenv("FORGE_BOUNDARY_WAZUH", "http://wazuh.example.com")

	base := &stubReporter{}
	logger := slogtest.Make(t, nil)
	got := agent.MaybeTee(base, logger)

	require.NotSame(t, base, got, "MaybeTee must return a TeeReporter when FORGE_BOUNDARY_WAZUH is set")
}
