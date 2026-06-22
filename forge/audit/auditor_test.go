package audit_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/coderd/database"
	forgeaudit "github.com/coder/coder/v2/forge/audit"
	"github.com/coder/coder/v2/forge/audit/backends"
)

// stubBackend is a test-only Backend that records calls and can return errors.
type stubBackend struct {
	calls []database.AuditLog
	err   error
}

func (s *stubBackend) Export(_ context.Context, alog database.AuditLog) error {
	s.calls = append(s.calls, alog)
	return s.err
}

var _ backends.Backend = (*stubBackend)(nil)

func newTestAuditor(db backends.Backend, fanout ...backends.Backend) *forgeaudit.ForgeAuditor {
	return forgeaudit.NewForgeAuditor(db, slog.Make(), fanout...)
}

func TestForgeAuditor_Export(t *testing.T) {
	t.Parallel()

	t.Run("CallsDBBackendFirst", func(t *testing.T) {
		t.Parallel()

		db := &stubBackend{}
		a := newTestAuditor(db)

		alog := database.AuditLog{ID: uuid.New()}
		err := a.Export(context.Background(), alog)
		require.NoError(t, err)
		require.Len(t, db.calls, 1)
		require.Equal(t, alog.ID, db.calls[0].ID)
	})

	t.Run("ReturnsDBErrorWithoutCallingFanout", func(t *testing.T) {
		t.Parallel()

		db := &stubBackend{err: errors.New("db failure")}
		fanout := &stubBackend{}
		a := newTestAuditor(db, fanout)

		err := a.Export(context.Background(), database.AuditLog{ID: uuid.New()})
		require.Error(t, err)
		require.Contains(t, err.Error(), "db failure")
		require.Empty(t, fanout.calls, "fan-out must not be called when db fails")
	})

	t.Run("CallsAllFanoutBackendsEvenOnError", func(t *testing.T) {
		t.Parallel()

		db := &stubBackend{}
		failing := &stubBackend{err: errors.New("fanout failure")}
		succeeding := &stubBackend{}

		a := newTestAuditor(db, failing, succeeding)

		alog := database.AuditLog{ID: uuid.New()}
		err := a.Export(context.Background(), alog)
		require.NoError(t, err, "fan-out errors must be swallowed")
		require.Len(t, failing.calls, 1)
		require.Len(t, succeeding.calls, 1)
	})
}
