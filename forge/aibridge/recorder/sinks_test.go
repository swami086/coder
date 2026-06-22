package recorder_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3"
	"cdr.dev/slog/v3/sloggers/slogtest"
	aibrecorder "github.com/coder/coder/v2/aibridge/recorder"
	"github.com/coder/coder/v2/forge/aibridge/recorder"
)

func TestAtomicSink_EmptyURL_NoOp(t *testing.T) {
	t.Parallel()
	sink := recorder.NewAtomicSink("", slogtest.Make(t, nil).Leveled(slog.LevelDebug))
	err := sink.EmitInterception(context.Background(), &aibrecorder.InterceptionRecord{})
	require.NoError(t, err, "empty URL must be a no-op")
}

func TestAtomicSink_PostsPayload(t *testing.T) {
	t.Parallel()
	received := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- struct{}{}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	sink := recorder.NewAtomicSink(srv.URL, slogtest.Make(t, nil).Leveled(slog.LevelDebug))
	err := sink.EmitInterception(context.Background(), &aibrecorder.InterceptionRecord{
		InitiatorID: "user-1",
		Model:       "claude-3",
		Provider:    "anthropic",
	})
	require.NoError(t, err)
	select {
	case <-received:
	default:
		t.Fatal("expected HTTP POST to atomic sink")
	}
}

func TestOTelSink_EmptyEndpoint_NoOp(t *testing.T) {
	t.Parallel()
	sink := recorder.NewOTelSink("", slogtest.Make(t, nil).Leveled(slog.LevelDebug))
	require.NoError(t, sink.EmitInterception(context.Background(), &aibrecorder.InterceptionRecord{}))
}

func TestMultiSink_SinkError_DoesNotPropagate(t *testing.T) {
	t.Parallel()
	multi := recorder.NewMultiSink(
		slogtest.Make(t, nil).Leveled(slog.LevelDebug),
		&errAlwaysSink{},
	)
	// MultiSink must absorb errors and return nil.
	err := multi.EmitInterception(context.Background(), &aibrecorder.InterceptionRecord{})
	require.NoError(t, err)
}
