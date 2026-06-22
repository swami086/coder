// Package controller provides the Cilium NetworkPolicy reconciler for the
// Forge Agent Firewall. FORGE-202.
package controller

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"

	"github.com/coder/coder/v2/forge/boundary"
)

// PolicyConfig is the YAML format for the policy ConfigMap.
// Operators write this into a K8s ConfigMap; the reconciler reads it.
//
// Example:
//
//	org: platform
//	allowed_domains:
//	  - ai-gateway.forge.internal
//	  - pypi.org
//	allowed_cidrs:
//	  - 10.0.0.0/8
type PolicyConfig struct {
	Org            string   `yaml:"org"`
	AllowedDomains []string `yaml:"allowed_domains"`
	AllowedCIDRs   []string `yaml:"allowed_cidrs"`
}

// LoadPolicyConfig unmarshals YAML into a PolicyConfig.
func LoadPolicyConfig(data []byte) (*PolicyConfig, error) {
	var cfg PolicyConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse policy config: %w", err)
	}
	return &cfg, nil
}

// ToAgentEgressPolicy converts a PolicyConfig to the boundary library type.
func (c *PolicyConfig) ToAgentEgressPolicy() *boundary.AgentEgressPolicy {
	return &boundary.AgentEgressPolicy{
		Org:          c.Org,
		AllowDomains: c.AllowedDomains,
		AllowCIDRs:   c.AllowedCIDRs,
	}
}

// LoadPolicyFile reads a YAML policy file from disk.
func LoadPolicyFile(path string) (*PolicyConfig, error) {
	data, err := os.ReadFile(path) //nolint:gosec
	if err != nil {
		return nil, err
	}
	return LoadPolicyConfig(data)
}
