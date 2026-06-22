package branding_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/forge/branding"
)

// fakeChecker is a controllable AdminChecker.
type fakeChecker struct {
	admin bool
	err   error
}

func (f *fakeChecker) IsOrgAdmin(_ context.Context, _, _ string) (bool, error) {
	return f.admin, f.err
}

func TestCheckBrandingAdmin_Admin(t *testing.T) {
	t.Parallel()

	checker := &fakeChecker{admin: true}
	err := branding.CheckBrandingAdmin(context.Background(), checker, "user-1", "org-1")
	require.NoError(t, err)
}

func TestCheckBrandingAdmin_NonAdmin(t *testing.T) {
	t.Parallel()

	checker := &fakeChecker{admin: false}
	err := branding.CheckBrandingAdmin(context.Background(), checker, "user-1", "org-1")
	require.Error(t, err)
	assert.ErrorIs(t, err, branding.ErrNotBrandingAdmin)
}

func TestCheckBrandingAdmin_CheckerError(t *testing.T) {
	t.Parallel()

	checker := &fakeChecker{err: errors.New("iam: connection refused")}
	err := branding.CheckBrandingAdmin(context.Background(), checker, "user-1", "org-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "connection refused")
}
