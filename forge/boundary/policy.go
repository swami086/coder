// Package boundary provides Forge Agent Firewall parity components.
package boundary

import (
	"fmt"
	"net"
	"sort"
	"strings"
)

// AgentEgressPolicy describes the egress allow-list for one organization's
// workspace agents. The policy is deny-by-default: traffic is blocked unless
// the destination matches an entry in AllowDomains or AllowCIDRs.
type AgentEgressPolicy struct {
	// Org is the Coder organization name this policy applies to.
	Org string
	// AllowDomains is the list of allowed FQDNs (e.g. "api.openai.com").
	AllowDomains []string
	// AllowCIDRs is the list of allowed CIDR ranges (e.g. "10.0.0.0/8").
	AllowCIDRs []string
}

// RenderBoundaryAllowlist returns the allow-list in boundary's flat
// line-per-entry format (used by the coder/boundary nsjail binary as its
// allow-list config file).
//
// The output is sorted and deduplicated. An empty policy produces a header-only
// file that effectively denies all egress.
func (p *AgentEgressPolicy) RenderBoundaryAllowlist() string {
	var sb strings.Builder
	sb.WriteString("# Forge boundary allow-list — deny-by-default\n")
	sb.WriteString(fmt.Sprintf("# org: %s\n", p.Org))

	seen := make(map[string]struct{})
	entries := make([]string, 0, len(p.AllowDomains)+len(p.AllowCIDRs))

	for _, d := range p.AllowDomains {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		if _, ok := seen[d]; ok {
			continue
		}
		seen[d] = struct{}{}
		entries = append(entries, d)
	}

	for _, cidr := range p.AllowCIDRs {
		cidr = strings.TrimSpace(cidr)
		if cidr == "" {
			continue
		}
		if _, ok := seen[cidr]; ok {
			continue
		}
		seen[cidr] = struct{}{}
		entries = append(entries, cidr)
	}

	sort.Strings(entries)
	for _, e := range entries {
		sb.WriteString(e)
		sb.WriteByte('\n')
	}
	return sb.String()
}

// Validate returns an error if any domain or CIDR entry is malformed.
func (p *AgentEgressPolicy) Validate() error {
	for _, d := range p.AllowDomains {
		d = strings.TrimSpace(d)
		if d == "" {
			return fmt.Errorf("forge boundary: empty domain entry")
		}
		if strings.ContainsAny(d, " \t/") {
			return fmt.Errorf("forge boundary: invalid domain %q (contains whitespace or slash)", d)
		}
	}
	for _, cidr := range p.AllowCIDRs {
		cidr = strings.TrimSpace(cidr)
		if _, _, err := net.ParseCIDR(cidr); err != nil {
			return fmt.Errorf("forge boundary: invalid CIDR %q: %w", cidr, err)
		}
	}
	return nil
}
