package main

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// EgressPolicy defines the set of allowed destination hosts.
// A deny-by-default policy is applied: only listed hosts are permitted.
type EgressPolicy struct {
	// AllowedHosts is the list of permitted destination host patterns.
	// Supports exact hostnames (api.example.com) and wildcard prefixes (*.example.com).
	AllowedHosts []string `yaml:"allowed_hosts"`
	// AllowedPorts limits which ports are allowed for non-HTTPS traffic.
	// Default is [443, 80] if empty.
	AllowedPorts []int `yaml:"allowed_ports"`
}

// IsAllowed returns true if the given host matches any entry in the allow-list.
func (p *EgressPolicy) IsAllowed(host string) bool {
	for _, allowed := range p.AllowedHosts {
		if matchHost(allowed, host) {
			return true
		}
	}
	return false
}

// matchHost checks whether host matches pattern. Supports exact matches and
// wildcard prefix patterns of the form "*.example.com".
func matchHost(pattern, host string) bool {
	if pattern == host {
		return true
	}
	if len(pattern) > 2 && pattern[0] == '*' && pattern[1] == '.' {
		suffix := pattern[1:] // ".example.com"
		return len(host) > len(suffix) && host[len(host)-len(suffix):] == suffix
	}
	return false
}

// loadPolicy reads an EgressPolicy from the given YAML file.
// Returns an empty (deny-all) policy if path is empty or the file does not exist.
func loadPolicy(path string) (*EgressPolicy, error) {
	if path == "" {
		return &EgressPolicy{}, nil
	}
	data, err := os.ReadFile(path) //nolint:gosec
	if os.IsNotExist(err) {
		return &EgressPolicy{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read policy file: %w", err)
	}
	var p EgressPolicy
	if err := yaml.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("parse policy YAML: %w", err)
	}
	return &p, nil
}
