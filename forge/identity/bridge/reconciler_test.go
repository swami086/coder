package bridge

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/codersdk"
)

// fakeKeycloak is an in-memory KeycloakClient for tests.
type fakeKeycloak struct {
	users  []KeycloakUser
	groups []KeycloakGroup
}

func (f *fakeKeycloak) ListUsers(_ context.Context) ([]KeycloakUser, error) {
	return f.users, nil
}

func (f *fakeKeycloak) ListGroups(_ context.Context) ([]KeycloakGroup, error) {
	return f.groups, nil
}

// fakeCoder is an in-memory CoderClient for tests.
type fakeCoder struct {
	users        []codersdk.User
	groups       []codersdk.Group
	aclUpdates   []codersdk.UpdateTemplateACL
	createErrors map[string]error
}

func newFakeCoder() *fakeCoder {
	return &fakeCoder{createErrors: make(map[string]error)}
}

func (f *fakeCoder) CreateUserWithOrgs(_ context.Context, req codersdk.CreateUserRequestWithOrgs) (codersdk.User, error) {
	if err, ok := f.createErrors["user"]; ok {
		return codersdk.User{}, err
	}
	u := codersdk.User{}
	u.Username = req.Username
	f.users = append(f.users, u)
	return u, nil
}

func (f *fakeCoder) Users(_ context.Context, _ codersdk.UsersRequest) (codersdk.GetUsersResponse, error) {
	return codersdk.GetUsersResponse{Users: f.users, Count: len(f.users)}, nil
}

func (f *fakeCoder) CreateGroup(_ context.Context, orgID uuid.UUID, req codersdk.CreateGroupRequest) (codersdk.Group, error) {
	if err, ok := f.createErrors["group"]; ok {
		return codersdk.Group{}, err
	}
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
	f.aclUpdates = append(f.aclUpdates, req)
	return nil
}

func TestReconciler_CreatesNewUsers(t *testing.T) {
	t.Parallel()

	kc := &fakeKeycloak{
		users: []KeycloakUser{
			{ID: "u1", Username: "alice", Email: "alice@example.com"},
		},
	}
	cc := newFakeCoder()
	rec := NewReconciler(kc, cc, uuid.New(), uuid.New())

	require.NoError(t, rec.Reconcile(context.Background()))

	require.Len(t, cc.users, 1)
	assert.Equal(t, "alice", cc.users[0].Username)
}

func TestReconciler_SkipsExistingUsers(t *testing.T) {
	t.Parallel()

	kc := &fakeKeycloak{
		users: []KeycloakUser{
			{ID: "u1", Username: "alice", Email: "alice@example.com"},
		},
	}
	cc := newFakeCoder()
	existing := codersdk.User{}
	existing.Username = "alice"
	cc.users = []codersdk.User{existing}

	rec := NewReconciler(kc, cc, uuid.New(), uuid.New())
	require.NoError(t, rec.Reconcile(context.Background()))

	// Still only 1 user, no duplicate created.
	assert.Len(t, cc.users, 1)
}

func TestReconciler_CreatesGroupsAndSetsACL(t *testing.T) {
	t.Parallel()

	kc := &fakeKeycloak{
		groups: []KeycloakGroup{
			{ID: "g1", Name: "devs"},
		},
	}
	cc := newFakeCoder()
	templateID := uuid.New()
	rec := NewReconciler(kc, cc, uuid.New(), templateID)

	require.NoError(t, rec.Reconcile(context.Background()))

	require.Len(t, cc.groups, 1)
	assert.Equal(t, "devs", cc.groups[0].Name)
	require.Len(t, cc.aclUpdates, 1)
}

func TestReconciler_SkipsExistingGroups(t *testing.T) {
	t.Parallel()

	orgID := uuid.New()
	kc := &fakeKeycloak{
		groups: []KeycloakGroup{
			{ID: "g1", Name: "devs"},
		},
	}
	cc := newFakeCoder()
	cc.groups = []codersdk.Group{
		{ID: uuid.New(), Name: "devs", OrganizationID: orgID},
	}

	rec := NewReconciler(kc, cc, orgID, uuid.New())
	require.NoError(t, rec.Reconcile(context.Background()))

	// No new group created.
	assert.Len(t, cc.groups, 1)
}
