package api

import (
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/coder/coder/v2/forge/branding"
)

// sanitizeLogoURL sanitizes data:image/svg+xml URIs to remove embedded scripts
// and event handlers. Non-SVG URLs are validated as http(s) and returned unchanged.
// Empty strings are returned unchanged.
func sanitizeLogoURL(logoURL string) (string, error) {
	if logoURL == "" {
		return "", nil
	}

	const svgDataPrefix = "data:image/svg+xml"
	if !strings.HasPrefix(logoURL, svgDataPrefix) {
		if strings.HasPrefix(logoURL, "http://") || strings.HasPrefix(logoURL, "https://") {
			return logoURL, nil
		}
		preview := logoURL
		if len(preview) > 30 {
			preview = preview[:30]
		}
		return "", fmt.Errorf("logo URL must be http(s) or data:image/svg+xml URI, got %q", preview)
	}

	// Extract SVG content from the data URI.
	// Formats: data:image/svg+xml;base64,<base64> or data:image/svg+xml,<url-encoded>
	rest := logoURL[len(svgDataPrefix):]
	var svgContent string

	switch {
	case strings.HasPrefix(rest, ";base64,"):
		b64 := rest[len(";base64,"):]
		decoded, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return "", fmt.Errorf("base64 decode: %w", err)
		}
		svgContent = string(decoded)
	case strings.HasPrefix(rest, ","):
		svgContent = rest[1:]
	default:
		return "", fmt.Errorf("unrecognized SVG data URI encoding")
	}

	sanitized, err := branding.SanitizeSVG(svgContent)
	if err != nil {
		return "", fmt.Errorf("SVG sanitization: %w", err)
	}

	return svgDataPrefix + ";base64," + base64.StdEncoding.EncodeToString([]byte(sanitized)), nil
}
