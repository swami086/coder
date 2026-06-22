package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/coder/coder/v2/forge/governance"
)

func enforceUpdatesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "enforce-updates",
		Short: "Run the workspace template update enforcement controller",
		Long: `Periodically reconciles workspaces against their latest template version.
After the grace period, workspaces on outdated template versions are force-rebuilt.

Environment variables:
  CODER_URL                    Coder deployment base URL (required)
  CODER_TOKEN                  Admin API token (required)
  FORGE_ORG_ID                 Organization ID (required)
  FORGE_UPDATE_GRACE           Grace period before forcing update (default: 24h)
  FORGE_RECONCILE_INTERVAL     Reconcile interval (default: 1h)`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runEnforceUpdates(cmd.Context())
		},
	}
}

func runEnforceUpdates(ctx context.Context) error {
	client := newUpdateAPIClient()
	policy := governance.GovernancePolicy{
		OrgID:                   mustEnv("FORGE_ORG_ID"),
		RequireInitialReconcile: true,
	}
	grace := parseDuration("FORGE_UPDATE_GRACE", 24*time.Hour)
	ctrl := governance.NewUpdateController(client, policy, grace)

	interval := parseDuration("FORGE_RECONCILE_INTERVAL", time.Hour)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	fmt.Fprintf(os.Stderr, "forge-governance enforce-updates: starting (grace=%s interval=%s)\n",
		grace, interval)

	if err := ctrl.Reconcile(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "reconcile error: %v\n", err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := ctrl.Reconcile(ctx); err != nil {
				fmt.Fprintf(os.Stderr, "reconcile error: %v\n", err)
			}
		}
	}
}

// updateAPIClient implements governance.UpdateClient via the Coder REST API.
type updateAPIClient struct {
	*CoderAPIClient
}

func newUpdateAPIClient() *updateAPIClient {
	return &updateAPIClient{CoderAPIClient: newCoderAPIClient()}
}

var _ governance.UpdateClient = (*updateAPIClient)(nil)

func (c *updateAPIClient) ListOutdatedWorkspaces(ctx context.Context, orgID string) ([]governance.TemplateUpdateInfo, error) {
	url := fmt.Sprintf("%s/api/v2/workspaces?organization=%s&outdated=true&limit=1000", c.baseURL, orgID)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("Coder-Session-Token", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var body struct {
		Workspaces []struct {
			ID                      string `json:"id"`
			Name                    string `json:"name"`
			OwnerID                 string `json:"owner_id"`
			TemplateActiveVersionID string `json:"template_active_version_id"`
			LatestBuild             struct {
				TemplateVersionID string    `json:"template_version_id"`
				UpdatedAt         time.Time `json:"updated_at"`
			} `json:"latest_build"`
		} `json:"workspaces"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}

	var out []governance.TemplateUpdateInfo
	for _, w := range body.Workspaces {
		if w.LatestBuild.TemplateVersionID == w.TemplateActiveVersionID {
			continue // already up to date
		}
		out = append(out, governance.TemplateUpdateInfo{
			WorkspaceID:      w.ID,
			WorkspaceName:    w.Name,
			OwnerID:          w.OwnerID,
			CurrentVersionID: w.LatestBuild.TemplateVersionID,
			LatestVersionID:  w.TemplateActiveVersionID,
			UpdatedAt:        w.LatestBuild.UpdatedAt,
		})
	}
	return out, nil
}

func (c *updateAPIClient) StartWorkspaceBuild(ctx context.Context, workspaceID string) error {
	body := `{"transition":"start","template_version_id":""}` // empty = latest
	url := fmt.Sprintf("%s/api/v2/workspaces/%s/builds", c.baseURL, workspaceID)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("Coder-Session-Token", c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

func (c *updateAPIClient) SendUpdateWarning(_ context.Context, workspaceID string, msg string) error {
	fmt.Fprintf(os.Stderr, "update-warning workspace %s: %s\n", workspaceID, msg)
	return nil
}
