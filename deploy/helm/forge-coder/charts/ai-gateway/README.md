# forge-ai-gateway Helm Chart

Deploys the Forge AI Gateway (LiteLLM proxy) as part of the Forge Coder distro.
Implements Coder Premium **AI Governance Add-On AI Gateway** parity (FORGE-101, PP-10).

## Quick start

```bash
helm install forge-ai-gateway ./deploy/helm/forge-coder/charts/ai-gateway \
  --set litellm.existingSecret=forge-gateway-litellm-key \
  --set litellm.database.existingSecret=forge-gateway-pg \
  --set ingress.host=ai-gateway.your-domain.com
```

## Required secrets

| Secret name | Key | Description |
|---|---|---|
| `forge-gateway-litellm-key` | `master-key` | LiteLLM master key |
| `forge-gateway-pg` | `url` | PostgreSQL connection URL |

## Integration with coderd

Apply `deploy/helm/forge-coder/values-aibridge.yaml` alongside the Coder chart to
configure coderd to route AI traffic through the gateway.
