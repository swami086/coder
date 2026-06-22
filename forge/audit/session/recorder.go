// Package session provides workspace connect/disconnect event recording
// for the Forge audit pipeline. FORGE-502.
package session

import (
	"context"
	"time"

	"github.com/google/uuid"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/forge/audit"
)

// Auditor is the interface the session recorder uses to emit events.
type Auditor interface {
	Export(ctx context.Context, alog database.AuditLog) error
}

// Recorder emits connect/disconnect audit events.
type Recorder struct {
	auditor Auditor
	logger  slog.Logger
}

// NewRecorder constructs a Recorder.
func NewRecorder(auditor Auditor, logger slog.Logger) *Recorder {
	return &Recorder{
		auditor: auditor,
		logger:  logger.Named("forge.session"),
	}
}

// RecordConnect emits a workspace.connect audit event.
func (r *Recorder) RecordConnect(ctx context.Context, userID uuid.UUID, fields audit.SessionEventFields) {
	ev := audit.SessionEvent(userID, database.AuditActionLogin, fields)
	if err := r.auditor.Export(ctx, ev); err != nil {
		r.logger.Warn(ctx, "forge: session connect audit failed", slog.Error(err))
	}
}

// RecordDisconnect emits a workspace.disconnect audit event with duration.
func (r *Recorder) RecordDisconnect(ctx context.Context, userID uuid.UUID, fields audit.SessionEventFields, connectedAt time.Time) {
	fields.Duration = time.Since(connectedAt).Round(time.Second).String()
	ev := audit.SessionEvent(userID, database.AuditActionLogout, fields)
	if err := r.auditor.Export(ctx, ev); err != nil {
		r.logger.Warn(ctx, "forge: session disconnect audit failed", slog.Error(err))
	}
}
