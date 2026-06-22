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

func governanceCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "governance",
		Short: "Resource governance controllers (dormancy, autostop, quota, enforce-updates)",
	}
	cmd.AddCommand(
		governanceDormancyCmd(),
		governanceAutostopCmd(),
		governanceQuotaCmd(),
		governanceEnforceUpdatesCmd(),
	)
	return cmd
}

func governanceDormancyCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "dormancy",
		Short: "Run the workspace dormancy controller",
		Long: `Periodically reconciles workspaces against the dormancy policy.
Environment: CODER_URL, CODER_TOKEN, FORGE_ORG_ID, FORGE_DORMANCY_THRESHOLD, FORGE_RECONCILE_INTERVAL`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDormancy(cmd.Context())
		},
	}
}

func runDormancy(ctx context.Context) error {
	client := newGovernanceAPIClient()
	policy := governance.GovernancePolicy{
		OrgID:                   mustEnv("FORGE_ORG_ID"),
		DormancyThreshold:       parseDuration("FORGE_DORMANCY_THRESHOLD", 720*time.Hour),
		GracePeriod:             parseDuration("FORGE_GRACE_PERIOD", 24*time.Hour),
		WarnAt:                  parseWarnAt(),
		RequireInitialReconcile: true,
	}
	ctrl := governance.NewDormancyController(client, policy)
	return runReconcileLoop(ctx, "dormancy", ctrl.Reconcile, parseDuration("FORGE_RECONCILE_INTERVAL", time.Hour))
}

func governanceAutostopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "autostop",
		Short: "Run the autostop-requirement enforcement loop",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAutostop(cmd.Context())
		},
	}
}

func runAutostop(ctx context.Context) error {
	client := newGovernanceAPIClient()
	policy := governance.GovernancePolicy{
		OrgID:               mustEnv("FORGE_ORG_ID"),
		AutostopRequirement: true,
		QuietHoursStart:     parseIntEnv("FORGE_QUIET_HOURS_START", 0),
		QuietHoursEnd:       parseIntEnv("FORGE_QUIET_HOURS_END", 6),
	}
	ctrl := governance.NewAutostopController(policy)
	interval := parseDuration("FORGE_CHECK_INTERVAL", 5*time.Minute)
	return runLoopFunc(ctx, "autostop", interval, func(innerCtx context.Context) error {
		if ctrl.ShouldStop() {
			workspaces, err := client.ListWorkspaces(innerCtx, policy.OrgID)
			if err != nil {
				return err
			}
			for _, ws := range workspaces {
				fmt.Fprintf(os.Stderr, "autostop: stopping %s\n", ws.ID)
				_ = stopWorkspaceViaBuildsAPI(innerCtx, client.baseURL, client.token, ws.ID)
			}
		}
		return nil
	})
}

func governanceQuotaCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "quota",
		Short: "Run the workspace quota enforcement webhook",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runQuota(cmd.Context())
		},
	}
}

func governanceEnforceUpdatesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "enforce-updates",
		Short: "Run the workspace update enforcement controller",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runEnforceUpdatesForgeCoder(cmd.Context())
		},
	}
}

func runEnforceUpdatesForgeCoder(ctx context.Context) error {
	client := newGovernanceAPIClient()
	policy := governance.GovernancePolicy{
		OrgID:                   mustEnv("FORGE_ORG_ID"),
		RequireInitialReconcile: true,
	}
	grace := parseDuration("FORGE_UPDATE_GRACE", 24*time.Hour)
	ctrl := governance.NewUpdateController(client, policy, grace)
	return runReconcileLoop(ctx, "enforce-updates", ctrl.Reconcile, parseDuration("FORGE_RECONCILE_INTERVAL", time.Hour))
}

// runReconcileLoop runs a reconcile function on a ticker until ctx is cancelled.
func runReconcileLoop(ctx context.Context, name string, reconcile func(context.Context) error, interval time.Duration) error {
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	fmt.Fprintf(os.Stderr, "forge-coder governance %s: starting (interval=%s)\n", name, interval)

	if err := reconcile(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "%s: reconcile error: %v\n", name, err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := reconcile(ctx); err != nil {
				fmt.Fprintf(os.Stderr, "%s: reconcile error: %v\n", name, err)
			}
		}
	}
}

func runLoopFunc(ctx context.Context, name string, interval time.Duration, fn func(context.Context) error) error {
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	fmt.Fprintf(os.Stderr, "forge-coder %s: starting (interval=%s)\n", name, interval)

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := fn(ctx); err != nil {
				fmt.Fprintf(os.Stderr, "%s error: %v\n", name, err)
			}
		}
	}
}
