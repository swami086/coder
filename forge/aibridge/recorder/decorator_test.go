package recorder_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3"
	"cdr.dev/slog/v3/sloggers/slogtest"
	aibrecorder "github.com/coder/coder/v2/aibridge/recorder"
	"github.com/coder/coder/v2/forge/aibridge/recorder"
)

// fakeRecorder records which methods were called.
type fakeRecorder struct {
	interceptions []*aibrecorder.InterceptionRecord
	tokens        []*aibrecorder.TokenUsageRecord
	recordErr     error
}

func (f *fakeRecorder) RecordInterception(_ context.Context, r *aibrecorder.InterceptionRecord) error {
	if f.recordErr != nil {
		return f.recordErr
	}
	f.interceptions = append(f.interceptions, r)
	return nil
}

func (f *fakeRecorder) RecordInterceptionEnded(_ context.Context, _ *aibrecorder.InterceptionRecordEnded) error {
	return nil
}

func (f *fakeRecorder) RecordTokenUsage(_ context.Context, r *aibrecorder.TokenUsageRecord) error {
	f.tokens = append(f.tokens, r)
	return nil
}

func (f *fakeRecorder) RecordPromptUsage(_ context.Context, _ *aibrecorder.PromptUsageRecord) error {
	return nil
}

func (f *fakeRecorder) RecordToolUsage(_ context.Context, _ *aibrecorder.ToolUsageRecord) error {
	return nil
}

func (f *fakeRecorder) RecordModelThought(_ context.Context, _ *aibrecorder.ModelThoughtRecord) error {
	return nil
}

func makeLogger(t *testing.T) slog.Logger {
	t.Helper()
	return slogtest.Make(t, nil).Leveled(slog.LevelDebug)
}

func TestForgeRecorder_BudgetAllow_CallsBase(t *testing.T) {
	t.Parallel()
	base := &fakeRecorder{}
	src := &stubBudgetSource{info: recorder.BudgetInfo{LimitUSD: 10, SpentUSD: 1}}
	gate := recorder.NewBudgetGate(src, true, makeLogger(t))
	fr := recorder.NewForgeRecorder(base, gate, nil, makeLogger(t))

	req := &aibrecorder.InterceptionRecord{ID: "1", InitiatorID: "user-1"}
	require.NoError(t, fr.RecordInterception(context.Background(), req))
	require.Len(t, base.interceptions, 1)
}

func TestForgeRecorder_BudgetDeny_BaseNotCalled(t *testing.T) {
	t.Parallel()
	base := &fakeRecorder{}
	src := &stubBudgetSource{info: recorder.BudgetInfo{LimitUSD: 10, SpentUSD: 10}}
	gate := recorder.NewBudgetGate(src, true, makeLogger(t))
	fr := recorder.NewForgeRecorder(base, gate, nil, makeLogger(t))

	req := &aibrecorder.InterceptionRecord{ID: "1", InitiatorID: "user-1"}
	err := fr.RecordInterception(context.Background(), req)
	require.ErrorIs(t, err, recorder.ErrBudgetExceeded, "enforce mode must deny")
	require.Empty(t, base.interceptions, "base must not be called when denied")
}

func TestForgeRecorder_SinkError_DoesNotFailRequest(t *testing.T) {
	t.Parallel()
	base := &fakeRecorder{}
	src := &stubBudgetSource{info: recorder.BudgetInfo{}}
	gate := recorder.NewBudgetGate(src, true, makeLogger(t))

	// errSink always returns an error.
	errSink := &errAlwaysSink{}
	fr := recorder.NewForgeRecorder(base, gate, errSink, makeLogger(t))

	req := &aibrecorder.InterceptionRecord{ID: "1", InitiatorID: "user-1"}
	require.NoError(t, fr.RecordInterception(context.Background(), req), "sink error must not propagate")
}

type errAlwaysSink struct{}

func (e *errAlwaysSink) EmitInterception(_ context.Context, _ *aibrecorder.InterceptionRecord) error {
	return errSinkFailed
}

func (e *errAlwaysSink) EmitToken(_ context.Context, _ *aibrecorder.TokenUsageRecord) error {
	return errSinkFailed
}

var errSinkFailed = errors.New("sink failed")
