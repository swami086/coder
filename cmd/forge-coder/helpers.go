package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/forge/governance"
	"github.com/coder/coder/v2/forge/identity/bridge"
)

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		fmt.Fprintf(os.Stderr, "fatal: %s not set\n", key)
		os.Exit(1)
	}
	return v
}

func getEnvOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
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

func parseIntEnv(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n := def
	_, _ = fmt.Sscanf(v, "%d", &n)
	return n
}

func parseWarnAt() []time.Duration {
	v := os.Getenv("FORGE_WARN_AT")
	if v == "" {
		return []time.Duration{7 * 24 * time.Hour, 2 * 24 * time.Hour, 24 * time.Hour}
	}
	var out []time.Duration
	for _, s := range strings.Split(v, ",") {
		d, err := time.ParseDuration(strings.TrimSpace(s))
		if err != nil {
			continue
		}
		out = append(out, d)
	}
	return out
}

func noopLogger() slog.Logger {
	return slog.Make()
}

// governanceAPIClient implements governance.WorkspaceClient, governance.QuotaClient,
// and governance.UpdateClient using the Coder REST API.
type governanceAPIClient struct {
	baseURL string
	token   string
	http    *http.Client
}

func newGovernanceAPIClient() *governanceAPIClient {
	return &governanceAPIClient{
		baseURL: mustEnv("CODER_URL"),
		token:   mustEnv("CODER_TOKEN"),
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

var (
	_ governance.WorkspaceClient = (*governanceAPIClient)(nil)
	_ governance.QuotaClient     = (*governanceAPIClient)(nil)
	_ governance.UpdateClient    = (*governanceAPIClient)(nil)
)

// ListWorkspaces returns all workspaces for the given organization.
func (c *governanceAPIClient) ListWorkspaces(ctx context.Context, orgID string) ([]governance.WorkspaceInfo, error) {
	url := fmt.Sprintf("%s/api/v2/workspaces?organization=%s&limit=1000", c.baseURL, orgID)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("Coder-Session-Token", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var body struct {
		Workspaces []struct {
			ID         string     `json:"id"`
			OwnerID    string     `json:"owner_id"`
			LastUsedAt time.Time  `json:"last_used_at"`
			DeletedAt  *time.Time `json:"deleted_at,omitempty"`
		} `json:"workspaces"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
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

// DeleteWorkspace deletes the given workspace.
func (c *governanceAPIClient) DeleteWorkspace(ctx context.Context, id string) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodDelete, c.baseURL+"/api/v2/workspaces/"+id, nil)
	req.Header.Set("Coder-Session-Token", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// SendWarning logs a warning for the given workspace to stderr.
func (c *governanceAPIClient) SendWarning(_ context.Context, id string, msg string) error {
	fmt.Fprintf(os.Stderr, "warn workspace %s: %s\n", id, msg)
	return nil
}

// CountWorkspacesByUser returns the number of workspaces owned by the user in the org.
func (c *governanceAPIClient) CountWorkspacesByUser(ctx context.Context, userID, orgID string) (int, error) {
	url := fmt.Sprintf("%s/api/v2/workspaces?owner=%s&organization=%s&limit=1000", c.baseURL, userID, orgID)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("Coder-Session-Token", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	var body struct {
		Count int `json:"count"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return 0, err
	}
	return body.Count, nil
}

// ListOutdatedWorkspaces returns workspaces running a non-latest template version.
func (c *governanceAPIClient) ListOutdatedWorkspaces(ctx context.Context, orgID string) ([]governance.TemplateUpdateInfo, error) {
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
			continue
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

// StartWorkspaceBuild triggers a rebuild to the latest template version.
func (c *governanceAPIClient) StartWorkspaceBuild(ctx context.Context, workspaceID string) error {
	body := `{"transition":"start"}`
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v2/workspaces/"+workspaceID+"/builds", strings.NewReader(body))
	req.Header.Set("Coder-Session-Token", c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// SendUpdateWarning logs an update warning to stderr.
func (c *governanceAPIClient) SendUpdateWarning(_ context.Context, id string, msg string) error {
	fmt.Fprintf(os.Stderr, "update-warning workspace %s: %s\n", id, msg)
	return nil
}

// stopWorkspaceViaBuildsAPI issues a stop build for the given workspace.
func stopWorkspaceViaBuildsAPI(ctx context.Context, baseURL, token, workspaceID string) error {
	body := `{"transition":"stop"}`
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/v2/workspaces/"+workspaceID+"/builds", strings.NewReader(body))
	req.Header.Set("Coder-Session-Token", token)
	req.Header.Set("Content-Type", "application/json")
	c := &http.Client{Timeout: 30 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// keycloakBridgeClient implements bridge.KeycloakClient using the Keycloak Admin REST API.
type keycloakBridgeClient struct {
	baseURL string
	realm   string
	token   string
	http    *http.Client
}

func newKeycloakBridgeClient() *keycloakBridgeClient {
	return &keycloakBridgeClient{
		baseURL: mustEnv("KEYCLOAK_URL"),
		realm:   mustEnv("KEYCLOAK_REALM"),
		token:   mustEnv("KEYCLOAK_TOKEN"),
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

var _ bridge.KeycloakClient = (*keycloakBridgeClient)(nil)

// ListUsers returns all users from the Keycloak realm.
func (c *keycloakBridgeClient) ListUsers(ctx context.Context) ([]bridge.KeycloakUser, error) {
	url := fmt.Sprintf("%s/admin/realms/%s/users?max=1000", c.baseURL, c.realm)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var raw []struct {
		ID       string `json:"id"`
		Username string `json:"username"`
		Email    string `json:"email"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}
	out := make([]bridge.KeycloakUser, len(raw))
	for i, u := range raw {
		out[i] = bridge.KeycloakUser{ID: u.ID, Username: u.Username, Email: u.Email}
	}
	return out, nil
}

// ListGroups returns all groups from the Keycloak realm.
func (c *keycloakBridgeClient) ListGroups(ctx context.Context) ([]bridge.KeycloakGroup, error) {
	url := fmt.Sprintf("%s/admin/realms/%s/groups?max=1000", c.baseURL, c.realm)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var raw []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}
	out := make([]bridge.KeycloakGroup, len(raw))
	for i, g := range raw {
		out[i] = bridge.KeycloakGroup{ID: g.ID, Name: g.Name}
	}
	return out, nil
}

// runQuota is a minimal quota webhook stub. Full implementation is in cmd/forge-governance.
func runQuota(ctx context.Context) error {
	fmt.Fprintf(os.Stderr, "forge-coder governance quota: starting on %s\n",
		getEnvOrDefault("FORGE_QUOTA_ADDR", ":8090"))
	<-ctx.Done()
	return nil
}
