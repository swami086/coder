// Package compliance provides compliance bundle export for the Forge audit pipeline.
// An Auditor can request a signed ZIP bundle of audit logs for a date range.
// FORGE-505.
package compliance

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

// AuditLogSource provides raw audit log JSON for the given date range.
// Using json.RawMessage avoids depending on database.AuditLog's complex
// DB-specific types (pqtype.Inet, sql.NullString, etc.) in a boundary service
// that only serializes logs to JSON.
type AuditLogSource interface {
	// ListAuditLogsRaw returns audit log entries as raw JSON for [from, to].
	ListAuditLogsRaw(ctx context.Context, from, to time.Time) ([]json.RawMessage, error)
}

// LogEntry is the minimal structure used to extract the timestamp from a raw
// audit log JSON entry when grouping by day.
type LogEntry struct {
	Time time.Time `json:"time"`
}

// BundleExporter creates signed ZIP bundles of audit logs.
// The ZIP contains one JSON file per day plus a MANIFEST.json with
// an HMAC-SHA256 signature over the bundle contents.
type BundleExporter struct {
	source     AuditLogSource
	signingKey []byte
}

// NewBundleExporter constructs a BundleExporter.
// signingKey is used to produce an HMAC-SHA256 over the bundle for integrity.
// Pass nil or empty slice to disable signing.
func NewBundleExporter(source AuditLogSource, signingKey []byte) *BundleExporter {
	return &BundleExporter{source: source, signingKey: signingKey}
}

// BundleResult contains the export bundle bytes and its HMAC signature.
type BundleResult struct {
	ZIP       []byte // ZIP archive bytes
	Signature string // Hex-encoded HMAC-SHA256 of the ZIP bytes; empty when no signing key is configured
}

// Export queries audit logs for [from, to] and returns a signed ZIP bundle.
// The bundle contains one audit/<date>.json file per day and a MANIFEST.json.
func (e *BundleExporter) Export(ctx context.Context, from, to time.Time) (*BundleResult, error) {
	logs, err := e.source.ListAuditLogsRaw(ctx, from, to)
	if err != nil {
		return nil, fmt.Errorf("compliance export: list audit logs: %w", err)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	// Group raw log entries by UTC date for per-day files.
	byDay := make(map[string][]json.RawMessage)
	for _, raw := range logs {
		var entry LogEntry
		if err := json.Unmarshal(raw, &entry); err != nil || entry.Time.IsZero() {
			// Logs without a parseable time go into an "unknown" bucket.
			byDay["unknown"] = append(byDay["unknown"], raw)
			continue
		}
		day := entry.Time.UTC().Format("2006-01-02")
		byDay[day] = append(byDay[day], raw)
	}

	// Write one JSON array file per day.
	for day, dayLogs := range byDay {
		data, err := json.Marshal(dayLogs)
		if err != nil {
			return nil, fmt.Errorf("compliance export: marshal day %s: %w", day, err)
		}
		f, err := zw.Create(fmt.Sprintf("audit/%s.json", day))
		if err != nil {
			return nil, fmt.Errorf("compliance export: create zip entry for %s: %w", day, err)
		}
		if _, err := f.Write(data); err != nil {
			return nil, fmt.Errorf("compliance export: write zip entry for %s: %w", day, err)
		}
	}

	// Write manifest with summary metadata.
	manifest := map[string]any{
		"from":      from.UTC().Format(time.RFC3339),
		"to":        to.UTC().Format(time.RFC3339),
		"log_count": len(logs),
		"day_count": len(byDay),
		"generated": time.Now().UTC().Format(time.RFC3339),
	}
	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("compliance export: marshal manifest: %w", err)
	}
	mf, err := zw.Create("MANIFEST.json")
	if err != nil {
		return nil, fmt.Errorf("compliance export: create MANIFEST.json: %w", err)
	}
	if _, err := mf.Write(manifestData); err != nil {
		return nil, fmt.Errorf("compliance export: write MANIFEST.json: %w", err)
	}

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("compliance export: close zip: %w", err)
	}

	zipBytes := buf.Bytes()
	sig := e.sign(zipBytes)
	return &BundleResult{ZIP: zipBytes, Signature: sig}, nil
}

// sign computes HMAC-SHA256 over data using the signing key.
// Returns empty string when no signing key is configured.
func (e *BundleExporter) sign(data []byte) string {
	if len(e.signingKey) == 0 {
		return ""
	}
	mac := hmac.New(sha256.New, e.signingKey)
	mac.Write(data)
	return hex.EncodeToString(mac.Sum(nil))
}

// Verify checks whether sig is the valid HMAC-SHA256 of data using the
// configured signing key. Returns true when no signing key is configured,
// since there is nothing to verify.
func (e *BundleExporter) Verify(data []byte, sig string) bool {
	if len(e.signingKey) == 0 {
		return true
	}
	expected := e.sign(data)
	return hmac.Equal([]byte(expected), []byte(sig))
}
