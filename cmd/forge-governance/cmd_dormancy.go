package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/coder/coder/v2/forge/governance"
)

func dormancyCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "dormancy",
		Short: "Run the workspace dormancy controller",
		Long: `Periodically reconciles workspaces against the dormancy policy.
Warns at configurable intervals and auto-deletes after the threshold.

Environment variables:
  CODER_URL                  Coder deployment base URL (required)
  CODER_TOKEN                Admin API token (required)
  FORGE_ORG_ID               Organization ID to govern (required)
  FORGE_DORMANCY_THRESHOLD   Idle duration before delete, e.g. 720h (default 720h)
  FORGE_GRACE_PERIOD         Extra time after threshold before delete (default 24h)
  FORGE_WARN_AT              Comma-separated warn-before durations, e.g. 168h,48h,24h
  FORGE_RECONCILE_INTERVAL   How often to run, e.g. 1h (default 1h)`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDormancy(cmd.Context())
		},
	}
}

func runDormancy(ctx context.Context) error {
	client := newCoderAPIClient()
	policy := governance.GovernancePolicy{
		OrgID:                   mustEnv("FORGE_ORG_ID"),
		DormancyThreshold:       parseDuration("FORGE_DORMANCY_THRESHOLD", 720*time.Hour),
		GracePeriod:             parseDuration("FORGE_GRACE_PERIOD", 24*time.Hour),
		WarnAt:                  parseWarnAt(),
		RequireInitialReconcile: true,
	}

	ctrl := governance.NewDormancyController(client, policy)

	interval := parseDuration("FORGE_RECONCILE_INTERVAL", time.Hour)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	fmt.Fprintf(os.Stderr, "forge-governance dormancy: starting (interval=%s threshold=%s)\n",
		interval, policy.DormancyThreshold)

	// Run immediately on startup.
	if err := ctrl.Reconcile(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "reconcile error: %v\n", err)
	}

	for {
		select {
		case <-ctx.Done():
			fmt.Fprintln(os.Stderr, "forge-governance dormancy: shutting down")
			return nil
		case <-ticker.C:
			if err := ctrl.Reconcile(ctx); err != nil {
				fmt.Fprintf(os.Stderr, "reconcile error: %v\n", err)
			}
		}
	}
}

func parseDuration(envKey string, def time.Duration) time.Duration {
	v := os.Getenv(envKey)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warn: invalid %s=%q, using default %s\n", envKey, v, def)
		return def
	}
	return d
}

func parseWarnAt() []time.Duration {
	v := os.Getenv("FORGE_WARN_AT")
	if v == "" {
		return []time.Duration{7 * 24 * time.Hour, 2 * 24 * time.Hour, 24 * time.Hour}
	}
	var out []time.Duration
	for _, s := range splitTrim(v, ",") {
		d, err := time.ParseDuration(s)
		if err != nil {
			continue
		}
		out = append(out, d)
	}
	return out
}
