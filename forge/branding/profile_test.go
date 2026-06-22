package branding_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/forge/branding"
)

func TestBrandingProfile_Validate_Valid(t *testing.T) {
	t.Parallel()

	p := &branding.BrandingProfile{
		OrgID:   "org-1",
		AppName: "Forge",
		LogoURL: "https://cdn.example.com/logo.png",
	}
	require.NoError(t, p.Validate())
}

func TestBrandingProfile_Validate_EmptyOrgID(t *testing.T) {
	t.Parallel()

	p := &branding.BrandingProfile{AppName: "Forge"}
	err := p.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "OrgID")
}

func TestBrandingProfile_Validate_EmptyAppName(t *testing.T) {
	t.Parallel()

	p := &branding.BrandingProfile{OrgID: "org-1"}
	err := p.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "AppName")
}

func TestBrandingProfile_Validate_InvalidLogoURL(t *testing.T) {
	t.Parallel()

	p := &branding.BrandingProfile{
		OrgID:   "org-1",
		AppName: "Forge",
		LogoURL: "not-a-url",
	}
	require.Error(t, p.Validate())
}

func TestBrandingProfile_Validate_ScriptInURL(t *testing.T) {
	t.Parallel()

	p := &branding.BrandingProfile{
		OrgID:   "org-1",
		AppName: "Forge",
		LogoURL: "https://cdn.example.com/<script>alert(1)</script>.png",
	}
	err := p.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "script")
}

func TestBrandingProfile_Validate_ValidHTTPS(t *testing.T) {
	t.Parallel()

	p := &branding.BrandingProfile{
		OrgID:   "org-1",
		AppName: "Forge",
		LogoURL: "https://cdn.example.com/logo.svg",
	}
	require.NoError(t, p.Validate())
}

func TestBrandingProfile_Validate_NoLogoURL(t *testing.T) {
	t.Parallel()

	// Logo URL is optional.
	p := &branding.BrandingProfile{
		OrgID:   "org-1",
		AppName: "Forge",
	}
	require.NoError(t, p.Validate())
}
