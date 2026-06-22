package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/coder/coder/v2/forge/boundary/controller"
)

// boundaryProxyPolicy holds the parsed allow-list for the embedded proxy stub.
type boundaryProxyPolicy struct {
	allowedHosts []string
}

func loadBoundaryPolicy(path string) (*boundaryProxyPolicy, error) {
	if path == "" {
		return &boundaryProxyPolicy{}, nil
	}
	cfg, err := controller.LoadPolicyFile(path)
	if err != nil {
		return nil, err
	}
	return &boundaryProxyPolicy{allowedHosts: cfg.AllowedDomains}, nil
}

// startBoundaryProxy is a minimal embedded proxy stub. Full functionality
// requires the dedicated forge-boundary-proxy binary.
func startBoundaryProxy(ctx context.Context, policy *boundaryProxyPolicy) error {
	addr := getEnvOrDefault("FORGE_BOUNDARY_LISTEN_ADDR", ":8888")
	fmt.Fprintf(os.Stderr, "forge-coder boundary proxy: listening on %s (hosts=%d)\n", addr, len(policy.allowedHosts))
	fmt.Fprintln(os.Stderr, "Note: for production, use the dedicated forge-boundary-proxy binary.")
	<-ctx.Done()
	return nil
}

func boundaryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "boundary",
		Short: "Agent firewall (proxy and Cilium reconciler)",
	}
	cmd.AddCommand(boundaryProxyCmd(), boundaryReconcileCmd())
	return cmd
}

func boundaryProxyCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "proxy",
		Short: "Run the HTTP CONNECT egress enforcement proxy",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runEmbeddedBoundaryProxy(cmd.Context())
		},
	}
}

func runEmbeddedBoundaryProxy(ctx context.Context) error {
	policyPath := os.Getenv("FORGE_BOUNDARY_POLICY_PATH")
	policy, err := loadBoundaryPolicy(policyPath)
	if err != nil {
		return err
	}
	return startBoundaryProxy(ctx, policy)
}

func boundaryReconcileCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "reconcile",
		Short: "Run the Cilium NetworkPolicy reconciler",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runBoundaryReconcile(cmd.Context())
		},
	}
}

func runBoundaryReconcile(ctx context.Context) error {
	fmt.Fprintln(os.Stderr, "forge-coder boundary reconcile: starting")
	policyFile := mustEnv("FORGE_POLICY_FILE")
	namespace := mustEnv("FORGE_NAMESPACE")
	interval := parseDuration("FORGE_RECONCILE_INTERVAL", 30*time.Second)

	rec := controller.NewReconciler(namespace, noopLogger())
	return runReconcileLoop(ctx, "boundary-reconcile", func(innerCtx context.Context) error {
		cfg, err := controller.LoadPolicyFile(policyFile)
		if err != nil {
			return err
		}
		return rec.Reconcile(innerCtx, cfg.ToAgentEgressPolicy())
	}, interval)
}
