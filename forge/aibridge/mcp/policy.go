// Package mcp provides the Forge deny-by-default MCP allow-list policy.
package mcp

import (
	"os"

	"gopkg.in/yaml.v3"
)

// Rule defines which tools on a named MCP server are permitted.
type Rule struct {
	// Server is the MCP server name (e.g. "coder", "filesystem").
	Server string `yaml:"server"`
	// Tools lists the permitted tool names. Use "*" to allow all tools on this server.
	Tools []string `yaml:"tools"`
}

// Policy is the parsed deny-by-default MCP allow-list.
type Policy struct {
	Rules []Rule `yaml:"rules"`
}

// LoadPolicy reads a YAML policy file from path. Returns an empty (deny-all)
// Policy when path is empty or the file does not exist.
func LoadPolicy(path string) (Policy, error) {
	if path == "" {
		return Policy{}, nil
	}
	data, err := os.ReadFile(path) //nolint:gosec // path is operator-supplied config
	if os.IsNotExist(err) {
		return Policy{}, nil
	}
	if err != nil {
		return Policy{}, err
	}
	var p Policy
	if err := yaml.Unmarshal(data, &p); err != nil {
		return Policy{}, err
	}
	return p, nil
}

// Allowed returns true when the given server+tool combination is explicitly
// permitted by the policy. Unknown servers are denied; unknown tools on a
// known server are denied unless the tool list contains "*".
func (p *Policy) Allowed(server, tool string) bool {
	for _, r := range p.Rules {
		if r.Server != server {
			continue
		}
		for _, t := range r.Tools {
			if t == "*" || t == tool {
				return true
			}
		}
		return false
	}
	return false
}

// MCPServerConfig is a minimal representation of an MCP server configuration
// entry returned by the Coder aibridged. Only Name is used for policy filtering.
type MCPServerConfig struct {
	Name string
	// URL and other fields are opaque to the policy layer.
	Opaque any
}

// FilterServers returns only those entries whose server name appears in the
// allow-list with at least one permitted tool. Servers absent from the policy
// are dropped (deny by default).
func (p *Policy) FilterServers(servers []MCPServerConfig) []MCPServerConfig {
	out := make([]MCPServerConfig, 0, len(servers))
	for _, s := range servers {
		for _, r := range p.Rules {
			if r.Server == s.Name && len(r.Tools) > 0 {
				out = append(out, s)
				break
			}
		}
	}
	return out
}
