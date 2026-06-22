// Package main is the forge-aibridge-shim binary.
// It sits between workspace agents and LiteLLM, exchanging Coder session
// tokens for LiteLLM virtual keys.
//
// Environment variables:
//
//	CODER_URL             Coder deployment base URL (required)
//	LITELLM_URL           LiteLLM proxy URL (required)
//	LITELLM_MASTER_KEY    LiteLLM master key (required)
//	FORGE_SHIM_ADDR       Listen address (default: :4001)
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
	"github.com/coder/coder/v2/forge/aibridge/shim"
)

func main() {
	logger := slog.Make(sloghuman.Sink(os.Stderr))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if err := run(ctx, logger); err != nil {
		logger.Error(ctx, "forge-aibridge-shim: fatal", slog.Error(err))
		os.Exit(1)
	}
}

func run(ctx context.Context, logger slog.Logger) error {
	cfg := shim.Config{
		CoderURL:         mustEnv("CODER_URL"),
		LiteLLMURL:       mustEnv("LITELLM_URL"),
		LiteLLMMasterKey: mustEnv("LITELLM_MASTER_KEY"),
		ListenAddr:       getEnvOrDefault("FORGE_SHIM_ADDR", ":4001"),
	}

	s, err := shim.New(cfg, logger)
	if err != nil {
		return err
	}

	srv := &http.Server{Addr: cfg.ListenAddr, Handler: s}
	go func() {
		<-ctx.Done()
		_ = srv.Shutdown(context.Background()) //nolint:contextcheck
	}()

	logger.Info(ctx, "forge-aibridge-shim: listening",
		slog.F("addr", cfg.ListenAddr),
		slog.F("litellm", cfg.LiteLLMURL),
	)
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
