package branding

import (
	"errors"
	"strings"
)

// SanitizeSVG strips script tags and event handler attributes from SVG content.
// Returns the sanitized SVG or an error if the content cannot be safely processed.
func SanitizeSVG(input string) (string, error) {
	lower := strings.ToLower(input)
	if strings.Contains(lower, "<script") {
		input = stripScriptTags(input)
	}
	if containsEventHandlers(strings.ToLower(input)) {
		return "", errors.New("forge branding: SVG contains event handler attributes (on*); rejecting for security")
	}
	return input, nil
}

func stripScriptTags(s string) string {
	result := s
	for {
		start := strings.Index(strings.ToLower(result), "<script")
		if start == -1 {
			break
		}
		end := strings.Index(strings.ToLower(result[start:]), "</script>")
		if end == -1 {
			result = result[:start]
			break
		}
		result = result[:start] + result[start+end+len("</script>"):]
	}
	return result
}

func containsEventHandlers(lower string) bool {
	handlers := []string{" onclick=", " onerror=", " onload=", " onmouseover=", " onfocus="}
	for _, h := range handlers {
		if strings.Contains(lower, h) {
			return true
		}
	}
	return false
}
