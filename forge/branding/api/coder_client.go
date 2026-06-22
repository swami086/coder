package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/coder/coder/v2/forge/branding"
)

// CoderBrandingClient applies BrandingProfiles to Coder and checks admin RBAC.
type CoderBrandingClient interface {
	// ApplyProfile pushes the BrandingProfile to Coder's appearance API.
	ApplyProfile(ctx context.Context, p *branding.BrandingProfile) error
	// IsOrgAdmin checks whether the given userID is an org admin for orgID.
	IsOrgAdmin(ctx context.Context, userID, orgID string) (bool, error)
}

// HTTPCoderBrandingClient implements CoderBrandingClient using the Coder REST API.
type HTTPCoderBrandingClient struct {
	baseURL string
	token   string
	http    *http.Client
}

// NewHTTPCoderBrandingClient constructs an HTTPCoderBrandingClient.
func NewHTTPCoderBrandingClient(baseURL, token string) *HTTPCoderBrandingClient {
	return &HTTPCoderBrandingClient{
		baseURL: baseURL,
		token:   token,
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

var (
	_ CoderBrandingClient   = (*HTTPCoderBrandingClient)(nil)
	_ branding.AdminChecker = (*HTTPCoderBrandingClient)(nil)
)

func (c *HTTPCoderBrandingClient) do(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return nil, fmt.Errorf("encode request body: %w", err)
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, &buf)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Coder-Session-Token", c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.http.Do(req)
}

// ApplyProfile pushes the appearance settings to Coder via PUT /api/v2/appearance.
func (c *HTTPCoderBrandingClient) ApplyProfile(ctx context.Context, p *branding.BrandingProfile) error {
	body := map[string]any{
		"application_name": p.AppName,
		"logo_url":         p.LogoURL,
		"service_banner": map[string]any{
			"enabled": p.ServiceBanner != "",
			"message": p.ServiceBanner,
		},
	}
	resp, err := c.do(ctx, http.MethodPut, "/api/v2/appearance", body)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("apply branding: status %d", resp.StatusCode)
	}
	return nil
}

// IsOrgAdmin checks whether the user is an org admin via the Coder API.
func (c *HTTPCoderBrandingClient) IsOrgAdmin(ctx context.Context, userID, orgID string) (bool, error) {
	resp, err := c.do(ctx, http.MethodGet, "/api/v2/organizations/"+orgID+"/members/"+userID+"/roles", nil)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
		return false, nil
	}
	var roles []struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&roles); err != nil {
		return false, err
	}
	for _, r := range roles {
		if r.Name == "organization-admin" || r.Name == "owner" {
			return true, nil
		}
	}
	return false, nil
}
