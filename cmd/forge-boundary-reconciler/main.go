// Package main is the forge-boundary-reconciler daemon.
// It watches a policy file (or ConfigMap mounted as a file) and reconciles
// the CiliumNetworkPolicy in the target namespace.
//
// Environment variables:
//
//	FORGE_POLICY_FILE          Path to AgentEgressPolicy YAML file (required)
//	FORGE_NAMESPACE            Kubernetes namespace (required)
//	FORGE_RECONCILE_INTERVAL   How often to re-read and apply (default: 30s)
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cdr.dev/slog/v3"
	"cdr.dev/slog/v3/sloggers/sloghuman"
	"github.com/coder/coder/v2/forge/boundary/controller"
)

func main() {
	logger := slog.Make(sloghuman.Sink(os.Stderr))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if err := run(ctx, logger); err != nil {
		logger.Error(ctx, "forge-boundary-reconciler: fatal", slog.Error(err))
		os.Exit(1)
	}
}

func run(ctx context.Context, logger slog.Logger) error {
	policyFile := mustEnv("FORGE_POLICY_FILE")
	namespace := mustEnv("FORGE_NAMESPACE")
	interval := parseDuration("FORGE_RECONCILE_INTERVAL", 30*time.Second)

	rec := controller.NewReconciler(namespace, logger)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	logger.Info(ctx, "forge-boundary-reconciler: starting",
		slog.F("namespace", namespace),
		slog.F("policy_file", policyFile),
		slog.F("interval", interval),
	)

	reconcileOnce := func() {
		cfg, err := controller.LoadPolicyFile(policyFile)
		if err != nil {
			logger.Warn(ctx, "load policy file failed", slog.Error(err))
			return
		}
		policy := cfg.ToAgentEgressPolicy()
		if err := rec.Reconcile(ctx, policy); err != nil {
			logger.Warn(ctx, "reconcile failed", slog.Error(err))
		}
	}

	reconcileOnce()

	for {
		select {
		case <-ctx.Done():
			logger.Info(ctx, "forge-boundary-reconciler: shutting down")
			return nil
		case <-ticker.C:
			reconcileOnce()
		}
	}
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		fmt.Fprintf(os.Stderr, "fatal: %s not set\n", key)
		os.Exit(1)
	}
	return v
}

func parseDuration(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}
