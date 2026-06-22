// Package main is the forge-branding API server.
// It serves a REST API for managing per-org BrandingProfiles and applying
// them to Coder's appearance system.
//
// Required environment variables:
//
//	CODER_URL            - Coder deployment base URL
//	CODER_TOKEN          - Admin API token
//	FORGE_BRANDING_DIR   - Directory for profile JSON storage (default: /var/lib/forge/branding)
//	FORGE_BRANDING_ADDR  - Listen address (default: :8444)
//	FORGE_BRANDING_TOKEN - Bearer token for API auth (optional)
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"cdr.dev/slog/v3"
	"cdr.dev/slog/v3/sloggers/sloghuman"
	brandingapi "github.com/coder/coder/v2/forge/branding/api"
)

func main() {
	logger := slog.Make(sloghuman.Sink(os.Stderr))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if err := run(ctx, logger); err != nil {
		logger.Error(ctx, "forge-branding: fatal", slog.Error(err))
		os.Exit(1)
	}
}

func run(ctx context.Context, logger slog.Logger) error {
	coderURL := mustEnv("CODER_URL")
	coderToken := mustEnv("CODER_TOKEN")
	storeDir := getEnvOrDefault("FORGE_BRANDING_DIR", "/var/lib/forge/branding")
	addr := getEnvOrDefault("FORGE_BRANDING_ADDR", ":8444")
	adminToken := os.Getenv("FORGE_BRANDING_TOKEN")

	store, err := brandingapi.NewStore(storeDir)
	if err != nil {
		return fmt.Errorf("init store: %w", err)
	}

	coderClient := brandingapi.NewHTTPCoderBrandingClient(coderURL, coderToken)
	server := brandingapi.NewServer(store, coderClient, adminToken, logger)

	srv := &http.Server{Addr: addr, Handler: server}
	go func() {
		<-ctx.Done()
		_ = srv.Shutdown(context.Background()) //nolint:contextcheck
	}()

	logger.Info(ctx, "forge-branding: listening", slog.F("addr", addr), slog.F("store_dir", storeDir))
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		fmt.Fprintf(os.Stderr, "fatal: %s not set\n", key)
		os.Exit(1)
	}
	return v
}

func getEnvOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
