package main

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"github.com/coder/coder/v2/codersdk"
)

// coderStore reconciles ForgeRole specs against a live Coder deployment
// using the Coder REST API.
type coderStore struct {
	client *codersdk.Client
	orgID  uuid.UUID
}

func newCoderStore() *coderStore {
	rawURL := mustEnv("CODER_URL")
	u, err := url.Parse(rawURL)
	if err != nil {
		fmt.Printf("fatal: CODER_URL is not a valid URL: %v\n", err)
		panic(err)
	}
	orgID, err := uuid.Parse(mustEnv("FORGE_ORG_ID"))
	if err != nil {
		fmt.Printf("fatal: FORGE_ORG_ID is not a valid UUID: %v\n", err)
		panic(err)
	}
	return &coderStore{
		client: codersdk.New(u, codersdk.WithSessionToken(mustEnv("CODER_TOKEN"))),
		orgID:  orgID,
	}
}

// reconcile upserts roles present in desired and deletes roles that are absent.
func (s *coderStore) reconcile(ctx context.Context, desired []ForgeRole) error {
	existing, err := s.client.ListOrganizationRoles(ctx, s.orgID)
	if err != nil {
		return fmt.Errorf("list roles: %w", err)
	}

	existingByName := make(map[string]codersdk.AssignableRoles, len(existing))
	for _, r := range existing {
		// Skip built-in roles; only manage custom (non-built-in) roles.
		if !r.BuiltIn {
			existingByName[r.Name] = r
		}
	}

	desiredNames := make(map[string]struct{}, len(desired))
	for _, spec := range desired {
		desiredNames[spec.Name] = struct{}{}
		role := specToRole(spec, s.orgID.String())

		if _, exists := existingByName[spec.Name]; exists {
			if _, err := s.client.UpdateOrganizationRole(ctx, role); err != nil {
				return fmt.Errorf("update role %q: %w", spec.Name, err)
			}
		} else {
			if _, err := s.client.CreateOrganizationRole(ctx, role); err != nil {
				return fmt.Errorf("create role %q: %w", spec.Name, err)
			}
		}
	}

	// Delete custom roles no longer present in the desired set.
	for name := range existingByName {
		if _, keep := desiredNames[name]; !keep {
			if err := s.client.DeleteOrganizationRole(ctx, s.orgID, name); err != nil {
				return fmt.Errorf("delete role %q: %w", name, err)
			}
		}
	}

	return nil
}

// specToRole converts a ForgeRole YAML spec into a codersdk.Role for the API.
// Permissions are parsed from "resource_type:action" strings and placed in
// OrganizationPermissions (the default for org-scoped roles).
func specToRole(spec ForgeRole, orgID string) codersdk.Role {
	perms := make([]codersdk.Permission, 0, len(spec.Permissions))
	for _, p := range spec.Permissions {
		negate := false
		if strings.HasPrefix(p, "!") {
			negate = true
			p = p[1:]
		}
		parts := strings.SplitN(p, ":", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			continue
		}
		perms = append(perms, codersdk.Permission{
			Negate:       negate,
			ResourceType: codersdk.RBACResource(parts[0]),
			Action:       codersdk.RBACAction(parts[1]),
		})
	}
	return codersdk.Role{
		Name:                    spec.Name,
		DisplayName:             spec.DisplayName,
		OrganizationID:          orgID,
		OrganizationPermissions: perms,
	}
}
