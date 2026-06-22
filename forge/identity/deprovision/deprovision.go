// Package deprovision revokes a disabled user's Coder sessions and aibridge key.
package deprovision

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// CoderRevoker revokes all active sessions for a Coder user.
type CoderRevoker interface {
	RevokeUserSessions(ctx context.Context, userID uuid.UUID) error
}

// AibridgeKeyRevoker revokes the aibridge key for a user.
type AibridgeKeyRevoker interface {
	RevokeKey(ctx context.Context, userID uuid.UUID) error
}

// Deprovisioner revokes a disabled Keycloak user's Coder sessions and their
// aibridge key. Both are attempted even if one fails (multierror).
type Deprovisioner struct {
	coderClient CoderRevoker
	aibridgeKey AibridgeKeyRevoker
}

// New creates a Deprovisioner.
func New(coderClient CoderRevoker, aibridgeKey AibridgeKeyRevoker) *Deprovisioner {
	return &Deprovisioner{
		coderClient: coderClient,
		aibridgeKey: aibridgeKey,
	}
}

// Deprovision revokes the user's Coder sessions and aibridge key. Both
// revocations are attempted regardless of individual failures.
func (d *Deprovisioner) Deprovision(ctx context.Context, userID uuid.UUID) error {
	var errs []error
	if err := d.coderClient.RevokeUserSessions(ctx, userID); err != nil {
		errs = append(errs, err)
	}
	if err := d.aibridgeKey.RevokeKey(ctx, userID); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
