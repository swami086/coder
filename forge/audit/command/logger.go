// Package command provides workspace command metadata logging for the Forge
// audit pipeline. Enterprise-only (gated by forge/edition.IsEnterprise()).
// FORGE-503.
package command

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"

	"github.com/google/uuid"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/forge/audit"
	"github.com/coder/coder/v2/forge/edition"
)

// Auditor is the interface used to emit command audit events.
type Auditor interface {
	Export(ctx context.Context, alog database.AuditLog) error
}

// CommandEntry is a single command metadata record sent over the FIFO.
type CommandEntry struct {
	Command     string `json:"cmd"`
	ExitCode    int    `json:"exit"`
	Cwd         string `json:"cwd"`
	Shell       string `json:"shell,omitempty"`
	WorkspaceID string `json:"workspace_id,omitempty"`
}

// Logger reads CommandEntry records from a FIFO and emits them as audit events.
// Only runs in Enterprise edition; no-ops in Community.
type Logger struct {
	auditor Auditor
	userID  uuid.UUID
	logger  slog.Logger
}

// NewLogger constructs a Logger.
func NewLogger(auditor Auditor, userID uuid.UUID, logger slog.Logger) *Logger {
	return &Logger{
		auditor: auditor,
		userID:  userID,
		logger:  logger.Named("forge.command"),
	}
}

// Run reads command entries from the given reader (typically a named FIFO) and
// emits audit events. Stops when ctx is cancelled or the reader returns EOF.
// This is a no-op in Community edition.
func (l *Logger) Run(ctx context.Context, r io.Reader) error {
	if !edition.IsEnterprise() {
		return nil
	}

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var entry CommandEntry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			l.logger.Warn(ctx, "forge: command log parse error", slog.Error(err))
			continue
		}
		ev := audit.CommandEvent(l.userID, database.AuditActionWrite, audit.CommandEventFields{
			WorkspaceID: entry.WorkspaceID,
			Command:     entry.Command,
			ExitCode:    entry.ExitCode,
			Cwd:         entry.Cwd,
			Shell:       entry.Shell,
		})
		if err := l.auditor.Export(ctx, ev); err != nil {
			l.logger.Warn(ctx, "forge: command audit export failed", slog.Error(err))
		}
	}
	return scanner.Err()
}

// FIFOPath returns the default FIFO path for command logging.
// The shell DEBUG trap writes to this path.
func FIFOPath() string {
	if p := os.Getenv("FORGE_COMMAND_FIFO"); p != "" {
		return p
	}
	return "/tmp/forge-cmd.fifo"
}
