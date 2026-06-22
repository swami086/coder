package branding_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/forge/branding"
)

func TestSanitizeSVG_Clean(t *testing.T) {
	t.Parallel()

	input := `<svg xmlns="http://www.w3.org/2000/svg"><circle r="10"/></svg>`
	out, err := branding.SanitizeSVG(input)
	require.NoError(t, err)
	assert.Equal(t, input, out)
}

func TestSanitizeSVG_ScriptTagStripped(t *testing.T) {
	t.Parallel()

	input := `<svg><script>alert(1)</script><circle r="10"/></svg>`
	out, err := branding.SanitizeSVG(input)
	require.NoError(t, err)
	assert.NotContains(t, out, "<script")
	assert.NotContains(t, out, "alert(1)")
	assert.Contains(t, out, "<circle", "non-script elements must be preserved")
}

func TestSanitizeSVG_OnClickRejected(t *testing.T) {
	t.Parallel()

	input := `<svg><rect onclick="alert(1)"/></svg>`
	_, err := branding.SanitizeSVG(input)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "event handler")
}

func TestSanitizeSVG_OnErrorRejected(t *testing.T) {
	t.Parallel()

	input := `<svg><image onerror="steal(document.cookie)"/></svg>`
	_, err := branding.SanitizeSVG(input)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "event handler")
}
