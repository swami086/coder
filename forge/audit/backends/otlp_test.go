package backends_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/forge/audit/backends"
)

func TestOTLPBackend_Export(t *testing.T) {
	t.Parallel()

	t.Run("PostsToVOneLogs", func(t *testing.T) {
		t.Parallel()

		var received database.AuditLog
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/v1/logs", r.URL.Path)
			assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
			err := json.NewDecoder(r.Body).Decode(&received)
			assert.NoError(t, err)
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		alog := database.AuditLog{ID: uuid.New()}
		b := backends.NewOTLP(srv.URL, slog.Make())
		err := b.Export(context.Background(), alog)
		require.NoError(t, err)
		require.Equal(t, alog.ID, received.ID)
	})

	t.Run("NoOpOnEmptyEndpoint", func(t *testing.T) {
		t.Parallel()

		b := backends.NewOTLP("", slog.Make())
		err := b.Export(context.Background(), database.AuditLog{ID: uuid.New()})
		require.NoError(t, err)
	})

	t.Run("SwallowsTransportError", func(t *testing.T) {
		t.Parallel()

		// Point at a port that is not listening.
		b := backends.NewOTLP("http://127.0.0.1:1", slog.Make())
		err := b.Export(context.Background(), database.AuditLog{ID: uuid.New()})
		require.NoError(t, err)
	})
}
