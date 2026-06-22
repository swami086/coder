package session_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/forge/audit"
	"github.com/coder/coder/v2/forge/audit/session"
)

type captureAuditor struct {
	logs []database.AuditLog
}

func (c *captureAuditor) Export(_ context.Context, alog database.AuditLog) error {
	c.logs = append(c.logs, alog)
	return nil
}

func TestRecorder_RecordConnect(t *testing.T) {
	t.Parallel()

	cap := &captureAuditor{}
	rec := session.NewRecorder(cap, slog.Make())
	userID := uuid.New()

	rec.RecordConnect(context.Background(), userID, audit.SessionEventFields{
		WorkspaceID: "ws-123",
		Method:      "ssh",
	})

	require.Len(t, cap.logs, 1)
	require.Equal(t, userID, cap.logs[0].UserID)
	require.Equal(t, database.AuditActionLogin, cap.logs[0].Action)
}

func TestRecorder_RecordDisconnect(t *testing.T) {
	t.Parallel()

	cap := &captureAuditor{}
	rec := session.NewRecorder(cap, slog.Make())
	connectedAt := time.Now().Add(-5 * time.Minute)

	rec.RecordDisconnect(context.Background(), uuid.New(), audit.SessionEventFields{
		WorkspaceID: "ws-456",
		Method:      "vscode",
	}, connectedAt)

	require.Len(t, cap.logs, 1)
	require.Equal(t, database.AuditActionLogout, cap.logs[0].Action)
	require.NotEmpty(t, cap.logs[0].AdditionalFields)
}
