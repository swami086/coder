package main

import (
	"context"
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

func autostopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "autostop",
		Short: "Run the autostop-requirement enforcement loop",
		Long: `Checks whether workspaces should be stopped based on the autostop-
requirement policy. Logs a stop recommendation; actual stop is done via
the Coder API.

Environment variables:
  CODER_URL                Coder deployment base URL (required)
  CODER_TOKEN              Admin API token (required)
  FORGE_ORG_ID             Organization ID to govern (required)
  FORGE_QUIET_HOURS_START  Start of quiet hours (UTC hour 0-23, default 0)
  FORGE_QUIET_HOURS_END    End of quiet hours (UTC hour 0-23, default 6)
  FORGE_CHECK_INTERVAL     How often to check, e.g. 5m (default 5m)`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAutostop(cmd.Context())
		},
	}
}

func runAutostop(ctx context.Context) error {
	client := newCoderAPIClient()
	policy := governance.GovernancePolicy{
		OrgID:               mustEnv("FORGE_ORG_ID"),
		AutostopRequirement: true,
		QuietHoursStart:     parseIntEnv("FORGE_QUIET_HOURS_START", 0),
		QuietHoursEnd:       parseIntEnv("FORGE_QUIET_HOURS_END", 6),
	}

	ctrl := governance.NewAutostopController(policy)
	interval := parseDuration("FORGE_CHECK_INTERVAL", 5*time.Minute)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	fmt.Fprintf(os.Stderr, "forge-governance autostop: starting (interval=%s)\n", interval)

	for {
		select {
		case <-ctx.Done():
			fmt.Fprintln(os.Stderr, "forge-governance autostop: shutting down")
			return nil
		case <-ticker.C:
			if ctrl.ShouldStop() {
				workspaces, err := client.ListWorkspaces(ctx, policy.OrgID)
				if err != nil {
					fmt.Fprintf(os.Stderr, "autostop: list workspaces error: %v\n", err)
					continue
				}
				for _, ws := range workspaces {
					fmt.Fprintf(os.Stderr, "autostop: stopping workspace %s (outside quiet hours)\n", ws.ID)
					if err := stopWorkspace(ctx, client, ws.ID); err != nil {
						fmt.Fprintf(os.Stderr, "autostop: stop workspace %s error: %v\n", ws.ID, err)
					}
				}
			}
		}
	}
}

func stopWorkspace(ctx context.Context, client *CoderAPIClient, workspaceID string) error {
	url := fmt.Sprintf("%s/api/v2/workspaces/%s/builds", client.baseURL, workspaceID)
	body := `{"transition":"stop"}`
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("Coder-Session-Token", client.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.http.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return nil
}

func parseIntEnv(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n := 0
	fmt.Sscanf(v, "%d", &n)
	return n
}
