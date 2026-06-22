package backends

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/coderd/database"
)

var _ Backend = (*WORMBackend)(nil)

// WORMBackend writes audit logs to an HTTP object store using an immutable,
// deterministic path derived from the log ID and timestamp.
// Transport errors are swallowed; this backend is best-effort.
type WORMBackend struct {
	bucketURL string
	logger    slog.Logger
	client    *http.Client
}

// NewWORM returns a Backend that writes audit logs to
// {bucketURL}/audit/{year}/{month}/{day}/{log_id}.json.
// An empty bucketURL makes Export a no-op.
func NewWORM(bucketURL string, logger slog.Logger) Backend {
	return &WORMBackend{
		bucketURL: bucketURL,
		logger:    logger.Named("forge.audit.worm"),
		client:    &http.Client{Timeout: 10 * time.Second},
	}
}

// objectPath returns the deterministic, immutable object path for an audit log.
func objectPath(bucketURL string, id fmt.Stringer, ts time.Time) string {
	return fmt.Sprintf("%s/audit/%04d/%02d/%02d/%s.json",
		bucketURL,
		ts.UTC().Year(),
		ts.UTC().Month(),
		ts.UTC().Day(),
		id,
	)
}

func (b *WORMBackend) Export(ctx context.Context, alog database.AuditLog) error {
	if b.bucketURL == "" {
		return nil
	}
	body, err := json.Marshal(alog)
	if err != nil {
		b.logger.Warn(ctx, "failed to marshal audit log", slog.Error(err))
		return nil
	}
	url := objectPath(b.bucketURL, alog.ID, alog.Time)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(body))
	if err != nil {
		b.logger.Warn(ctx, "failed to build WORM request", slog.Error(err))
		return nil
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		b.logger.Warn(ctx, "WORM export failed", slog.Error(err))
		return nil
	}
	defer resp.Body.Close()
	return nil
}
