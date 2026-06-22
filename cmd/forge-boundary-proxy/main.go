// Package main is the forge-boundary-proxy daemon.
// It runs as an HTTP CONNECT proxy inside each workspace and enforces
// the Forge Agent Firewall egress allow-list (FORGE-201, PP-11).
//
// Workspace agents configure HTTP_PROXY=http://localhost:8888 to route
// all HTTP/HTTPS traffic through this proxy. Connections to destinations
// not in the allow-list are denied with 403.
//
// Environment variables:
//
//	FORGE_BOUNDARY_POLICY_PATH  - Path to YAML allow-list policy file
//	FORGE_BOUNDARY_LISTEN_ADDR  - Listen address (default: :8888)
//	FORGE_BOUNDARY_SIEM         - OTLP endpoint for decision events
//	FORGE_BOUNDARY_WAZUH        - Wazuh endpoint for decision events
//	FORGE_WORKSPACE_ID          - Workspace ID for attribution
//	FORGE_USER_ID               - User ID for attribution
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cdr.dev/slog/v3"
	"cdr.dev/slog/v3/sloggers/sloghuman"
	"github.com/coder/coder/v2/forge/boundary"
)

func main() {
	logger := slog.Make(sloghuman.Sink(os.Stderr))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	if err := run(ctx, logger); err != nil {
		logger.Error(ctx, "forge-boundary-proxy: fatal", slog.Error(err))
		os.Exit(1)
	}
}

func run(ctx context.Context, logger slog.Logger) error {
	policyPath := os.Getenv("FORGE_BOUNDARY_POLICY_PATH")
	listenAddr := getEnvOrDefault("FORGE_BOUNDARY_LISTEN_ADDR", ":8888")
	workspaceID := os.Getenv("FORGE_WORKSPACE_ID")
	userID := os.Getenv("FORGE_USER_ID")

	policy, err := loadPolicy(policyPath)
	if err != nil {
		return fmt.Errorf("load policy: %w", err)
	}

	logger.Info(ctx, "forge-boundary-proxy: loaded policy",
		slog.F("rules", len(policy.AllowedHosts)),
		slog.F("listen", listenAddr),
		slog.F("workspace_id", workspaceID),
	)

	otlpEndpoint := os.Getenv("FORGE_BOUNDARY_SIEM")
	wazuhEndpoint := os.Getenv("FORGE_BOUNDARY_WAZUH")
	var sink *boundary.SIEMSink
	if otlpEndpoint != "" || wazuhEndpoint != "" {
		sink = boundary.NewSIEMSink(otlpEndpoint, wazuhEndpoint, logger.Named("siem"))
	}

	proxy := &proxyServer{
		policy:      policy,
		sink:        sink,
		logger:      logger,
		workspaceID: workspaceID,
		userID:      userID,
	}

	srv := &http.Server{
		Addr:    listenAddr,
		Handler: proxy,
	}

	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	logger.Info(ctx, "forge-boundary-proxy: listening", slog.F("addr", listenAddr))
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
