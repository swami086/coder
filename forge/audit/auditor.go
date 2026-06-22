package audit

import (
	"context"

	"cdr.dev/slog/v3"
	cdaudit "github.com/coder/coder/v2/coderd/audit"
	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/forge/audit/backends"
)

var _ cdaudit.Auditor = (*ForgeAuditor)(nil)

// ForgeAuditor implements the upstream Auditor interface. It writes every
// audit log to the required db Backend first, then fans out to optional
// best-effort backends (OTLP, Wazuh, WORM). A db failure aborts the call;
// fan-out failures are logged and swallowed.
type ForgeAuditor struct {
	// Differ satisfies the unexported diff method of cdaudit.Auditor.
	cdaudit.Differ

	db     backends.Backend
	fanout []backends.Backend
	logger slog.Logger
}

// NewForgeAuditor constructs a ForgeAuditor.
// db is the required persistence backend (Postgres).
// fanout holds optional best-effort backends.
func NewForgeAuditor(db backends.Backend, logger slog.Logger, fanout ...backends.Backend) *ForgeAuditor {
	return &ForgeAuditor{
		Differ: cdaudit.Differ{DiffFn: func(old, newVal any) cdaudit.Map {
			return cdaudit.Map{}
		}},
		db:     db,
		fanout: fanout,
		logger: logger.Named("forge.auditor"),
	}
}

// Export persists the audit log to the db backend, then fans out to optional
// backends. A db error is returned immediately without calling fan-out backends.
func (a *ForgeAuditor) Export(ctx context.Context, alog database.AuditLog) error {
	if err := a.db.Export(ctx, alog); err != nil {
		return err
	}
	for _, b := range a.fanout {
		if err := b.Export(ctx, alog); err != nil {
			a.logger.Warn(ctx, "fan-out backend export failed", slog.Error(err))
		}
	}
	return nil
}
