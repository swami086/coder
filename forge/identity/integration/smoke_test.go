//go:build integration

// Package integration_test contains end-to-end smoke tests for the S4 Identity & Access
// subsystem verifying PP-15/16/17/21 acceptance criteria.
package integration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/codersdk"
	"github.com/coder/coder/v2/forge/identity/bridge"
	"github.com/coder/coder/v2/forge/identity/deprovision"
)

// fakeKeycloak is a controllable KeycloakClient.
type fakeKeycloak struct {
	users  []bridge.KeycloakUser
	groups []bridge.KeycloakGroup
}

func (f *fakeKeycloak) ListUsers(_ context.Context) ([]bridge.KeycloakUser, error) {
	return f.users, nil
}

func (f *fakeKeycloak) ListGroups(_ context.Context) ([]bridge.KeycloakGroup, error) {
	return f.groups, nil
}

// fakeCoder is a controllable CoderClient.
type fakeCoder struct {
	users  []codersdk.User
	groups []codersdk.Group

	createUserCalled  int
	createGroupCalled int
	updateACLCalled   int

	aclGroupPerms map[string]codersdk.TemplateRole
}

func (f *fakeCoder) CreateUserWithOrgs(_ context.Context, req codersdk.CreateUserRequestWithOrgs) (codersdk.User, error) {
	f.createUserCalled++
	u := codersdk.User{ReducedUser: codersdk.ReducedUser{MinimalUser: codersdk.MinimalUser{
		ID:       uuid.New(),
		Username: req.Username,
	}}}
	f.users = append(f.users, u)
	return u, nil
}

func (f *fakeCoder) Users(_ context.Context, _ codersdk.UsersRequest) (codersdk.GetUsersResponse, error) {
	return codersdk.GetUsersResponse{Users: f.users}, nil
}

func (f *fakeCoder) CreateGroup(_ context.Context, orgID uuid.UUID, req codersdk.CreateGroupRequest) (codersdk.Group, error) {
	f.createGroupCalled++
	g := codersdk.Group{
		ID:             uuid.New(),
		Name:           req.Name,
		OrganizationID: orgID,
	}
	f.groups = append(f.groups, g)
	return g, nil
}

func (f *fakeCoder) Groups(_ context.Context, _ codersdk.GroupArguments) ([]codersdk.Group, error) {
	return f.groups, nil
}

func (f *fakeCoder) UpdateTemplateACL(_ context.Context, _ uuid.UUID, req codersdk.UpdateTemplateACL) error {
	f.updateACLCalled++
	f.aclGroupPerms = req.GroupPerms
	return nil
}

// TestBridge_ProvisionNewUser verifies PP-16:
// a new Keycloak user is provisioned into Coder on reconcile.
func TestBridge_ProvisionNewUser(t *testing.T) {
	t.Parallel()

	kc := &fakeKeycloak{
		users: []bridge.KeycloakUser{{ID: "kc-1", Username: "alice", Email: "alice@example.com"}},
	}
	cc := &fakeCoder{}
	orgID := uuid.New()
	templateID := uuid.New()

	r := bridge.NewReconciler(kc, cc, orgID, templateID)
	err := r.Reconcile(context.Background())
	require.NoError(t, err)

	// PP-16: bridge provisions new KC user into Coder.
	require.Equal(t, 1, cc.createUserCalled, "CreateUserWithOrgs must be called once for the new user")
	require.Len(t, cc.users, 1)
	assert.Equal(t, "alice", cc.users[0].Username)
}

// TestBridge_Idempotent verifies PP-16:
// reconciling a user that already exists in Coder does not re-create them.
func TestBridge_Idempotent(t *testing.T) {
	t.Parallel()

	kc := &fakeKeycloak{
		users: []bridge.KeycloakUser{{ID: "kc-1", Username: "alice", Email: "alice@example.com"}},
	}
	cc := &fakeCoder{
		// alice already exists in Coder.
		users: []codersdk.User{{ReducedUser: codersdk.ReducedUser{MinimalUser: codersdk.MinimalUser{Username: "alice"}}}},
	}
	orgID := uuid.New()
	templateID := uuid.New()

	r := bridge.NewReconciler(kc, cc, orgID, templateID)
	for i := 0; i < 2; i++ {
		err := r.Reconcile(context.Background())
		require.NoError(t, err)
	}

	// PP-16: idempotent; CreateUserWithOrgs must not be called for existing users.
	assert.Equal(t, 0, cc.createUserCalled, "CreateUserWithOrgs must not be called for an existing user")
}

// TestBridge_GroupACLWired verifies PP-16:
// reconciled Keycloak groups are assigned template ACL in Coder.
func TestBridge_GroupACLWired(t *testing.T) {
	t.Parallel()

	kc := &fakeKeycloak{
		groups: []bridge.KeycloakGroup{{ID: "kg-1", Name: "devs"}},
	}
	cc := &fakeCoder{}
	orgID := uuid.New()
	templateID := uuid.New()

	r := bridge.NewReconciler(kc, cc, orgID, templateID)
	err := r.Reconcile(context.Background())
	require.NoError(t, err)

	// PP-16: group was created in Coder.
	require.Equal(t, 1, cc.createGroupCalled, "CreateGroup must be called once")

	// PP-16: group template ACL was updated.
	require.Equal(t, 1, cc.updateACLCalled, "UpdateTemplateACL must be called")
	require.Len(t, cc.aclGroupPerms, 1)
}

// TestDeprovision_RevokesSessionAndAibridgeKey verifies PP-15/21:
// deprovisioning a user calls both the Coder session revoker and aibridge key revoker.
func TestDeprovision_RevokesSessionAndAibridgeKey(t *testing.T) {
	t.Parallel()

	coderRevoked := false
	aibridgeRevoked := false

	coderRevoker := &fakeSessions{fn: func(_ uuid.UUID) error { coderRevoked = true; return nil }}
	keyRevoker := &fakeAibridge{fn: func(_ uuid.UUID) error { aibridgeRevoked = true; return nil }}

	d := deprovision.New(coderRevoker, keyRevoker)
	err := d.Deprovision(context.Background(), uuid.New())
	require.NoError(t, err)

	// PP-15/21: disabling user revokes sessions + aibridge key.
	assert.True(t, coderRevoked, "Coder sessions must be revoked on deprovision")
	assert.True(t, aibridgeRevoked, "aibridge key must be revoked on deprovision")
}

// TestDeprovision_BothCalledEvenIfFirstFails verifies that both revocations are
// attempted even if the first one fails.
func TestDeprovision_BothCalledEvenIfFirstFails(t *testing.T) {
	t.Parallel()

	aibridgeRevoked := false
	coderRevoker := &fakeSessions{fn: func(_ uuid.UUID) error { return errors.New("coder: rpc timeout") }}
	keyRevoker := &fakeAibridge{fn: func(_ uuid.UUID) error { aibridgeRevoked = true; return nil }}

	d := deprovision.New(coderRevoker, keyRevoker)
	err := d.Deprovision(context.Background(), uuid.New())

	require.Error(t, err, "error from Coder revoker must be surfaced")
	assert.True(t, aibridgeRevoked, "aibridge key must still be revoked even if Coder revoker fails")
}

type fakeSessions struct{ fn func(uuid.UUID) error }

func (f *fakeSessions) RevokeUserSessions(_ context.Context, id uuid.UUID) error { return f.fn(id) }

type fakeAibridge struct{ fn func(uuid.UUID) error }

func (f *fakeAibridge) RevokeKey(_ context.Context, id uuid.UUID) error { return f.fn(id) }
