package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/coder/coder/v2/forge/governance"
)

// CoderAPIClient implements WorkspaceClient and QuotaClient using the
// Coder REST API. Configuration is read from environment variables:
//
//	CODER_URL   - base URL of the Coder deployment (e.g. https://coder.example.com)
//	CODER_TOKEN - API token with admin privileges
type CoderAPIClient struct {
	baseURL string
	token   string
	http    *http.Client
}

func newCoderAPIClient() *CoderAPIClient {
	return &CoderAPIClient{
		baseURL: mustEnv("CODER_URL"),
		token:   mustEnv("CODER_TOKEN"),
		http:    &http.Client{Timeout: 30 * time.Second},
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

// Ensure interfaces are satisfied.
var (
	_ governance.WorkspaceClient = (*CoderAPIClient)(nil)
	_ governance.QuotaClient     = (*CoderAPIClient)(nil)
)

// ListWorkspaces returns all workspaces for the given organization.
func (c *CoderAPIClient) ListWorkspaces(ctx context.Context, orgID string) ([]governance.WorkspaceInfo, error) {
	url := fmt.Sprintf("%s/api/v2/workspaces?organization=%s&limit=1000", c.baseURL, orgID)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("Coder-Session-Token", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list workspaces: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list workspaces: unexpected status %d", resp.StatusCode)
	}
	var body struct {
		Workspaces []struct {
			ID         string     `json:"id"`
			OwnerID    string     `json:"owner_id"`
			LastUsedAt time.Time  `json:"last_used_at"`
			DeletedAt  *time.Time `json:"deleted_at,omitempty"`
		} `json:"workspaces"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode workspaces: %w", err)
	}
	out := make([]governance.WorkspaceInfo, len(body.Workspaces))
	for i, w := range body.Workspaces {
		out[i] = governance.WorkspaceInfo{
			ID:         w.ID,
			OwnerID:    w.OwnerID,
			LastUsedAt: w.LastUsedAt,
			DeletedAt:  w.DeletedAt,
		}
	}
	return out, nil
}

// DeleteWorkspace issues a workspace delete request to the Coder API.
func (c *CoderAPIClient) DeleteWorkspace(ctx context.Context, workspaceID string) error {
	url := fmt.Sprintf("%s/api/v2/workspaces/%s", c.baseURL, workspaceID)
	req, _ := http.NewRequestWithContext(ctx, http.MethodDelete, url, nil)
	req.Header.Set("Coder-Session-Token", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("delete workspace %s: %w", workspaceID, err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("delete workspace %s: unexpected status %d", workspaceID, resp.StatusCode)
	}
	return nil
}

// SendWarning logs a warning to stderr. Coder does not currently expose a
// native workspace-warning API; replace with a notification call when available.
func (c *CoderAPIClient) SendWarning(_ context.Context, workspaceID string, msg string) error {
	fmt.Fprintf(os.Stderr, "warn workspace %s: %s\n", workspaceID, msg)
	return nil
}

// CountWorkspacesByUser returns the number of active workspaces owned by userID in orgID.
func (c *CoderAPIClient) CountWorkspacesByUser(ctx context.Context, userID, orgID string) (int, error) {
	url := fmt.Sprintf("%s/api/v2/workspaces?owner=%s&organization=%s&limit=1000", c.baseURL, userID, orgID)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("Coder-Session-Token", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("count workspaces: %w", err)
	}
	defer resp.Body.Close()
	var body struct {
		Count int `json:"count"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return 0, fmt.Errorf("decode count: %w", err)
	}
	return body.Count, nil
}
