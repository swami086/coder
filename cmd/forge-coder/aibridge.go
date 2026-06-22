package main

import (
	"context"
	"fmt"
	"net/http"
	"os"

	"github.com/spf13/cobra"

	"cdr.dev/slog/v3"
	"cdr.dev/slog/v3/sloggers/sloghuman"
	"github.com/coder/coder/v2/forge/aibridge/shim"
)

func aibridgeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "aibridge",
		Short: "AI Bridge auth/provenance shim",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAIBridgeShim(cmd.Context())
		},
	}
}

func runAIBridgeShim(ctx context.Context) error {
	logger := slog.Make(sloghuman.Sink(os.Stderr))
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
	go func() { <-ctx.Done(); _ = srv.Shutdown(context.Background()) }()

	fmt.Fprintf(os.Stderr, "forge-coder aibridge shim: listening on %s\n", cfg.ListenAddr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}
