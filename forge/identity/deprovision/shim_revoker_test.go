package deprovision_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/forge/identity/deprovision"
)

func TestShimKeyRevoker_NoKeys(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/key/list" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"keys":[]}`))
			return
		}
		t.Errorf("unexpected path: %s", r.URL.Path)
	}))
	defer srv.Close()

	revoker := deprovision.NewShimKeyRevoker(srv.URL, "master-key")
	err := revoker.RevokeKey(context.Background(), uuid.New())
	require.NoError(t, err)
}

func TestShimKeyRevoker_RevokesKeys(t *testing.T) {
	t.Parallel()

	var deletedKeys []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/key/list":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"keys":[{"key":"sk-abc"},{"key":"sk-def"}]}`))
		case "/key/delete":
			var body struct {
				Keys []string `json:"keys"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			deletedKeys = body.Keys
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	revoker := deprovision.NewShimKeyRevoker(srv.URL, "master-key")
	err := revoker.RevokeKey(context.Background(), uuid.New())
	require.NoError(t, err)
	require.Len(t, deletedKeys, 2)
	require.Contains(t, deletedKeys, "sk-abc")
}

func TestShimKeyRevoker_InterfaceSatisfied(t *testing.T) {
	t.Parallel()
	// Compile-time check via interface assertion in shim_revoker.go (var _ AibridgeKeyRevoker = ...)
	// This test just documents the expectation.
	revoker := deprovision.NewShimKeyRevoker("http://localhost", "key")
	require.NotNil(t, revoker)
}
