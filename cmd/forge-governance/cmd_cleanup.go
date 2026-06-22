package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/coder/coder/v2/forge/governance"
)

func cleanupCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "cleanup",
		Short: "Run the failed workspace build cleanup job",
		Long: `Periodically deletes failed workspace builds older than FORGE_BUILD_RETENTION.

Environment variables:
  CODER_URL                Coder deployment base URL (required)
  CODER_TOKEN              Admin API token (required)
  FORGE_ORG_ID             Organization ID (required)
  FORGE_BUILD_RETENTION    How long to keep failed builds (default: 168h = 7 days)
  FORGE_RECONCILE_INTERVAL Reconcile interval (default: 24h)`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCleanup(cmd.Context())
		},
	}
}

func runCleanup(ctx context.Context) error {
	client := newCleanupAPIClient()
	policy := governance.FailedBuildCleanupPolicy{
		OrgID:                   mustEnv("FORGE_ORG_ID"),
		FailedBuildRetention:    parseDuration("FORGE_BUILD_RETENTION", 7*24*time.Hour),
		RequireInitialReconcile: true,
	}
	ctrl := governance.NewCleanupController(client, policy)

	interval := parseDuration("FORGE_RECONCILE_INTERVAL", 24*time.Hour)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	fmt.Fprintf(os.Stderr, "forge-governance cleanup: starting (retention=%s interval=%s)\n",
		policy.FailedBuildRetention, interval)

	if err := ctrl.Reconcile(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "cleanup reconcile error: %v\n", err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := ctrl.Reconcile(ctx); err != nil {
				fmt.Fprintf(os.Stderr, "cleanup reconcile error: %v\n", err)
			}
		}
	}
}

// cleanupAPIClient implements governance.BuildClient via the Coder REST API.
type cleanupAPIClient struct {
	baseURL string
	token   string
	http    *http.Client
}

func newCleanupAPIClient() *cleanupAPIClient {
	return &cleanupAPIClient{
		baseURL: mustEnv("CODER_URL"),
		token:   mustEnv("CODER_TOKEN"),
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

var _ governance.BuildClient = (*cleanupAPIClient)(nil)

func (c *cleanupAPIClient) ListFailedBuilds(ctx context.Context, orgID string, finishedBefore time.Time) ([]governance.BuildInfo, error) {
	url := fmt.Sprintf("%s/api/v2/workspacebuilds?organization=%s&status=failed&limit=1000",
		c.baseURL, orgID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Coder-Session-Token", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var body struct {
		Builds []struct {
			ID          string     `json:"id"`
			WorkspaceID string     `json:"workspace_id"`
			Status      string     `json:"status"`
			UpdatedAt   *time.Time `json:"updated_at,omitempty"`
		} `json:"builds"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	var out []governance.BuildInfo
	for _, b := range body.Builds {
		if b.UpdatedAt != nil && b.UpdatedAt.Before(finishedBefore) {
			out = append(out, governance.BuildInfo{
				ID:          b.ID,
				WorkspaceID: b.WorkspaceID,
				Status:      b.Status,
				FinishedAt:  b.UpdatedAt,
			})
		}
	}
	return out, nil
}

func (c *cleanupAPIClient) DeleteBuild(ctx context.Context, buildID string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete,
		c.baseURL+"/api/v2/workspacebuilds/"+buildID, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Coder-Session-Token", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}
