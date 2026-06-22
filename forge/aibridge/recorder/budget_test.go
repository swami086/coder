package recorder_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3"
	"cdr.dev/slog/v3/sloggers/slogtest"
	"github.com/coder/coder/v2/forge/aibridge/recorder"
)

type stubBudgetSource struct {
	info recorder.BudgetInfo
	err  error
}

func (s *stubBudgetSource) BudgetFor(_ context.Context, _ string) (recorder.BudgetInfo, error) {
	return s.info, s.err
}

func TestBudgetGate_UnderBudget(t *testing.T) {
	t.Parallel()
	src := &stubBudgetSource{info: recorder.BudgetInfo{LimitUSD: 10, SpentUSD: 5}}
	gate := recorder.NewBudgetGate(src, true, slogtest.Make(t, nil).Leveled(slog.LevelDebug))
	require.NoError(t, gate.Check(context.Background(), "user-1"))
}

func TestBudgetGate_OverBudget_Enforce(t *testing.T) {
	t.Parallel()
	src := &stubBudgetSource{info: recorder.BudgetInfo{LimitUSD: 10, SpentUSD: 10}}
	gate := recorder.NewBudgetGate(src, true, slogtest.Make(t, nil).Leveled(slog.LevelDebug))
	err := gate.Check(context.Background(), "user-1")
	require.ErrorIs(t, err, recorder.ErrBudgetExceeded)
}

func TestBudgetGate_OverBudget_RecordOnly(t *testing.T) {
	t.Parallel()
	src := &stubBudgetSource{info: recorder.BudgetInfo{LimitUSD: 10, SpentUSD: 15}}
	gate := recorder.NewBudgetGate(src, false, slogtest.Make(t, nil).Leveled(slog.LevelDebug))
	require.NoError(t, gate.Check(context.Background(), "user-1"), "record-only: over budget must not return error")
}

func TestBudgetGate_SourceError_FailOpen(t *testing.T) {
	t.Parallel()
	src := &stubBudgetSource{err: errors.New("db unavailable")}
	gate := recorder.NewBudgetGate(src, true, slogtest.Make(t, nil).Leveled(slog.LevelDebug))
	require.NoError(t, gate.Check(context.Background(), "user-1"), "source error must fail-open")
}

func TestBudgetGate_ZeroLimit_Unlimited(t *testing.T) {
	t.Parallel()
	src := &stubBudgetSource{info: recorder.BudgetInfo{LimitUSD: 0, SpentUSD: 9999}}
	gate := recorder.NewBudgetGate(src, true, slogtest.Make(t, nil).Leveled(slog.LevelDebug))
	require.NoError(t, gate.Check(context.Background(), "user-1"), "zero limit means unlimited")
}
