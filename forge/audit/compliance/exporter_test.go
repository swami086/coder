package compliance_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/forge/audit/compliance"
)

// mockAuditLogSource implements AuditLogSource using an in-memory slice of
// raw JSON entries for deterministic testing.
type mockAuditLogSource struct {
	entries []mockEntry
}

type mockEntry struct {
	ID   string    `json:"id"`
	Time time.Time `json:"time"`
	Act  string    `json:"action"`
}

func (m *mockAuditLogSource) ListAuditLogsRaw(_ context.Context, from, to time.Time) ([]json.RawMessage, error) {
	var out []json.RawMessage
	for _, e := range m.entries {
		if (e.Time.Equal(from) || e.Time.After(from)) && (e.Time.Equal(to) || e.Time.Before(to)) {
			raw, err := json.Marshal(e)
			if err != nil {
				return nil, err
			}
			out = append(out, raw)
		}
	}
	return out, nil
}

func TestBundleExporter_Export(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC().Truncate(time.Second)
	src := &mockAuditLogSource{entries: []mockEntry{
		{ID: uuid.NewString(), Time: now, Act: "create"},
		{ID: uuid.NewString(), Time: now.Add(-24 * time.Hour), Act: "write"},
	}}
	exp := compliance.NewBundleExporter(src, []byte("test-signing-key"))

	from := now.Add(-48 * time.Hour)
	to := now.Add(time.Hour)

	result, err := exp.Export(context.Background(), from, to)
	require.NoError(t, err)
	require.NotEmpty(t, result.ZIP)
	require.NotEmpty(t, result.Signature, "signature must be set when signing key is provided")

	// Verify the ZIP is readable.
	zr, err := zip.NewReader(bytes.NewReader(result.ZIP), int64(len(result.ZIP)))
	require.NoError(t, err)
	// 2 day files + MANIFEST.json = 3 entries.
	require.Len(t, zr.File, 3, "expected audit/<date>.json x2 plus MANIFEST.json")

	// Confirm MANIFEST.json is present and parseable.
	var hasManifest bool
	for _, f := range zr.File {
		if f.Name == "MANIFEST.json" {
			hasManifest = true
			rc, err := f.Open()
			require.NoError(t, err)
			defer rc.Close()
			var m map[string]any
			require.NoError(t, json.NewDecoder(rc).Decode(&m))
			require.EqualValues(t, 2, m["log_count"], "manifest log_count should be 2")
		}
	}
	require.True(t, hasManifest, "MANIFEST.json must be present in the bundle")
}

func TestBundleExporter_Verify(t *testing.T) {
	t.Parallel()

	exp := compliance.NewBundleExporter(&mockAuditLogSource{}, []byte("verify-key"))

	result, err := exp.Export(context.Background(), time.Now().Add(-time.Hour), time.Now())
	require.NoError(t, err)

	require.True(t, exp.Verify(result.ZIP, result.Signature), "signature round-trip must verify")
	require.False(t, exp.Verify([]byte("tampered data"), result.Signature), "tampered data must fail verification")
	require.False(t, exp.Verify(result.ZIP, "badhex"), "wrong signature must fail verification")
}

func TestBundleExporter_NoSigningKey(t *testing.T) {
	t.Parallel()

	exp := compliance.NewBundleExporter(&mockAuditLogSource{}, nil)
	result, err := exp.Export(context.Background(), time.Now().Add(-time.Hour), time.Now())
	require.NoError(t, err)
	require.Empty(t, result.Signature, "no signature when signing key is empty")
	require.True(t, exp.Verify(result.ZIP, ""), "verify always returns true with no signing key")
}

func TestBundleExporter_EmptyLogs(t *testing.T) {
	t.Parallel()

	exp := compliance.NewBundleExporter(&mockAuditLogSource{}, []byte("key"))
	result, err := exp.Export(context.Background(), time.Now().Add(-time.Hour), time.Now())
	require.NoError(t, err)
	require.NotEmpty(t, result.ZIP, "bundle ZIP should still be created with no logs")

	// Only MANIFEST.json when there are no logs.
	zr, err := zip.NewReader(bytes.NewReader(result.ZIP), int64(len(result.ZIP)))
	require.NoError(t, err)
	require.Len(t, zr.File, 1, "empty export should contain only MANIFEST.json")
	require.Equal(t, "MANIFEST.json", zr.File[0].Name)
}
