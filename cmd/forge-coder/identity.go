package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/coder/coder/v2/codersdk"
	"github.com/coder/coder/v2/forge/identity/bridge"
	"github.com/coder/coder/v2/forge/identity/scim"
)

func identityCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "identity",
		Short: "Identity management (Keycloak bridge, roles, SCIM)",
	}
	cmd.AddCommand(
		identityBridgeCmd(),
		identitySCIMCmd(),
	)
	return cmd
}

func identityBridgeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "bridge",
		Short: "Run the Keycloak to Coder identity bridge",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runIdentityBridge(cmd.Context())
		},
	}
}

func runIdentityBridge(ctx context.Context) error {
	orgIDStr := mustEnv("FORGE_ORG_ID")
	orgID, err := uuid.Parse(orgIDStr)
	if err != nil {
		return fmt.Errorf("FORGE_ORG_ID must be a valid UUID: %w", err)
	}
	rawURL := mustEnv("CODER_URL")
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("CODER_URL is not a valid URL: %w", err)
	}
	coderClient := codersdk.New(u, codersdk.WithSessionToken(mustEnv("CODER_TOKEN")))
	kcClient := newKeycloakBridgeClient()
	rec := bridge.NewReconciler(kcClient, coderClient, orgID, orgID)

	interval := parseDuration("FORGE_RECONCILE_INTERVAL", 5*time.Minute)
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	fmt.Fprintf(os.Stderr, "forge-coder identity bridge: starting (org=%s)\n", orgID)
	if err := rec.Reconcile(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "reconcile error: %v\n", err)
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := rec.Reconcile(ctx); err != nil {
				fmt.Fprintf(os.Stderr, "reconcile error: %v\n", err)
			}
		}
	}
}

func identitySCIMCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "scim",
		Short: "Run the SCIM 2.0 server",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSCIMServer(cmd.Context())
		},
	}
}

func runSCIMServer(ctx context.Context) error {
	coderClient := scim.NewHTTPCoderClient(mustEnv("CODER_URL"), mustEnv("CODER_TOKEN"))
	srv := scim.NewServer(coderClient, os.Getenv("FORGE_SCIM_TOKEN"), noopLogger())
	addr := getEnvOrDefault("FORGE_SCIM_ADDR", ":8443")

	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	fmt.Fprintf(os.Stderr, "forge-coder identity scim: listening on %s\n", addr)
	server := &http.Server{Addr: addr, Handler: srv}
	go func() { <-ctx.Done(); _ = server.Shutdown(context.Background()) }()
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}
