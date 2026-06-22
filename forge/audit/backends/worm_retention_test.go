package backends_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/forge/audit/backends"
)

func TestWORMRetentionManager_Purge(t *testing.T) {
	t.Parallel()

	var deleteCalled atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deleteCalled.Add(1)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	mgr := backends.NewWORMRetentionManager(srv.URL, 30, slog.Make())
	// Set clock to a known time so purge targets deterministic days.
	mgr.SetClock(func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) })

	err := mgr.Purge(context.Background())
	require.NoError(t, err)
	// 31 days checked = 31 DELETE requests (one sentinel per day).
	require.Equal(t, int64(31), deleteCalled.Load())
}

func TestWORMRetentionManager_NoBucket(t *testing.T) {
	t.Parallel()
	mgr := backends.NewWORMRetentionManager("", 30, slog.Make())
	err := mgr.Purge(context.Background())
	require.NoError(t, err)
}
