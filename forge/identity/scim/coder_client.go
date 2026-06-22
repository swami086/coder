package scim

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// CoderClient provisions and deprovisions Coder users.
type CoderClient interface {
	// CreateUser creates a new Coder user and returns their Coder ID.
	CreateUser(ctx context.Context, username, email string) (coderID string, err error)
	// SuspendUser suspends a Coder user by their Coder user ID.
	SuspendUser(ctx context.Context, coderID string) error
	// ActivateUser re-activates a suspended Coder user.
	ActivateUser(ctx context.Context, coderID string) error
	// GetUserByEmail looks up a Coder user by email. Returns "" if not found.
	GetUserByEmail(ctx context.Context, email string) (coderID string, err error)
}

// HTTPCoderClient implements CoderClient using the Coder REST API.
type HTTPCoderClient struct {
	baseURL string
	token   string
	http    *http.Client
}

// NewHTTPCoderClient constructs an HTTPCoderClient.
func NewHTTPCoderClient(baseURL, token string) *HTTPCoderClient {
	return &HTTPCoderClient{
		baseURL: baseURL,
		token:   token,
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

var _ CoderClient = (*HTTPCoderClient)(nil)

func (c *HTTPCoderClient) do(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Coder-Session-Token", c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.http.Do(req)
}

func (c *HTTPCoderClient) CreateUser(ctx context.Context, username, email string) (string, error) {
	body := map[string]any{
		"username":   username,
		"email":      email,
		"login_type": "oidc",
	}
	resp, err := c.do(ctx, http.MethodPost, "/api/v2/users", body)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("create user: status %d", resp.StatusCode)
	}
	var user struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return "", err
	}
	return user.ID, nil
}

func (c *HTTPCoderClient) SuspendUser(ctx context.Context, coderID string) error {
	body := map[string]any{"status": "suspended"}
	resp, err := c.do(ctx, http.MethodPut, "/api/v2/users/"+coderID+"/status/suspend", body)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

func (c *HTTPCoderClient) ActivateUser(ctx context.Context, coderID string) error {
	body := map[string]any{"status": "active"}
	resp, err := c.do(ctx, http.MethodPut, "/api/v2/users/"+coderID+"/status/activate", body)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

func (c *HTTPCoderClient) GetUserByEmail(ctx context.Context, email string) (string, error) {
	resp, err := c.do(ctx, http.MethodGet, "/api/v2/users?search="+email+"&limit=10", nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var body struct {
		Users []struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"users"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", err
	}
	for _, u := range body.Users {
		if u.Email == email {
			return u.ID, nil
		}
	}
	return "", nil
}
