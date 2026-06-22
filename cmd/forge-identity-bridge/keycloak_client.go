package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/coder/coder/v2/forge/identity/bridge"
)

// keycloakClient implements bridge.KeycloakClient via the Keycloak Admin REST API.
type keycloakClient struct {
	baseURL string
	realm   string
	token   string
	http    *http.Client
}

func newKeycloakClient() *keycloakClient {
	return &keycloakClient{
		baseURL: mustEnv("KEYCLOAK_URL"),
		realm:   mustEnv("KEYCLOAK_REALM"),
		token:   mustEnv("KEYCLOAK_TOKEN"),
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

var _ bridge.KeycloakClient = (*keycloakClient)(nil)

func (c *keycloakClient) ListUsers(ctx context.Context) ([]bridge.KeycloakUser, error) {
	url := fmt.Sprintf("%s/admin/realms/%s/users?max=1000", c.baseURL, c.realm)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("keycloak list users: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("keycloak list users: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("keycloak list users: status %d", resp.StatusCode)
	}

	var raw []struct {
		ID       string `json:"id"`
		Username string `json:"username"`
		Email    string `json:"email"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("keycloak decode users: %w", err)
	}

	out := make([]bridge.KeycloakUser, len(raw))
	for i, u := range raw {
		out[i] = bridge.KeycloakUser{ID: u.ID, Username: u.Username, Email: u.Email}
	}
	return out, nil
}

func (c *keycloakClient) ListGroups(ctx context.Context) ([]bridge.KeycloakGroup, error) {
	url := fmt.Sprintf("%s/admin/realms/%s/groups?max=1000", c.baseURL, c.realm)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("keycloak list groups: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("keycloak list groups: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("keycloak list groups: status %d", resp.StatusCode)
	}

	var raw []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("keycloak decode groups: %w", err)
	}

	out := make([]bridge.KeycloakGroup, len(raw))
	for i, g := range raw {
		out[i] = bridge.KeycloakGroup{ID: g.ID, Name: g.Name}
	}
	return out, nil
}
