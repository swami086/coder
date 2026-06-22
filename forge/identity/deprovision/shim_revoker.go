// Package deprovision revokes a disabled user's Coder sessions and aibridge key.
package deprovision

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
)

// ShimKeyRevoker implements AibridgeKeyRevoker by calling the forge-aibridge-shim
// LiteLLM admin API to revoke the user's virtual key on deprovision.
type ShimKeyRevoker struct {
	adminURL  string // e.g. http://forge-ai-gateway:4000
	masterKey string
	http      *http.Client
}

// NewShimKeyRevoker creates a ShimKeyRevoker.
func NewShimKeyRevoker(adminURL, masterKey string) *ShimKeyRevoker {
	return &ShimKeyRevoker{
		adminURL:  adminURL,
		masterKey: masterKey,
		http:      &http.Client{Timeout: 15 * time.Second},
	}
}

var _ AibridgeKeyRevoker = (*ShimKeyRevoker)(nil)

// RevokeKey finds all virtual keys for the given Coder userID and revokes them.
// The LiteLLM admin API is called via GET /key/list?user_id=<id> then POST /key/delete.
func (r *ShimKeyRevoker) RevokeKey(ctx context.Context, userID uuid.UUID) error {
	// Step 1: list all keys for this user.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/key/list?user_id=%s", r.adminURL, userID.String()), nil)
	if err != nil {
		return fmt.Errorf("shim revoker: build list request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+r.masterKey)

	resp, err := r.http.Do(req)
	if err != nil {
		return fmt.Errorf("shim revoker: list keys: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		// No keys for this user — nothing to revoke.
		return nil
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("shim revoker: list keys returned %d", resp.StatusCode)
	}

	var result struct {
		Keys []struct {
			Key string `json:"key"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("shim revoker: decode keys: %w", err)
	}

	if len(result.Keys) == 0 {
		return nil
	}

	// Step 2: revoke all found keys.
	keyValues := make([]string, len(result.Keys))
	for i, k := range result.Keys {
		keyValues[i] = k.Key
	}

	body, _ := json.Marshal(map[string]any{"keys": keyValues})
	delReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		r.adminURL+"/key/delete", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("shim revoker: build delete request: %w", err)
	}
	delReq.Header.Set("Authorization", "Bearer "+r.masterKey)
	delReq.Header.Set("Content-Type", "application/json")

	delResp, err := r.http.Do(delReq)
	if err != nil {
		return fmt.Errorf("shim revoker: delete keys: %w", err)
	}
	delResp.Body.Close()

	if delResp.StatusCode != http.StatusOK {
		return fmt.Errorf("shim revoker: delete returned %d", delResp.StatusCode)
	}
	return nil
}
