package shim

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// LiteLLMClient manages virtual keys via the LiteLLM admin API.
type LiteLLMClient struct {
	adminURL  string // e.g. http://forge-ai-gateway:4000
	masterKey string // LiteLLM master key
	http      *http.Client
}

// NewLiteLLMClient constructs a LiteLLMClient.
func NewLiteLLMClient(adminURL, masterKey string) *LiteLLMClient {
	return &LiteLLMClient{
		adminURL:  adminURL,
		masterKey: masterKey,
		http:      &http.Client{Timeout: 15 * time.Second},
	}
}

// VirtualKey holds a LiteLLM virtual key for a user.
type VirtualKey struct {
	Key    string  `json:"key"`
	UserID string  `json:"user_id"`
	Spend  float64 `json:"spend"`
}

// GetOrCreateKey retrieves or creates a virtual key for the given user.
// The key is tagged with the user ID and org for attribution.
func (c *LiteLLMClient) GetOrCreateKey(ctx context.Context, userID, username string) (*VirtualKey, error) {
	// First try to retrieve existing keys for this user.
	key, err := c.getKeyForUser(ctx, userID)
	if err == nil && key != nil {
		return key, nil
	}

	// Create a new key.
	return c.createKey(ctx, userID, username)
}

func (c *LiteLLMClient) getKeyForUser(ctx context.Context, userID string) (*VirtualKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/key/list?user_id=%s", c.adminURL, userID), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.masterKey)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list keys: status %d", resp.StatusCode)
	}

	var result struct {
		Keys []VirtualKey `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	if len(result.Keys) > 0 {
		k := result.Keys[0]
		return &k, nil
	}
	return nil, fmt.Errorf("no key found")
}

func (c *LiteLLMClient) createKey(ctx context.Context, userID, username string) (*VirtualKey, error) {
	body := map[string]any{
		"user_id":  userID,
		"metadata": map[string]string{"username": username, "source": "forge-shim"},
		"duration": "30d",
	}
	data, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.adminURL+"/key/generate", bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.masterKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("create key: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("create key: status %d", resp.StatusCode)
	}

	var key VirtualKey
	if err := json.NewDecoder(resp.Body).Decode(&key); err != nil {
		return nil, err
	}
	return &key, nil
}

// RevokeKey revokes a user's virtual key on deprovision.
func (c *LiteLLMClient) RevokeKey(ctx context.Context, keyValue string) error {
	body := map[string]any{"keys": []string{keyValue}}
	data, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.adminURL+"/key/delete", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.masterKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}
