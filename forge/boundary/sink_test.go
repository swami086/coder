package boundary_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3"
	"cdr.dev/slog/v3/sloggers/slogtest"
	"github.com/coder/coder/v2/forge/boundary"
)

func TestSIEMSink_NoEndpoints_NoOp(t *testing.T) {
	t.Parallel()
	sink := boundary.NewSIEMSink("", "", slogtest.Make(t, nil).Leveled(slog.LevelDebug))
	// Must not panic or error.
	sink.Emit(context.Background(), boundary.DecisionEvent{
		WorkspaceID: "ws-1",
		Host:        "api.openai.com",
		Allowed:     true,
		Timestamp:   time.Now(),
	})
}

func TestSIEMSink_OTLPEndpoint_Emits(t *testing.T) {
	t.Parallel()
	received := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		received <- struct{}{}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	sink := boundary.NewSIEMSink(srv.URL, "", slogtest.Make(t, nil).Leveled(slog.LevelDebug))
	sink.Emit(context.Background(), boundary.DecisionEvent{
		WorkspaceID: "ws-1",
		Host:        "api.openai.com",
		Allowed:     false,
		Timestamp:   time.Now(),
	})
	require.Len(t, received, 1, "OTLP endpoint must receive one POST")
}

func TestSIEMSink_ServerError_Swallowed(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	sink := boundary.NewSIEMSink(srv.URL, "", slogtest.Make(t, nil).Leveled(slog.LevelDebug))
	// Must not panic; error is swallowed.
	sink.Emit(context.Background(), boundary.DecisionEvent{Host: "x.com", Timestamp: time.Now()})
}
