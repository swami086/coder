package mcp_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/forge/aibridge/mcp"
)

const testPolicy = `
rules:
  - server: coder
    tools:
      - list_workspaces
      - start_workspace
  - server: filesystem
    tools:
      - "*"
`

func writePolicy(t *testing.T, content string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "mcp-policy.yaml")
	require.NoError(t, os.WriteFile(f, []byte(content), 0o600))
	return f
}

func TestLoadPolicy_EmptyPath(t *testing.T) {
	t.Parallel()
	p, err := mcp.LoadPolicy("")
	require.NoError(t, err)
	require.Empty(t, p.Rules, "empty path returns deny-all policy")
}

func TestAllowed_ExplicitTool(t *testing.T) {
	t.Parallel()
	p, err := mcp.LoadPolicy(writePolicy(t, testPolicy))
	require.NoError(t, err)
	require.True(t, p.Allowed("coder", "list_workspaces"))
	require.True(t, p.Allowed("coder", "start_workspace"))
	require.False(t, p.Allowed("coder", "delete_workspace"), "unlisted tool denied")
}

func TestAllowed_WildcardTool(t *testing.T) {
	t.Parallel()
	p, err := mcp.LoadPolicy(writePolicy(t, testPolicy))
	require.NoError(t, err)
	require.True(t, p.Allowed("filesystem", "read_file"), "wildcard allows any tool")
	require.True(t, p.Allowed("filesystem", "write_file"))
}

func TestAllowed_UnknownServer(t *testing.T) {
	t.Parallel()
	p, err := mcp.LoadPolicy(writePolicy(t, testPolicy))
	require.NoError(t, err)
	require.False(t, p.Allowed("unknown", "some_tool"), "unknown server denied")
}

func TestFilterServers(t *testing.T) {
	t.Parallel()
	p, err := mcp.LoadPolicy(writePolicy(t, testPolicy))
	require.NoError(t, err)

	servers := []mcp.MCPServerConfig{
		{Name: "coder"},
		{Name: "filesystem"},
		{Name: "github"}, // not in policy
	}
	filtered := p.FilterServers(servers)
	require.Len(t, filtered, 2)
	names := []string{filtered[0].Name, filtered[1].Name}
	require.ElementsMatch(t, []string{"coder", "filesystem"}, names)
}

func TestFilterServers_EmptyPolicy_DenyAll(t *testing.T) {
	t.Parallel()
	p := mcp.Policy{}
	servers := []mcp.MCPServerConfig{{Name: "coder"}, {Name: "fs"}}
	require.Empty(t, p.FilterServers(servers), "empty policy denies all servers")
}
