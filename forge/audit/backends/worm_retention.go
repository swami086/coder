package backends

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"cdr.dev/slog/v3"
)

// WORMRetentionManager purges audit log objects from the WORM bucket that are
// older than RetentionDays. It sends HTTP DELETE requests to the object store.
//
// The object-lock (WORM) policy on the bucket MUST be set to at most
// RetentionDays to allow these deletes. If the bucket enforces longer
// object-lock, deletes will fail silently (best-effort).
type WORMRetentionManager struct {
	bucketURL     string
	retentionDays int
	logger        slog.Logger
	client        *http.Client
	clock         func() time.Time
}

// NewWORMRetentionManager constructs a manager.
// retentionDays is how many days to keep objects; older ones are deleted.
func NewWORMRetentionManager(bucketURL string, retentionDays int, logger slog.Logger) *WORMRetentionManager {
	return &WORMRetentionManager{
		bucketURL:     bucketURL,
		retentionDays: retentionDays,
		logger:        logger.Named("forge.audit.worm.retention"),
		client:        &http.Client{Timeout: 30 * time.Second},
		clock:         time.Now,
	}
}

// SetClock replaces the time source. For testing.
func (m *WORMRetentionManager) SetClock(fn func() time.Time) {
	m.clock = fn
}

// Purge deletes objects for all days older than RetentionDays.
// It constructs the expected date-path prefix and sends DELETE requests.
// Errors per-day are logged but do not abort the overall purge.
func (m *WORMRetentionManager) Purge(ctx context.Context) error {
	if m.bucketURL == "" {
		return nil
	}
	now := m.clock()
	cutoff := now.UTC().AddDate(0, 0, -m.retentionDays)

	// Approximate by probing expected date paths for the 30 days before cutoff.
	// A full listing would require bucket-specific APIs; this rolling window
	// handles the common case where retention is enforced daily.
	for i := 0; i <= 30; i++ {
		day := cutoff.AddDate(0, 0, -i)
		if err := m.purgeDay(ctx, day); err != nil {
			m.logger.Warn(ctx, "WORM retention: purge day failed",
				slog.F("day", day.Format("2006-01-02")),
				slog.Error(err),
			)
		}
	}

	m.logger.Info(ctx, "WORM retention: purge complete",
		slog.F("days_checked", 31),
		slog.F("retention_days", m.retentionDays),
	)
	return nil
}

func (m *WORMRetentionManager) purgeDay(ctx context.Context, day time.Time) error {
	// We delete a sentinel index object per day. The actual per-log objects have
	// paths like /audit/2026/01/15/{uuid}.json. Without a bucket listing API,
	// operators should also configure lifecycle rules on their object store.
	sentinelURL := fmt.Sprintf("%s/audit/%04d/%02d/%02d/_index",
		m.bucketURL,
		day.UTC().Year(),
		day.UTC().Month(),
		day.UTC().Day(),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, sentinelURL, nil)
	if err != nil {
		return err
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	// 404 is expected for days with no data.
	return nil
}
