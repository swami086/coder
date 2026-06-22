package controller

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/forge/boundary"
)

// Reconciler reads an AgentEgressPolicy and applies the corresponding
// CiliumNetworkPolicy to the target namespace using kubectl apply.
type Reconciler struct {
	namespace string
	logger    slog.Logger
	// kubectlPath is the path to kubectl binary (default: "kubectl").
	kubectlPath string
	// lastHash tracks the last applied policy hash to skip unnecessary applies.
	lastHash string
}

// NewReconciler constructs a Reconciler for the given namespace.
func NewReconciler(namespace string, logger slog.Logger) *Reconciler {
	return &Reconciler{
		namespace:   namespace,
		logger:      logger.Named("forge.cilium-reconciler"),
		kubectlPath: "kubectl",
	}
}

// SetKubectlPath allows tests to override the kubectl binary path.
func (r *Reconciler) SetKubectlPath(path string) {
	r.kubectlPath = path
}

// Reconcile renders the CiliumNetworkPolicy from the given policy and applies
// it via `kubectl apply -f`. Skips the apply if the policy has not changed
// since the last reconcile.
func (r *Reconciler) Reconcile(ctx context.Context, policy *boundary.AgentEgressPolicy) error {
	if err := policy.Validate(); err != nil {
		return fmt.Errorf("cilium reconciler: invalid policy: %w", err)
	}

	yaml := boundary.RenderCiliumPolicy(r.namespace, policy)
	hash := simpleHash(yaml)

	if hash == r.lastHash {
		r.logger.Debug(ctx, "cilium reconciler: policy unchanged, skipping apply")
		return nil
	}

	if err := r.applyYAML(ctx, yaml); err != nil {
		return fmt.Errorf("cilium reconciler: apply failed: %w", err)
	}

	r.lastHash = hash
	r.logger.Info(ctx, "cilium reconciler: CiliumNetworkPolicy applied",
		slog.F("namespace", r.namespace),
		slog.F("domains", len(policy.AllowDomains)),
		slog.F("cidrs", len(policy.AllowCIDRs)),
	)
	return nil
}

// applyYAML writes the YAML to a temp file and runs `kubectl apply -f`.
func (r *Reconciler) applyYAML(ctx context.Context, yamlContent string) error {
	dir, err := os.MkdirTemp("", "forge-cilium-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	manifest := filepath.Join(dir, "cilium-policy.yaml")
	if err := os.WriteFile(manifest, []byte(yamlContent), 0o600); err != nil {
		return err
	}

	cmd := exec.CommandContext(ctx, r.kubectlPath, "apply", "-f", manifest)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("kubectl apply: %w\noutput: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// simpleHash produces a simple content hash for change detection.
func simpleHash(s string) string {
	h := 0
	for _, c := range s {
		h = h*31 + int(c)
	}
	return fmt.Sprintf("%x", h)
}

// RenderOnly returns the CiliumNetworkPolicy YAML without applying it.
// Useful for dry-run and testing.
func (r *Reconciler) RenderOnly(policy *boundary.AgentEgressPolicy) (string, error) {
	if err := policy.Validate(); err != nil {
		return "", fmt.Errorf("invalid policy: %w", err)
	}
	return boundary.RenderCiliumPolicy(r.namespace, policy), nil
}
