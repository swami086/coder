package agent

import (
	"os"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/forge/audit/session"
)

// MaybeSessionRecorder returns a *session.Recorder when FORGE_SESSION_RECORDER=1
// is set. Returns nil when the env var is absent (zero overhead on default path).
// The caller checks for nil before recording events.
func MaybeSessionRecorder(auditor session.Auditor, logger slog.Logger) *session.Recorder {
	if os.Getenv("FORGE_SESSION_RECORDER") != "1" {
		return nil
	}
	return session.NewRecorder(auditor, logger.Named("forge.session"))
}
