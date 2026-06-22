// Package bridge reconciles Keycloak directory state into Coder.
package bridge

import (
	"context"

	"github.com/google/uuid"

	"github.com/coder/coder/v2/codersdk"
)

// KeycloakUser is a minimal representation of a Keycloak user.
type KeycloakUser struct {
	ID       string
	Username string
	Email    string
}

// KeycloakGroup is a minimal representation of a Keycloak group.
type KeycloakGroup struct {
	ID   string
	Name string
}

// KeycloakClient lists users and groups from Keycloak.
type KeycloakClient interface {
	ListUsers(ctx context.Context) ([]KeycloakUser, error)
	ListGroups(ctx context.Context) ([]KeycloakGroup, error)
}

// CoderClient performs the Coder operations required by the bridge.
type CoderClient interface {
	CreateUserWithOrgs(ctx context.Context, req codersdk.CreateUserRequestWithOrgs) (codersdk.User, error)
	Users(ctx context.Context, req codersdk.UsersRequest) (codersdk.GetUsersResponse, error)
	CreateGroup(ctx context.Context, orgID uuid.UUID, req codersdk.CreateGroupRequest) (codersdk.Group, error)
	Groups(ctx context.Context, args codersdk.GroupArguments) ([]codersdk.Group, error)
	UpdateTemplateACL(ctx context.Context, templateID uuid.UUID, req codersdk.UpdateTemplateACL) error
}

// Reconciler bridges Keycloak directory state into Coder. It is idempotent:
// users and groups that already exist in Coder are skipped.
type Reconciler struct {
	keycloak   KeycloakClient
	coder      CoderClient
	orgID      uuid.UUID
	templateID uuid.UUID
}

// NewReconciler creates a Reconciler.
func NewReconciler(kc KeycloakClient, cc CoderClient, orgID, templateID uuid.UUID) *Reconciler {
	return &Reconciler{
		keycloak:   kc,
		coder:      cc,
		orgID:      orgID,
		templateID: templateID,
	}
}

// Reconcile performs a single synchronisation pass.
func (r *Reconciler) Reconcile(ctx context.Context) error {
	if err := r.reconcileUsers(ctx); err != nil {
		return err
	}
	return r.reconcileGroups(ctx)
}

func (r *Reconciler) reconcileUsers(ctx context.Context) error {
	kcUsers, err := r.keycloak.ListUsers(ctx)
	if err != nil {
		return err
	}

	existing, err := r.coder.Users(ctx, codersdk.UsersRequest{})
	if err != nil {
		return err
	}

	existingByUsername := make(map[string]struct{}, len(existing.Users))
	for _, u := range existing.Users {
		existingByUsername[u.Username] = struct{}{}
	}

	for _, ku := range kcUsers {
		if _, ok := existingByUsername[ku.Username]; ok {
			continue
		}
		loginType := codersdk.LoginTypeOIDC
		_, err = r.coder.CreateUserWithOrgs(ctx, codersdk.CreateUserRequestWithOrgs{
			Email:           ku.Email,
			Username:        ku.Username,
			UserLoginType:   loginType,
			OrganizationIDs: []uuid.UUID{r.orgID},
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *Reconciler) reconcileGroups(ctx context.Context) error {
	kcGroups, err := r.keycloak.ListGroups(ctx)
	if err != nil {
		return err
	}

	existing, err := r.coder.Groups(ctx, codersdk.GroupArguments{Organization: r.orgID.String()})
	if err != nil {
		return err
	}

	existingByName := make(map[string]codersdk.Group, len(existing))
	for _, g := range existing {
		existingByName[g.Name] = g
	}

	aclGroups := make(map[string]codersdk.TemplateRole)

	for _, kg := range kcGroups {
		g, ok := existingByName[kg.Name]
		if !ok {
			g, err = r.coder.CreateGroup(ctx, r.orgID, codersdk.CreateGroupRequest{
				Name: kg.Name,
			})
			if err != nil {
				return err
			}
		}
		aclGroups[g.ID.String()] = codersdk.TemplateRoleUse
	}

	if len(aclGroups) == 0 {
		return nil
	}

	return r.coder.UpdateTemplateACL(ctx, r.templateID, codersdk.UpdateTemplateACL{
		GroupPerms: aclGroups,
	})
}
