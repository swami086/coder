package backends

import (
	"context"

	"golang.org/x/xerrors"

	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/coderd/database/dbauthz"
)

var _ Backend = (*postgresBackend)(nil)

// postgresBackend persists audit logs to a PostgreSQL database via the
// dbauthz-wrapped store. Export is always called with context.Background()
// (no HTTP actor), so we inject AsForgeAudit to provide the minimum RBAC
// permission required: ActionCreate on AuditLog.
type postgresBackend struct {
	store database.Store
}

// NewPostgres returns a Backend that writes audit logs to the given store.
// store must be the dbauthz-wrapped database.Store so that telemetry and
// query metrics are correctly recorded alongside authorization.
func NewPostgres(store database.Store) Backend {
	return &postgresBackend{store: store}
}

func (b *postgresBackend) Export(ctx context.Context, alog database.AuditLog) error {
	// Export is called with context.Background() (no HTTP actor). Inject a
	// narrowly-scoped forge-audit subject so the dbauthz layer allows the
	// ActionCreate on ResourceAuditLog without broader privilege escalation.
	ctx = dbauthz.AsForgeAudit(ctx)
	_, err := b.store.InsertAuditLog(ctx, database.InsertAuditLogParams{
		ID:               alog.ID,
		Time:             alog.Time,
		UserID:           alog.UserID,
		OrganizationID:   alog.OrganizationID,
		Ip:               alog.Ip,
		UserAgent:        alog.UserAgent,
		ResourceType:     alog.ResourceType,
		ResourceID:       alog.ResourceID,
		ResourceTarget:   alog.ResourceTarget,
		Action:           alog.Action,
		Diff:             alog.Diff,
		StatusCode:       alog.StatusCode,
		AdditionalFields: alog.AdditionalFields,
		RequestID:        alog.RequestID,
		ResourceIcon:     alog.ResourceIcon,
	})
	if err != nil {
		return xerrors.Errorf("insert audit log: %w", err)
	}
	return nil
}
