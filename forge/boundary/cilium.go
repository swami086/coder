package boundary

import (
	"fmt"
	"strings"
)

// CiliumNetworkPolicy is a minimal representation of a Kubernetes
// CiliumNetworkPolicy custom resource rendered by RenderCiliumPolicy.
// The YAML output is consumed by the Helm chart and applied via kubectl.
type CiliumNetworkPolicy struct {
	Namespace string
	// AllowDomains is the list of FQDN egress rules.
	AllowDomains []string
	// AllowCIDRs is the list of CIDR egress rules.
	AllowCIDRs []string
}

// RenderCiliumPolicy renders a CiliumNetworkPolicy YAML that:
//   - denies all egress by default
//   - allows DNS (port 53 UDP/TCP) unconditionally
//   - allows the listed FQDNs and CIDRs
func RenderCiliumPolicy(ns string, policy *AgentEgressPolicy) string {
	var sb strings.Builder

	sb.WriteString("apiVersion: cilium.io/v2\n")
	sb.WriteString("kind: CiliumNetworkPolicy\n")
	sb.WriteString("metadata:\n")
	sb.WriteString(fmt.Sprintf("  name: forge-boundary-default-deny\n"))
	sb.WriteString(fmt.Sprintf("  namespace: %s\n", ns))
	sb.WriteString("  labels:\n")
	sb.WriteString("    app.kubernetes.io/managed-by: forge-coder\n")
	sb.WriteString("spec:\n")
	sb.WriteString("  endpointSelector: {}\n")
	sb.WriteString("  egressDeny:\n")
	sb.WriteString("    - toEntities:\n")
	sb.WriteString("        - world\n")
	sb.WriteString("  egress:\n")
	// Always allow DNS so workspaces can resolve hostnames.
	sb.WriteString("    - toEntities:\n")
	sb.WriteString("        - kube-dns\n")
	sb.WriteString("      toPorts:\n")
	sb.WriteString("        - ports:\n")
	sb.WriteString("            - port: \"53\"\n")
	sb.WriteString("              protocol: UDP\n")
	sb.WriteString("            - port: \"53\"\n")
	sb.WriteString("              protocol: TCP\n")

	if len(policy.AllowDomains) > 0 {
		sb.WriteString("    - toFQDNs:\n")
		for _, d := range dedup(policy.AllowDomains) {
			sb.WriteString(fmt.Sprintf("        - matchName: %q\n", d))
		}
	}

	if len(policy.AllowCIDRs) > 0 {
		sb.WriteString("    - toCIDR:\n")
		for _, cidr := range dedup(policy.AllowCIDRs) {
			sb.WriteString(fmt.Sprintf("        - %s\n", cidr))
		}
	}

	return sb.String()
}

func dedup(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}
