package scim_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/forge/identity/scim"
)

// mockCoderClient is a test double for CoderClient.
type mockCoderClient struct {
	users     map[string]string // email -> coderID
	suspended map[string]bool
}

func newMockCoderClient() *mockCoderClient {
	return &mockCoderClient{
		users:     make(map[string]string),
		suspended: make(map[string]bool),
	}
}

func (m *mockCoderClient) CreateUser(_ context.Context, _, email string) (string, error) {
	id := "coder-" + email
	m.users[email] = id
	return id, nil
}

func (m *mockCoderClient) SuspendUser(_ context.Context, coderID string) error {
	m.suspended[coderID] = true
	return nil
}

func (m *mockCoderClient) ActivateUser(_ context.Context, coderID string) error {
	m.suspended[coderID] = false
	return nil
}

func (m *mockCoderClient) GetUserByEmail(_ context.Context, email string) (string, error) {
	return m.users[email], nil
}

func TestSCIMServer_CreateUser(t *testing.T) {
	t.Parallel()

	client := newMockCoderClient()
	srv := scim.NewServer(client, "test-token", slog.Make())

	body, _ := json.Marshal(scim.SCIMUser{
		Schemas:  []string{scim.SCIMSchemaUser},
		UserName: "alice",
		Active:   true,
		Emails:   []scim.SCIMEmail{{Value: "alice@example.com", Primary: true}},
	})

	req := httptest.NewRequest(http.MethodPost, "/scim/v2/Users", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/scim+json")
	rr := httptest.NewRecorder()

	srv.ServeHTTP(rr, req)

	require.Equal(t, http.StatusCreated, rr.Code)
	var resp scim.SCIMUser
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	require.Equal(t, "coder-alice@example.com", resp.ID)
}

func TestSCIMServer_DeleteUser_Suspends(t *testing.T) {
	t.Parallel()

	client := newMockCoderClient()
	client.users["bob@example.com"] = "coder-bob"
	srv := scim.NewServer(client, "test-token", slog.Make())

	req := httptest.NewRequest(http.MethodDelete, "/scim/v2/Users/coder-bob", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rr := httptest.NewRecorder()

	srv.ServeHTTP(rr, req)

	require.Equal(t, http.StatusNoContent, rr.Code)
	require.True(t, client.suspended["coder-bob"], "user should be suspended on SCIM delete")
}

func TestSCIMServer_PatchUser_Deactivate(t *testing.T) {
	t.Parallel()

	client := newMockCoderClient()
	client.users["carol@example.com"] = "coder-carol"
	srv := scim.NewServer(client, "", slog.Make()) // no auth token

	patch := scim.SCIMPatchOp{
		Schemas: []string{"urn:ietf:params:scim:api:messages:2.0:PatchOp"},
		Operations: []scim.SCIMOperation{
			{Op: "replace", Path: "active", Value: json.RawMessage("false")},
		},
	}
	body, _ := json.Marshal(patch)
	req := httptest.NewRequest(http.MethodPatch, "/scim/v2/Users/coder-carol", bytes.NewReader(body))
	rr := httptest.NewRecorder()

	srv.ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	require.True(t, client.suspended["coder-carol"], "user should be suspended after patch active=false")
}

func TestSCIMServer_AuthRequired(t *testing.T) {
	t.Parallel()

	client := newMockCoderClient()
	srv := scim.NewServer(client, "secret-token", slog.Make())

	req := httptest.NewRequest(http.MethodGet, "/scim/v2/Users", nil)
	// No Authorization header.
	rr := httptest.NewRecorder()

	srv.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestSCIMUser_PrimaryEmail(t *testing.T) {
	t.Parallel()
	u := scim.SCIMUser{
		Emails: []scim.SCIMEmail{
			{Value: "secondary@example.com", Primary: false},
			{Value: "primary@example.com", Primary: true},
		},
	}
	require.Equal(t, "primary@example.com", u.PrimaryEmail())
}
