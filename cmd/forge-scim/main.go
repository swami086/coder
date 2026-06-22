// Package main is the forge-scim server binary.
// It serves a SCIM 2.0 endpoint that provisions and deprovisions Coder users.
//
// Required environment variables:
//
//	CODER_URL         - Coder deployment base URL
//	CODER_TOKEN       - Admin API token
//	FORGE_SCIM_TOKEN  - Bearer token for SCIM endpoint auth (leave empty to disable)
//	FORGE_SCIM_ADDR   - Listen address (default: :8443)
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
	"github.com/coder/coder/v2/forge/identity/scim"
)

func main() {
	logger := slog.Make(sloghuman.Sink(os.Stderr))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	if err := run(ctx, logger); err != nil {
		logger.Error(ctx, "forge-scim: fatal", slog.Error(err))
		os.Exit(1)
	}
}

func run(ctx context.Context, logger slog.Logger) error {
	coderURL := mustEnv("CODER_URL")
	coderToken := mustEnv("CODER_TOKEN")
	scimToken := os.Getenv("FORGE_SCIM_TOKEN")
	addr := getEnvOrDefault("FORGE_SCIM_ADDR", ":8443")

	coderClient := scim.NewHTTPCoderClient(coderURL, coderToken)
	server := scim.NewServer(coderClient, scimToken, logger)

	srv := &http.Server{Addr: addr, Handler: server}

	go func() {
		<-ctx.Done()
		//nolint:contextcheck
		_ = srv.Shutdown(context.Background())
	}()

	logger.Info(ctx, "forge-scim: listening", slog.F("addr", addr))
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
