// Package main is the forge-roles-bridge daemon.
// It reads a YAML file of custom role definitions and reconciles them into Coder.
//
// Required environment variables:
//
//	CODER_URL                 - Coder deployment base URL
//	CODER_TOKEN               - Admin API token
//	FORGE_ROLES_FILE          - Path to YAML file of role definitions
//	FORGE_ORG_ID              - Organization ID (UUID)
//	FORGE_RECONCILE_INTERVAL  - Reconcile interval (default: 5m)
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	rolesFile := mustEnv("FORGE_ROLES_FILE")
	interval := parseDuration("FORGE_RECONCILE_INTERVAL", 5*time.Minute)

	store := newCoderStore()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	fmt.Fprintf(os.Stderr, "forge-roles-bridge: starting (file=%s org=%s interval=%s)\n", rolesFile, store.orgID, interval)

	reconcileOnce := func() {
		desired, err := loadRolesFile(rolesFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "load roles file: %v\n", err)
			return
		}
		if err := store.reconcile(ctx, desired); err != nil {
			fmt.Fprintf(os.Stderr, "reconcile error: %v\n", err)
		}
	}

	// Run an initial reconcile immediately before waiting for the first tick.
	reconcileOnce()

	for {
		select {
		case <-ctx.Done():
			fmt.Fprintln(os.Stderr, "forge-roles-bridge: shutting down")
			return nil
		case <-ticker.C:
			reconcileOnce()
		}
	}
}

// ForgeRole is the YAML representation of a custom Coder role.
// Permissions are expressed as "resource_type:action" strings, e.g. "workspace:read".
type ForgeRole struct {
	Name        string   `yaml:"name"`
	DisplayName string   `yaml:"display_name"`
	OrgID       string   `yaml:"org_id"`
	Permissions []string `yaml:"permissions"`
}

func loadRolesFile(path string) ([]ForgeRole, error) {
	data, err := os.ReadFile(path) //nolint:gosec
	if err != nil {
		return nil, err
	}
	var out []ForgeRole
	if err := yaml.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("parse roles YAML: %w", err)
	}
	return out, nil
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		fmt.Fprintf(os.Stderr, "fatal: required env var %s is not set\n", key)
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
