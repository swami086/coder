package backends_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/forge/audit/backends"
)

func TestWORMBackend_Export(t *testing.T) {
	t.Parallel()

	t.Run("ImmutablePathPattern", func(t *testing.T) {
		t.Parallel()

		logID := uuid.MustParse("11111111-2222-3333-4444-555555555555")
		logTime := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)

		var receivedPath string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPut, r.Method)
			receivedPath = r.URL.Path
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		alog := database.AuditLog{ID: logID, Time: logTime}
		b := backends.NewWORM(srv.URL, slog.Make())
		err := b.Export(context.Background(), alog)
		require.NoError(t, err)

		expected := "/audit/2026/06/21/11111111-2222-3333-4444-555555555555.json"
		require.Equal(t, expected, receivedPath)
	})

	t.Run("NoOpOnEmptyBucket", func(t *testing.T) {
		t.Parallel()

		b := backends.NewWORM("", slog.Make())
		err := b.Export(context.Background(), database.AuditLog{ID: uuid.New()})
		require.NoError(t, err)
	})

	t.Run("SwallowsTransportError", func(t *testing.T) {
		t.Parallel()

		b := backends.NewWORM("http://127.0.0.1:1", slog.Make())
		err := b.Export(context.Background(), database.AuditLog{
			ID:   uuid.New(),
			Time: time.Now(),
		})
		require.NoError(t, err)
	})
}
