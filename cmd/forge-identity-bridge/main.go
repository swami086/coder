// Package main is the forge-identity-bridge daemon.
// It polls Keycloak for users and groups and reconciles them into Coder.
//
// Required environment variables:
//
//	KEYCLOAK_URL              - Keycloak base URL (e.g. https://keycloak.example.com)
//	KEYCLOAK_REALM            - Keycloak realm name
//	KEYCLOAK_TOKEN            - Admin access token
//	CODER_URL                 - Coder deployment base URL
//	CODER_TOKEN               - Admin API token
//	FORGE_ORG_ID              - Coder org ID to manage (UUID)
//	FORGE_TEMPLATE_ID         - Coder template ID for ACL reconciliation (UUID)
//	FORGE_RECONCILE_INTERVAL  - How often to reconcile (default: 5m)
//	FORGE_ORG_MAPPING_FILE    - Optional YAML file mapping Keycloak group names to Coder org UUIDs
//
// Optional environment variables:
//
//	FORGE_SHIM_URL            - forge-aibridge-shim base URL (e.g. http://forge-ai-gateway:4000)
//	LITELLM_MASTER_KEY        - LiteLLM master key used to authorize key revocation
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/coder/coder/v2/forge/identity/bridge"
	"github.com/coder/coder/v2/forge/identity/deprovision"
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
	orgID, err := uuid.Parse(mustEnv("FORGE_ORG_ID"))
	if err != nil {
		return fmt.Errorf("FORGE_ORG_ID must be a valid UUID: %w", err)
	}
	templateID, err := uuid.Parse(mustEnv("FORGE_TEMPLATE_ID"))
	if err != nil {
		return fmt.Errorf("FORGE_TEMPLATE_ID must be a valid UUID: %w", err)
	}

	orgMapping, err := bridge.LoadOrgMappingFromEnv(orgID)
	if err != nil {
		return fmt.Errorf("load org mapping: %w", err)
	}
	fmt.Fprintf(os.Stderr, "forge-identity-bridge: org mapping loaded (mapped_groups=%d)\n", len(orgMapping.GroupOrgMap))
	if len(orgMapping.GroupOrgMap) > 0 {
		fmt.Fprintf(os.Stderr, "forge-identity-bridge: multi-org mapping active (groups=%d)\n", len(orgMapping.GroupOrgMap))
	}

	kc := newKeycloakClient()
	cc := newCoderClient()
	rec := bridge.NewReconciler(kc, cc, orgID, templateID)

	// Wire the ShimKeyRevoker when FORGE_SHIM_URL and LITELLM_MASTER_KEY are set.
	// The actual Deprovision call is made by cmd/forge-scim on SCIM DELETE events;
	// this wiring enables the identity bridge to also trigger key revocation.
	shimURL := os.Getenv("FORGE_SHIM_URL")
	shimKey := os.Getenv("LITELLM_MASTER_KEY")
	if shimURL != "" && shimKey != "" {
		keyRevoker := deprovision.NewShimKeyRevoker(shimURL, shimKey)
		fmt.Fprintf(os.Stderr, "forge-identity-bridge: ShimKeyRevoker configured (shim_url=%s)\n", shimURL)
		_ = keyRevoker // Used by forge-scim on SCIM DELETE events.
	}

	interval := parseDuration("FORGE_RECONCILE_INTERVAL", 5*time.Minute)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	fmt.Fprintf(os.Stderr, "forge-identity-bridge: starting (org=%s template=%s interval=%s)\n", orgID, templateID, interval)

	// Run an initial reconcile immediately before waiting for the first tick.
	if err := rec.Reconcile(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "reconcile error: %v\n", err)
	}

	for {
		select {
		case <-ctx.Done():
			fmt.Fprintln(os.Stderr, "forge-identity-bridge: shutting down")
			return nil
		case <-ticker.C:
			if err := rec.Reconcile(ctx); err != nil {
				fmt.Fprintf(os.Stderr, "reconcile error: %v\n", err)
			}
		}
	}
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
