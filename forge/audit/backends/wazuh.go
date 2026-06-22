package backends

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"time"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/coderd/database"
)

var _ Backend = (*WazuhBackend)(nil)

// WazuhBackend ships audit logs as JSON to a Wazuh manager.
// Transport errors are swallowed; this backend is best-effort.
type WazuhBackend struct {
	endpoint string
	logger   slog.Logger
	client   *http.Client
}

// NewWazuh returns a Backend that posts audit logs to {endpoint}/api/events.
// A nil or empty endpoint makes Export a no-op.
func NewWazuh(endpoint string, logger slog.Logger) Backend {
	return &WazuhBackend{
		endpoint: endpoint,
		logger:   logger.Named("forge.audit.wazuh"),
		client:   &http.Client{Timeout: 5 * time.Second},
	}
}

func (b *WazuhBackend) Export(ctx context.Context, alog database.AuditLog) error {
	if b.endpoint == "" {
		return nil
	}
	body, err := json.Marshal(alog)
	if err != nil {
		b.logger.Warn(ctx, "failed to marshal audit log", slog.Error(err))
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.endpoint+"/api/events", bytes.NewReader(body))
	if err != nil {
		b.logger.Warn(ctx, "failed to build Wazuh request", slog.Error(err))
		return nil
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		b.logger.Warn(ctx, "Wazuh export failed", slog.Error(err))
		return nil
	}
	defer resp.Body.Close()
	return nil
}
