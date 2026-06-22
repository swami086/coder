package recorder_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/forge/aibridge/recorder"
)

func TestInMemoryBudgetSource_Unlimited(t *testing.T) {
	t.Parallel()
	src := recorder.NewInMemoryBudgetSource(recorder.BudgetConfig{}, slog.Make())
	info, err := src.BudgetFor(context.Background(), "user-1")
	require.NoError(t, err)
	require.Equal(t, 0.0, info.LimitUSD, "zero limit means unlimited")
}

func TestInMemoryBudgetSource_DefaultLimit(t *testing.T) {
	t.Parallel()
	src := recorder.NewInMemoryBudgetSource(recorder.BudgetConfig{DefaultLimitUSD: 10.0}, slog.Make())
	info, err := src.BudgetFor(context.Background(), "user-1")
	require.NoError(t, err)
	require.Equal(t, 10.0, info.LimitUSD)
	require.Equal(t, 0.0, info.SpentUSD)
}

func TestInMemoryBudgetSource_AddSpend(t *testing.T) {
	t.Parallel()
	src := recorder.NewInMemoryBudgetSource(recorder.BudgetConfig{DefaultLimitUSD: 10.0}, slog.Make())
	src.AddSpend("user-1", 3.50)
	src.AddSpend("user-1", 2.25)
	info, err := src.BudgetFor(context.Background(), "user-1")
	require.NoError(t, err)
	require.InDelta(t, 5.75, info.SpentUSD, 0.001)
}

func TestInMemoryBudgetSource_PerUserOverride(t *testing.T) {
	t.Parallel()
	cfg := recorder.BudgetConfig{
		DefaultLimitUSD: 5.0,
		Users:           map[string]float64{"vip-user": 100.0},
	}
	src := recorder.NewInMemoryBudgetSource(cfg, slog.Make())
	info, err := src.BudgetFor(context.Background(), "vip-user")
	require.NoError(t, err)
	require.Equal(t, 100.0, info.LimitUSD)
}

func TestLoadBudgetConfig(t *testing.T) {
	t.Parallel()
	yamlContent := "default_limit_usd: 15.50\nusers:\n  abc: 50.0\n"
	dir := t.TempDir()
	f := filepath.Join(dir, "budget.yaml")
	require.NoError(t, os.WriteFile(f, []byte(yamlContent), 0o600))

	cfg, err := recorder.LoadBudgetConfig(f)
	require.NoError(t, err)
	require.InDelta(t, 15.50, cfg.DefaultLimitUSD, 0.001)
	require.InDelta(t, 50.0, cfg.Users["abc"], 0.001)
}
