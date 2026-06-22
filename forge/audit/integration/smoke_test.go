//go:build integration

package integration_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3/sloggers/slogtest"
	"github.com/coder/coder/v2/coderd/database"
	forgeaudit "github.com/coder/coder/v2/forge/audit"
	"github.com/coder/coder/v2/forge/audit/backends"
)

// recordingBackend is a test Backend that records every Export call and can
// return a configured error.
type recordingBackend struct {
	calls []database.AuditLog
	err   error
}

func (r *recordingBackend) Export(_ context.Context, alog database.AuditLog) error {
	r.calls = append(r.calls, alog)
	return r.err
}

var _ backends.Backend = (*recordingBackend)(nil)

// noopBackend is a Backend that always succeeds and discards the log.
type noopBackend struct{}

func (noopBackend) Export(_ context.Context, _ database.AuditLog) error { return nil }

var _ backends.Backend = noopBackend{}

// TestForgeAuditor_DBPersistAndSIEM verifies PP-18:
// a single Export call writes to the required DB backend and fans out to the
// SIEM (OTLP) backend.
func TestForgeAuditor_DBPersistAndSIEM(t *testing.T) {
	t.Parallel()

	db := &recordingBackend{}

	// Fake OTLP collector: records that it received a POST /v1/logs.
	var otlpReceived bool
	otlpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/v1/logs" {
			otlpReceived = true
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer otlpServer.Close()

	logger := slogtest.Make(t, nil)
	otlp := backends.NewOTLP(otlpServer.URL, logger)
	auditor := forgeaudit.NewForgeAuditor(db, logger, otlp)

	alog := database.AuditLog{
		ID:     uuid.New(),
		Time:   time.Now(),
		Action: database.AuditActionCreate,
	}
	err := auditor.Export(context.Background(), alog)
	require.NoError(t, err)

	// PP-18: API action produces DB audit row.
	require.Len(t, db.calls, 1, "DB backend must receive exactly one audit log")
	assert.Equal(t, alog.ID, db.calls[0].ID, "DB must store the correct log ID")

	// PP-18: API action produces SIEM event.
	assert.True(t, otlpReceived, "OTLP endpoint must receive a POST to /v1/logs")
}

// TestForgeAuditor_WORMObjectWritten verifies PP-18:
// a WORM object is written via PUT with an immutable, deterministic path.
func TestForgeAuditor_WORMObjectWritten(t *testing.T) {
	t.Parallel()

	var wormMethod, wormPath string
	wormServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wormMethod = r.Method
		wormPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer wormServer.Close()

	logger := slogtest.Make(t, nil)
	worm := backends.NewWORM(wormServer.URL, logger)
	auditor := forgeaudit.NewForgeAuditor(noopBackend{}, logger, worm)

	logID := uuid.New()
	logTime := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	alog := database.AuditLog{
		ID:   logID,
		Time: logTime,
	}
	err := auditor.Export(context.Background(), alog)
	require.NoError(t, err)

	// PP-18: WORM object written via PUT.
	assert.Equal(t, http.MethodPut, wormMethod, "WORM backend must use HTTP PUT")

	// PP-18: path follows immutable pattern audit/{year}/{month}/{day}/{id}.json
	wormPathRe := regexp.MustCompile(`^/audit/\d{4}/\d{2}/\d{2}/[0-9a-f-]+\.json$`)
	assert.Regexp(t, wormPathRe, wormPath, "WORM object path must match immutable pattern")
	assert.Contains(t, wormPath, logID.String(), "WORM path must embed the log ID")
}

// TestForgeAuditor_NonAuditorGets403 is a documentation test for PP-18.
// It is skipped because it requires a live coderd deployment with RBAC enabled.
// The comment block describes what the live acceptance test would assert.
func TestForgeAuditor_NonAuditorGets403(t *testing.T) {
	t.Parallel()
	t.Skip("requires live coderd with RBAC")

	/*
	   Live acceptance test assertions (PP-18):

	   1. Deploy coderd and create two users via POST /api/v2/users:
	      - "auditor-user": assigned the built-in "auditor" role.
	      - "member-user": a plain member with no auditor role.

	   2. Authenticate as auditor-user and call GET /api/v2/audit.
	      - Assert: HTTP 200 and a non-empty audit log list.

	   3. Authenticate as member-user and call GET /api/v2/audit.
	      - Assert: HTTP 403 Forbidden.

	   4. Confirm the 403 body contains the standard Coder error envelope
	      with "detail" referencing insufficient permissions.

	   This validates the Forge RBAC layer correctly restricts audit log
	   visibility to holders of the auditor role, satisfying the PP-18
	   access-control acceptance criterion.
	*/
}

// TestForgeAuditor_DBError_AbortsFanout verifies that a DB failure causes
// Export to return the error without calling any fan-out backend.
func TestForgeAuditor_DBError_AbortsFanout(t *testing.T) {
	t.Parallel()

	dbErr := errors.New("db: connection refused")
	db := &recordingBackend{err: dbErr}
	fanout := &recordingBackend{}

	logger := slogtest.Make(t, nil)
	auditor := forgeaudit.NewForgeAuditor(db, logger, fanout)

	err := auditor.Export(context.Background(), database.AuditLog{
		ID:   uuid.New(),
		Time: time.Now(),
	})
	require.Error(t, err)
	require.ErrorIs(t, err, dbErr, "Export must propagate the DB error")
	assert.Empty(t, fanout.calls, "fan-out must not be called when DB fails")
}
