// Package recorder provides Forge extensions to the aibridge recorder chain.
package recorder

import (
	"context"
	"errors"

	"cdr.dev/slog/v3"
)

// ErrBudgetExceeded is returned by BudgetGate.Check when the caller is over
// budget AND enforcement mode is active.
var ErrBudgetExceeded = errors.New("forge: AI budget exceeded")

// BudgetInfo carries the per-user or per-group budget state.
type BudgetInfo struct {
	// LimitUSD is the configured spending limit in US dollars. Zero means unlimited.
	LimitUSD float64
	// SpentUSD is the amount already spent this period.
	SpentUSD float64
}

// BudgetSource retrieves the current budget state for an initiator (user/workspace).
// Implementations may query the Coder DB, a REST endpoint, or a cache.
// A source error is treated as fail-open: the request proceeds and the error is logged.
type BudgetSource interface {
	BudgetFor(ctx context.Context, initiatorID string) (BudgetInfo, error)
}

// BudgetGate decides whether to allow or block an LLM interception based on
// the current budget state.
type BudgetGate struct {
	source  BudgetSource
	enforce bool
	logger  slog.Logger
}

// NewBudgetGate constructs a BudgetGate. When enforce is false the gate
// observes-only: it never returns an error even when the budget is exceeded.
func NewBudgetGate(source BudgetSource, enforce bool, logger slog.Logger) *BudgetGate {
	return &BudgetGate{
		source:  source,
		enforce: enforce,
		logger:  logger.Named("forge.budget"),
	}
}

// Check returns ErrBudgetExceeded if the initiator is over budget and
// enforcement is active. Source errors are fail-open.
func (g *BudgetGate) Check(ctx context.Context, initiatorID string) error {
	info, err := g.source.BudgetFor(ctx, initiatorID)
	if err != nil {
		g.logger.Warn(ctx, "budget source error, failing open", slog.F("initiator_id", initiatorID), slog.Error(err))
		return nil
	}

	if info.LimitUSD == 0 {
		return nil
	}

	if info.SpentUSD >= info.LimitUSD {
		g.logger.Info(ctx, "budget exceeded",
			slog.F("initiator_id", initiatorID),
			slog.F("spent_usd", info.SpentUSD),
			slog.F("limit_usd", info.LimitUSD),
			slog.F("enforce", g.enforce),
		)
		if g.enforce {
			return ErrBudgetExceeded
		}
	}

	return nil
}
