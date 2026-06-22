package command_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/forge/audit/command"
)

type captureAuditor struct {
	logs []database.AuditLog
}

func (c *captureAuditor) Export(_ context.Context, alog database.AuditLog) error {
	c.logs = append(c.logs, alog)
	return nil
}

func TestLogger_Run_Enterprise(t *testing.T) {
	// Enterprise edition required; set env before test.
	t.Setenv("FORGE_EDITION", "enterprise")

	cap := &captureAuditor{}
	lg := command.NewLogger(cap, uuid.New(), slog.Make())

	entries := []command.CommandEntry{
		{Command: "git", ExitCode: 0, Cwd: "/workspace"},
		{Command: "go", ExitCode: 1, Cwd: "/workspace/src"},
	}
	var buf bytes.Buffer
	for _, e := range entries {
		data, _ := json.Marshal(e)
		buf.Write(data)
		buf.WriteByte('\n')
	}

	err := lg.Run(context.Background(), &buf)
	require.NoError(t, err)
	require.Len(t, cap.logs, 2)
	require.Equal(t, database.AuditActionWrite, cap.logs[0].Action)
}

func TestLogger_Run_Community_NoOp(t *testing.T) {
	// Community edition: logger should be a no-op.
	t.Setenv("FORGE_EDITION", "community")

	cap := &captureAuditor{}
	lg := command.NewLogger(cap, uuid.New(), slog.Make())

	entry, _ := json.Marshal(command.CommandEntry{Command: "ls", ExitCode: 0, Cwd: "/"})
	buf := bytes.NewBuffer(append(entry, '\n'))

	err := lg.Run(context.Background(), buf)
	require.NoError(t, err)
	require.Empty(t, cap.logs, "community edition should not emit command events")
}
