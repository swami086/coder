package branding

import (
	"context"
	"errors"
	"fmt"
)

// AdminChecker verifies whether a user has org-admin privileges.
// Non-admins must receive 403 when attempting to modify a BrandingProfile.
// This delegates to the Coder RBAC system via the codersdk client.
type AdminChecker interface {
	IsOrgAdmin(ctx context.Context, userID, orgID string) (bool, error)
}

// ErrNotBrandingAdmin is returned when the user lacks org-admin privileges.
var ErrNotBrandingAdmin = errors.New("forge branding: user is not an org admin")

// CheckBrandingAdmin returns nil if the user is an org admin, or
// ErrNotBrandingAdmin if they are not.
func CheckBrandingAdmin(ctx context.Context, checker AdminChecker, userID, orgID string) error {
	ok, err := checker.IsOrgAdmin(ctx, userID, orgID)
	if err != nil {
		return fmt.Errorf("forge branding: admin check failed: %w", err)
	}
	if !ok {
		return ErrNotBrandingAdmin
	}
	return nil
}
