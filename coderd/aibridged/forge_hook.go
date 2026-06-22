package aibridged

import (
	"context"
	"os"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/aibridge/recorder"
	forgeconfig "github.com/coder/coder/v2/forge/aibridge/config"
	forgerecorder "github.com/coder/coder/v2/forge/aibridge/recorder"
)

// MaybeWrap wraps base with the ForgeRecorder when FORGE_AIBRIDGE=1 is set in
// the environment. When the feature flag is off the function returns base
// unchanged so there is zero overhead on the default path.
//
// This is the single upstream call site: one flag-guarded line in pool.go
// immediately after the recorder is constructed.
func MaybeWrap(base recorder.Recorder, logger slog.Logger) recorder.Recorder {
	cfg := forgeconfig.Load()
	if !cfg.Enabled {
		return base
	}

	fLogger := logger.Named("forge")

	// Load budget config from the YAML file at FORGE_AI_BUDGET_CONFIG.
	// On error, log a warning and proceed with an unlimited (zero-limit) config.
	budgetCfg, err := forgerecorder.LoadBudgetConfig(os.Getenv("FORGE_AI_BUDGET_CONFIG"))
	if err != nil {
		fLogger.Warn(context.Background(), "forge: failed to load budget config, defaulting to unlimited",
			slog.Error(err))
	}
	budgetSrc := forgerecorder.NewInMemoryBudgetSource(budgetCfg, fLogger)
	gate := forgerecorder.NewBudgetGate(budgetSrc, cfg.BudgetEnforce, fLogger)

	atomicSink := forgerecorder.NewAtomicSink(cfg.AtomicURL, fLogger)
	otelSink := forgerecorder.NewOTelSink(cfg.OTelEndpoint, fLogger)
	sink := forgerecorder.NewMultiSink(fLogger, atomicSink, otelSink)

	return forgerecorder.NewForgeRecorder(base, gate, sink, fLogger)
}
