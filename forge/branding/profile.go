// Package branding provides per-org white-label customization.
package branding

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// BrandingProfile defines per-org appearance overrides applied via the
// Coder codersdk appearance API.
type BrandingProfile struct {
	// OrgID is the Coder organization this profile applies to.
	OrgID string
	// LogoURL is the URL to the organization logo (PNG/SVG). Must be reachable.
	LogoURL string
	// AppName is the branded application name shown in the UI.
	AppName string
	// ServiceBanner is the optional banner text shown at the top of the UI.
	ServiceBanner string
	// ThemeTokens are optional CSS variable overrides (key => value).
	ThemeTokens map[string]string
}

// Validate returns an error if the profile contains invalid values.
// Rules:
//   - OrgID must be non-empty
//   - LogoURL must be a valid absolute URL if set
//   - LogoURL must not contain a script tag (basic XSS guard)
//   - AppName must be non-empty
func (p *BrandingProfile) Validate() error {
	if p.OrgID == "" {
		return errors.New("forge branding: OrgID is required")
	}
	if p.AppName == "" {
		return errors.New("forge branding: AppName is required")
	}
	if p.LogoURL != "" {
		if err := validateAssetURL(p.LogoURL); err != nil {
			return err
		}
	}
	return nil
}

func validateAssetURL(rawURL string) error {
	// SVG data URIs are allowed; the API handler sanitizes them before storage.
	if strings.HasPrefix(rawURL, "data:image/svg+xml") {
		if strings.Contains(strings.ToLower(rawURL), "<script") {
			return errors.New("forge branding: logo URL contains script tag")
		}
		return nil
	}
	u, err := url.ParseRequestURI(rawURL)
	if err != nil {
		return fmt.Errorf("forge branding: invalid logo URL %q: %w", rawURL, err)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return fmt.Errorf("forge branding: logo URL must use http(s), got %q", u.Scheme)
	}
	// Basic script injection guard on URL path/query.
	if strings.Contains(strings.ToLower(rawURL), "<script") {
		return errors.New("forge branding: logo URL contains script tag")
	}
	return nil
}
