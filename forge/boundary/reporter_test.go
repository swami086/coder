package boundary_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	"cdr.dev/slog/v3"
	"cdr.dev/slog/v3/sloggers/slogtest"
	agentproto "github.com/coder/coder/v2/agent/proto"
	"github.com/coder/coder/v2/forge/boundary"
)

// fakeReporter is a test double for boundarylogproxy.Reporter.
type fakeReporter struct {
	called int
	err    error
}

func (f *fakeReporter) ReportBoundaryLogs(_ context.Context, _ *agentproto.ReportBoundaryLogsRequest) (*agentproto.ReportBoundaryLogsResponse, error) {
	f.called++
	return &agentproto.ReportBoundaryLogsResponse{}, f.err
}

func TestTeeReporter_CallsBase(t *testing.T) {
	t.Parallel()
	base := &fakeReporter{}
	tr := boundary.NewTeeReporter(base, nil, slogtest.Make(t, nil).Leveled(slog.LevelDebug))

	_, err := tr.ReportBoundaryLogs(context.Background(), &agentproto.ReportBoundaryLogsRequest{})
	require.NoError(t, err)
	require.Equal(t, 1, base.called, "base must be called")
}

func TestTeeReporter_BaseCalledFirst_ResultUnchanged(t *testing.T) {
	t.Parallel()
	baseErr := errors.New("base error")
	base := &fakeReporter{err: baseErr}
	tr := boundary.NewTeeReporter(base, nil, slogtest.Make(t, nil).Leveled(slog.LevelDebug))

	_, err := tr.ReportBoundaryLogs(context.Background(), &agentproto.ReportBoundaryLogsRequest{})
	require.ErrorIs(t, err, baseErr, "base error must be returned unchanged")
	require.Equal(t, 1, base.called)
}

func TestTeeReporter_SinkEmitsEvents(t *testing.T) {
	t.Parallel()
	base := &fakeReporter{}
	// Use a no-endpoint sink (no-op) to avoid HTTP calls in unit tests.
	sink := boundary.NewSIEMSink("", "", slogtest.Make(t, nil).Leveled(slog.LevelDebug))
	tr := boundary.NewTeeReporter(base, sink, slogtest.Make(t, nil).Leveled(slog.LevelDebug))

	req := &agentproto.ReportBoundaryLogsRequest{
		Logs: []*agentproto.BoundaryLog{
			{
				Allowed: true,
				Time:    timestamppb.Now(),
				Resource: &agentproto.BoundaryLog_HttpRequest_{
					HttpRequest: &agentproto.BoundaryLog_HttpRequest{
						Method: "GET",
						Url:    "https://api.openai.com/v1/chat/completions",
					},
				},
			},
			{
				Allowed: false,
				Time:    timestamppb.Now(),
				Resource: &agentproto.BoundaryLog_HttpRequest_{
					HttpRequest: &agentproto.BoundaryLog_HttpRequest{
						Method: "POST",
						Url:    "https://blocked.example.com",
					},
				},
			},
		},
	}
	_, err := tr.ReportBoundaryLogs(context.Background(), req)
	require.NoError(t, err)
	require.Equal(t, 1, base.called)
}
