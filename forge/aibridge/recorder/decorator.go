package recorder

import (
	"context"
	"time"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/aibridge/recorder"
)

// Sink receives best-effort telemetry events. Transport errors are swallowed.
type Sink interface {
	// EmitInterception emits a start-of-interception event.
	EmitInterception(ctx context.Context, rec *recorder.InterceptionRecord) error
	// EmitToken emits a token usage event.
	EmitToken(ctx context.Context, rec *recorder.TokenUsageRecord) error
}

// ForgeRecorder wraps the upstream recorder.Recorder to add:
//   - synchronous BudgetGate check on RecordInterception (deny path)
//   - best-effort Atomic provenance + OTel fan-out on allowed calls
//
// All other methods delegate to base after best-effort fan-out.
type ForgeRecorder struct {
	base   recorder.Recorder
	gate   *BudgetGate
	sink   Sink
	logger slog.Logger
}

// Compile-time assert that ForgeRecorder satisfies the upstream interface.
var _ recorder.Recorder = (*ForgeRecorder)(nil)

// NewForgeRecorder constructs a ForgeRecorder. sink may be nil (no fan-out).
func NewForgeRecorder(base recorder.Recorder, gate *BudgetGate, sink Sink, logger slog.Logger) *ForgeRecorder {
	return &ForgeRecorder{
		base:   base,
		gate:   gate,
		sink:   sink,
		logger: logger.Named("forge.recorder"),
	}
}

// RecordInterception runs the BudgetGate synchronously. If the budget is exceeded
// and enforcement is active, it returns an error WITHOUT calling base (the upstream
// LLM call is aborted). On allow it calls base, then fans out to Atomic/OTel.
func (r *ForgeRecorder) RecordInterception(ctx context.Context, req *recorder.InterceptionRecord) error {
	if err := r.gate.Check(ctx, req.InitiatorID); err != nil {
		return err
	}

	if err := r.base.RecordInterception(ctx, req); err != nil {
		return err
	}

	r.bestEffortEmitInterception(ctx, req)
	return nil
}

// RecordInterceptionEnded delegates to base then fans out best-effort.
func (r *ForgeRecorder) RecordInterceptionEnded(ctx context.Context, req *recorder.InterceptionRecordEnded) error {
	return r.base.RecordInterceptionEnded(ctx, req)
}

// RecordTokenUsage delegates to base then fans out best-effort.
func (r *ForgeRecorder) RecordTokenUsage(ctx context.Context, req *recorder.TokenUsageRecord) error {
	if err := r.base.RecordTokenUsage(ctx, req); err != nil {
		return err
	}
	r.bestEffortEmitToken(ctx, req)
	return nil
}

// RecordPromptUsage delegates to base.
func (r *ForgeRecorder) RecordPromptUsage(ctx context.Context, req *recorder.PromptUsageRecord) error {
	return r.base.RecordPromptUsage(ctx, req)
}

// RecordToolUsage delegates to base.
func (r *ForgeRecorder) RecordToolUsage(ctx context.Context, req *recorder.ToolUsageRecord) error {
	return r.base.RecordToolUsage(ctx, req)
}

// RecordModelThought delegates to base.
func (r *ForgeRecorder) RecordModelThought(ctx context.Context, req *recorder.ModelThoughtRecord) error {
	return r.base.RecordModelThought(ctx, req)
}

func (r *ForgeRecorder) bestEffortEmitInterception(ctx context.Context, req *recorder.InterceptionRecord) {
	if r.sink == nil {
		return
	}
	emitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := r.sink.EmitInterception(emitCtx, req); err != nil {
		r.logger.Warn(ctx, "forge sink error (interception)", slog.Error(err))
	}
}

func (r *ForgeRecorder) bestEffortEmitToken(ctx context.Context, req *recorder.TokenUsageRecord) {
	if r.sink == nil {
		return
	}
	emitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := r.sink.EmitToken(emitCtx, req); err != nil {
		r.logger.Warn(ctx, "forge sink error (token)", slog.Error(err))
	}
}
