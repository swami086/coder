# forge-coder Helm Chart

Unified Helm umbrella chart that installs the complete Forge Coder distro in a single command.

## What's included

| Component | Chart | Purpose |
|-----------|-------|---------|
| Coder CE | `coder` | Core platform (workspace management, templates, agents) |
| AI Gateway | `forge-ai-gateway` | LiteLLM proxy for AI Governance parity (PP-10) |
| Agent Firewall | `forge-boundary-proxy` | Egress allow-list enforcement (PP-11) |

Additional controllers (governance, identity, branding, SCIM) are deployed as separate binaries via the Forge container image. See the respective Helm subcharts and value overlays in this directory.

## Prerequisites

1. Kubernetes 1.25+ with Cilium CNI
2. cert-manager (for TLS)
3. CloudNativePG (for Postgres HA) — see `cloudnativepg-cluster.yaml`
4. External Secrets Operator (for secret management)
5. Run `helm dependency update` to populate `charts/` with the Coder CE chart

## Quick install

```bash
# 1. Add the Coder Helm repo (needed for the coder dependency).
helm repo add coder https://helm.coder.com/v2
helm repo update

# 2. Fetch chart dependencies.
helm dependency update deploy/helm/forge-coder/

# 3. Install the complete stack.
helm install forge-coder deploy/helm/forge-coder/ \
  --namespace coder \
  --create-namespace \
  --set coder.postgres.passwordSecret.name=forge-postgres-secret \
  --set aiGateway.litellm.existingSecret=forge-gateway-litellm-key \
  --set aiGateway.litellm.database.existingSecret=forge-gateway-pg \
  --set aiGateway.ingress.host=ai-gateway.your-domain.com \
  --set coder.ingress.host=coder.your-domain.com
```

## Environment overlays

Apply additional value files for specific features:

```bash
helm upgrade forge-coder deploy/helm/forge-coder/ \
  -f deploy/helm/forge-coder/values-ha.yaml       # HA + external provisioners
  -f deploy/helm/forge-coder/values-aibridge.yaml  # AI Bridge coderd env vars
  -f deploy/helm/forge-coder/values-audit.yaml     # Audit pipeline
  -f deploy/helm/forge-coder/values-identity.yaml  # Keycloak identity bridge
```

## Regenerating Chart.lock

After any dependency version change:

```bash
helm dependency update deploy/helm/forge-coder/
```

The current `Chart.lock` contains a placeholder digest. Run the above command
in an environment with Helm installed to regenerate it with the real digest.

## HA sizing (Coder Validated Architecture, 2K users)

See `values-ha.yaml` for resource sizing. Targets:

- coderd: 4 vCPU / 12 GB x 3 replicas
- Postgres: 16 vCPU / 60 GB (CloudNativePG)
- External provisioners: 1 vCPU / 1 GB x 2-120 replicas (HPA)
