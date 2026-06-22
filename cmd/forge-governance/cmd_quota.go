package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/coder/coder/v2/forge/edition"
	"github.com/coder/coder/v2/forge/governance"
)

func quotaCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "quota",
		Short: "Run the workspace quota enforcement webhook",
		Long: `Serves an HTTP admission webhook that enforces per-user workspace quotas.
Returns 403 when the user has reached MaxWorkspacesPerUser. Integrate with
Coder's workspace build pre-hook or a policy engine.

Environment variables:
  CODER_URL                   Coder deployment base URL (required)
  CODER_TOKEN                 Admin API token (required)
  FORGE_ORG_ID                Organization ID (required)
  FORGE_MAX_WORKSPACES_USER   Max workspaces per user (required, 0 = unlimited)
  FORGE_QUOTA_ADDR            Listen address (default :8090)`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runQuota(cmd.Context())
		},
	}
}

func runQuota(ctx context.Context) error {
	client := newCoderAPIClient()
	policy := governance.GovernancePolicy{
		OrgID:                mustEnv("FORGE_ORG_ID"),
		MaxWorkspacesPerUser: parseIntEnv("FORGE_MAX_WORKSPACES_USER", 0),
	}
	enforcer := governance.NewQuotaEnforcer(client, policy)
	addr := getEnvOrDefault("FORGE_QUOTA_ADDR", ":8090")

	mux := http.NewServeMux()
	mux.HandleFunc("/check", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			UserID string `json:"user_id"`
			OrgID  string `json:"org_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := enforcer.Check(r.Context(), req.UserID, req.OrgID); err != nil {
			if edition.IsEnterprise() {
				http.Error(w, err.Error(), http.StatusForbidden)
				return
			}
			// Community edition: log but allow.
			fmt.Fprintf(os.Stderr, "quota: would block user %s (observe-only mode)\n", req.UserID)
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "allowed"})
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	srv := &http.Server{Addr: addr, Handler: mux}
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	fmt.Fprintf(os.Stderr, "forge-governance quota: listening on %s (edition=%s)\n",
		addr, edition.Load())

	go func() {
		<-ctx.Done()
		_ = srv.Shutdown(context.Background())
	}()
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func getEnvOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
