package boundary

import (
	"context"
	"time"

	"cdr.dev/slog/v3"
	blp "github.com/coder/coder/v2/agent/boundarylogproxy"
	agentproto "github.com/coder/coder/v2/agent/proto"
)

// TeeReporter implements boundarylogproxy.Reporter by delegating to a base
// Reporter and, in addition, emitting a SIEM DecisionEvent for each log entry.
//
// Contract:
//   - base.ReportBoundaryLogs is always called first; its result is returned unchanged.
//   - SIEM emission is best-effort: errors are swallowed and logged.
//   - A nil or unconfigured sink is a no-op.
type TeeReporter struct {
	base   blp.Reporter
	sink   *SIEMSink
	logger slog.Logger
}

// Compile-time assert.
var _ blp.Reporter = (*TeeReporter)(nil)

// NewTeeReporter constructs a TeeReporter. sink may be nil (no fan-out).
func NewTeeReporter(base blp.Reporter, sink *SIEMSink, logger slog.Logger) *TeeReporter {
	return &TeeReporter{
		base:   base,
		sink:   sink,
		logger: logger.Named("forge.tee-reporter"),
	}
}

// ReportBoundaryLogs calls base first, returns its result unchanged, then fans
// out SIEM events best-effort.
func (r *TeeReporter) ReportBoundaryLogs(ctx context.Context, req *agentproto.ReportBoundaryLogsRequest) (*agentproto.ReportBoundaryLogsResponse, error) {
	resp, err := r.base.ReportBoundaryLogs(ctx, req)
	// Fan-out regardless of upstream error. SIEM fan-out must not block the
	// agent path.
	if r.sink != nil {
		r.emitEvents(ctx, req)
	}
	return resp, err
}

func (r *TeeReporter) emitEvents(ctx context.Context, req *agentproto.ReportBoundaryLogsRequest) {
	for _, log := range req.GetLogs() {
		host := ""
		method := ""
		if hr := log.GetHttpRequest(); hr != nil {
			host = hr.GetUrl()
			method = hr.GetMethod()
		}

		ts := time.Now()
		if log.GetTime() != nil {
			ts = log.GetTime().AsTime()
		}

		event := DecisionEvent{
			Host:      host,
			Method:    method,
			Allowed:   log.GetAllowed(),
			Timestamp: ts,
		}

		emitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		r.sink.Emit(emitCtx, event)
		cancel()
	}
}
