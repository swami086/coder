package main

import (
	"context"
	"fmt"
	"net/http"
	"os"

	"github.com/spf13/cobra"

	"cdr.dev/slog/v3"
	"cdr.dev/slog/v3/sloggers/sloghuman"
	brandingapi "github.com/coder/coder/v2/forge/branding/api"
)

func brandingCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "branding",
		Short: "Per-org branding API server",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runBranding(cmd.Context())
		},
	}
}

func runBranding(ctx context.Context) error {
	logger := slog.Make(sloghuman.Sink(os.Stderr))
	storeDir := getEnvOrDefault("FORGE_BRANDING_DIR", "/var/lib/forge/branding")
	addr := getEnvOrDefault("FORGE_BRANDING_ADDR", ":8444")

	store, err := brandingapi.NewStore(storeDir)
	if err != nil {
		return fmt.Errorf("init branding store: %w", err)
	}

	coderClient := brandingapi.NewHTTPCoderBrandingClient(mustEnv("CODER_URL"), mustEnv("CODER_TOKEN"))
	server := brandingapi.NewServer(store, coderClient, os.Getenv("FORGE_BRANDING_TOKEN"), logger)

	srv := &http.Server{Addr: addr, Handler: server}
	go func() { <-ctx.Done(); _ = srv.Shutdown(context.Background()) }()

	fmt.Fprintf(os.Stderr, "forge-coder branding: listening on %s\n", addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}
