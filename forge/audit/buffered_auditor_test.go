package audit_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/forge/audit"
)

// mockExporter is a test exporter that records calls and can fail the first N.
type mockExporter struct {
	failFirst int
	called    atomic.Int64
}

func (m *mockExporter) Export(_ context.Context, _ database.AuditLog) error {
	n := int(m.called.Add(1))
	if n <= m.failFirst {
		return errors.New("transient failure")
	}
	return nil
}

func TestBufferedAuditor_NoErrorOnInnerFailure(t *testing.T) {
	t.Parallel()

	inner := &mockExporter{failFirst: 1}
	buf := audit.NewBufferedAuditor(inner, 100, 3, slog.Make())
	defer buf.Stop()

	alog := database.AuditLog{ID: uuid.New(), Time: time.Now()}
	err := buf.Export(context.Background(), alog)
	require.NoError(t, err, "buffered auditor must not propagate inner export errors to caller")
}

func TestBufferedAuditor_StopsCleanly(t *testing.T) {
	t.Parallel()

	inner := &mockExporter{}
	buf := audit.NewBufferedAuditor(inner, 10, 3, slog.Make())
	// Calling Stop twice must not panic.
	buf.Stop()
	buf.Stop()
}

func TestBufferedAuditor_DropWhenBufferFull(t *testing.T) {
	t.Parallel()

	// Inner always fails, buffer capacity 1 so the second event is dropped.
	inner := &mockExporter{failFirst: 1 << 30}
	buf := audit.NewBufferedAuditor(inner, 1, 0, slog.Make())
	defer buf.Stop()

	alog := database.AuditLog{ID: uuid.New(), Time: time.Now()}
	// Fill the buffer.
	require.NoError(t, buf.Export(context.Background(), alog))
	// This must not block or panic even though the buffer is full.
	require.NoError(t, buf.Export(context.Background(), alog))
}
