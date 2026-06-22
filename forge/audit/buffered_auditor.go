package audit

import (
	"context"
	"sync"
	"time"

	"cdr.dev/slog/v3"
	cdaudit "github.com/coder/coder/v2/coderd/audit"
	"github.com/coder/coder/v2/coderd/database"
)

// exporter is the subset of cdaudit.Auditor that BufferedAuditor delegates to.
// Using a local interface allows test doubles to implement only Export without
// satisfying the unexported diff method required by cdaudit.Auditor.
type exporter interface {
	Export(ctx context.Context, alog database.AuditLog) error
}

var _ cdaudit.Auditor = (*BufferedAuditor)(nil)

// BufferedAuditor wraps an exporter with a bounded in-memory channel buffer.
// When Export fails it enqueues the event; a background goroutine retries
// failed exports up to maxRetry times with linear backoff before dropping.
// Call Stop() to drain and shut down the background goroutine.
type BufferedAuditor struct {
	// Differ satisfies the unexported diff method of cdaudit.Auditor.
	cdaudit.Differ

	inner     exporter
	buf       chan bufferedEvent
	logger    slog.Logger
	maxRetry  int
	closeOnce sync.Once
	done      chan struct{}
}

type bufferedEvent struct {
	alog    database.AuditLog
	retries int
}

// NewBufferedAuditor wraps inner with a buffer of the given capacity.
// maxRetry controls how many times a failed export is retried before dropping.
func NewBufferedAuditor(inner exporter, capacity, maxRetry int, logger slog.Logger) *BufferedAuditor {
	a := &BufferedAuditor{
		Differ: cdaudit.Differ{DiffFn: func(old, newVal any) cdaudit.Map {
			return cdaudit.Map{}
		}},
		inner:    inner,
		buf:      make(chan bufferedEvent, capacity),
		logger:   logger.Named("forge.audit.buffer"),
		maxRetry: maxRetry,
		done:     make(chan struct{}),
	}
	go a.runRetryLoop()
	return a
}

// Export writes to the inner exporter. On failure it enqueues the event for
// retry. The caller never sees an error from a failed inner export.
func (a *BufferedAuditor) Export(ctx context.Context, alog database.AuditLog) error {
	if err := a.inner.Export(ctx, alog); err != nil {
		a.logger.Warn(ctx, "forge audit: primary export failed, buffering for retry", slog.Error(err))
		select {
		case a.buf <- bufferedEvent{alog: alog, retries: 0}:
		default:
			a.logger.Warn(ctx, "forge audit: buffer full, dropping event",
				slog.F("event_id", alog.ID))
		}
	}
	return nil
}

// Stop drains the buffer and stops the retry goroutine.
func (a *BufferedAuditor) Stop() {
	a.closeOnce.Do(func() {
		close(a.done)
	})
}

func (a *BufferedAuditor) runRetryLoop() {
	for {
		select {
		case <-a.done:
			// Drain remaining events on shutdown with a short per-event timeout.
			for {
				select {
				case ev := <-a.buf:
					ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					_ = a.inner.Export(ctx, ev.alog)
					cancel()
				default:
					return
				}
			}
		case ev := <-a.buf:
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if err := a.inner.Export(ctx, ev.alog); err != nil {
				cancel()
				ev.retries++
				if ev.retries < a.maxRetry {
					time.Sleep(time.Duration(ev.retries) * time.Second)
					select {
					case a.buf <- ev:
					default:
						a.logger.Warn(context.Background(), "forge audit: drop event, buffer full on re-enqueue",
							slog.F("event_id", ev.alog.ID),
							slog.F("retries", ev.retries),
						)
					}
				} else {
					a.logger.Warn(context.Background(), "forge audit: drop event after max retries",
						slog.F("event_id", ev.alog.ID),
						slog.F("retries", ev.retries),
					)
				}
			} else {
				cancel()
			}
		}
	}
}
