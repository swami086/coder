// Package main is the Forge Mission Control unified status server.
// It aggregates health status from all forge subsystems and provides:
//
//	/ - HTML dashboard (auto-refreshes every 30s)
//	/status - JSON status endpoint
//	/metrics - Prometheus metrics
//	/healthz - Health check
//
// Environment variables:
//
//	FORGE_MC_ADDR              Listen address (default: :8446)
//	FORGE_POLL_INTERVAL        Status poll interval (default: 30s)
//	FORGE_AI_GATEWAY_HEALTH    AI Gateway health URL
//	FORGE_BOUNDARY_PROXY_HEALTH Boundary proxy health URL
//	FORGE_SCIM_HEALTH          SCIM server health URL
//	FORGE_AUDIT_EXPORT_HEALTH  Audit export health URL
//	FORGE_BRANDING_HEALTH      Branding API health URL
//	CODER_HEALTH_URL           Coder deployment health URL
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "forge-mission-control:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	addr := getEnvOrDefault("FORGE_MC_ADDR", ":8446")
	pollInterval := parseDuration("FORGE_POLL_INTERVAL", 30*time.Second)

	agg := NewAggregator()

	// Initial poll before serving requests.
	agg.Poll(ctx)

	// Background polling loop.
	go func() {
		ticker := time.NewTicker(pollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				agg.Poll(ctx)
			}
		}
	}()

	mux := http.NewServeMux()
	mux.Handle("/", serveDashboard(agg))
	mux.Handle("/status", serveStatus(agg))
	mux.Handle("/metrics", serveMetrics(agg))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	srv := &http.Server{Addr: addr, Handler: mux}
	go func() { <-ctx.Done(); srv.Shutdown(context.Background()) }() //nolint:errcheck

	fmt.Fprintf(os.Stderr, "forge-mission-control: listening on %s\n", addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func getEnvOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func parseDuration(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}
