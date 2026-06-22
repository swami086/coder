package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAggregator_Poll_AllUnconfigured(t *testing.T) {
	t.Parallel()

	// Create aggregator with no env vars — all subsystems "unconfigured".
	agg := &Aggregator{
		client: &http.Client{},
		subsystems: []subsystemConfig{
			{name: "Test", healthURL: ""},
		},
	}
	status := agg.Poll(context.Background())
	require.NotNil(t, status)
	require.Len(t, status.Subsystems, 1)
	require.Equal(t, "unconfigured", status.Subsystems[0].Status)
}

func TestAggregator_Poll_Healthy(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	agg := &Aggregator{
		client: &http.Client{},
		subsystems: []subsystemConfig{
			{name: "Test", healthURL: srv.URL + "/healthz"},
		},
	}
	status := agg.Poll(context.Background())
	require.Equal(t, "ok", status.Subsystems[0].Status)
	require.Equal(t, "healthy", status.Overall)
}

func TestAggregator_Poll_Unreachable(t *testing.T) {
	t.Parallel()

	agg := &Aggregator{
		client: &http.Client{},
		subsystems: []subsystemConfig{
			{name: "Bad", healthURL: "http://127.0.0.1:1"}, // unreachable
		},
	}
	status := agg.Poll(context.Background())
	require.Equal(t, "unreachable", status.Subsystems[0].Status)
}

func TestServeDashboard(t *testing.T) {
	t.Parallel()

	agg := &Aggregator{client: &http.Client{}}
	agg.Poll(context.Background())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	serveDashboard(agg)(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "Forge Mission Control")
}

func TestServeMetrics(t *testing.T) {
	t.Parallel()

	agg := &Aggregator{
		client: &http.Client{},
		subsystems: []subsystemConfig{
			{name: "Test", healthURL: ""},
		},
	}
	agg.Poll(context.Background())

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rr := httptest.NewRecorder()
	serveMetrics(agg)(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "forge_subsystem_healthy")
}
