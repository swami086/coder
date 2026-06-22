// Package shim provides the Forge AI Gateway auth/provenance shim.
// It validates Coder sessions and mints LiteLLM virtual keys.
package shim

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// CoderUserInfo holds the user identity resolved from a Coder session token.
type CoderUserInfo struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Email    string `json:"email"`
	OrgID    string `json:"organization_ids,omitempty"`
}

// CoderClient validates Coder session tokens.
type CoderClient struct {
	baseURL string
	http    *http.Client
}

// NewCoderClient constructs a CoderClient for the given Coder deployment.
func NewCoderClient(baseURL string) *CoderClient {
	return &CoderClient{
		baseURL: baseURL,
		http:    &http.Client{Timeout: 10 * time.Second},
	}
}

// ValidateSession calls GET /api/v2/users/me with the given session token.
// Returns the user info on success, error on invalid/expired token.
func (c *CoderClient) ValidateSession(ctx context.Context, sessionToken string) (*CoderUserInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/v2/users/me", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Coder-Session-Token", sessionToken)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("coder session validate: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("invalid or expired session token")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("coder API returned %d", resp.StatusCode)
	}

	var user CoderUserInfo
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return nil, fmt.Errorf("decode user info: %w", err)
	}
	return &user, nil
}
