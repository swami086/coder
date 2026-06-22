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

var _ Backend = (*OTLPBackend)(nil)

// OTLPBackend ships audit logs as JSON to an OpenTelemetry collector.
// Transport errors are swallowed; this backend is best-effort.
type OTLPBackend struct {
	endpoint string
	logger   slog.Logger
	client   *http.Client
}

// NewOTLP returns a Backend that posts audit logs to {endpoint}/v1/logs.
// A nil or empty endpoint makes Export a no-op.
func NewOTLP(endpoint string, logger slog.Logger) Backend {
	return &OTLPBackend{
		endpoint: endpoint,
		logger:   logger.Named("forge.audit.otlp"),
		client:   &http.Client{Timeout: 5 * time.Second},
	}
}

func (b *OTLPBackend) Export(ctx context.Context, alog database.AuditLog) error {
	if b.endpoint == "" {
		return nil
	}
	body, err := json.Marshal(alog)
	if err != nil {
		b.logger.Warn(ctx, "failed to marshal audit log", slog.Error(err))
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.endpoint+"/v1/logs", bytes.NewReader(body))
	if err != nil {
		b.logger.Warn(ctx, "failed to build OTLP request", slog.Error(err))
		return nil
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		b.logger.Warn(ctx, "OTLP export failed", slog.Error(err))
		return nil
	}
	defer resp.Body.Close()
	return nil
}
