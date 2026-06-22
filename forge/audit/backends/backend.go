package backends

import (
	"context"

	"github.com/coder/coder/v2/coderd/database"
)

// Backend is the Forge audit persistence interface. Implementations
// must be independent works; they do not embed enterprise code.
type Backend interface {
	// Export persists one audit log entry. A non-nil error indicates
	// persistent failure and will cause ForgeAuditor.Export to return it.
	Export(ctx context.Context, alog database.AuditLog) error
}
