# forge-external-secrets Helm Chart

Deploys the ESO ClusterSecretStore for Forge's OpenBao integration.
Implements FORGE-105 (PP-10): provider key pipeline.

## Prerequisites

1. External Secrets Operator installed in the cluster:
   `helm install eso external-secrets/external-secrets -n external-secrets --create-namespace`

2. OpenBao running and accessible from the cluster.

3. OpenBao Kubernetes auth configured:
   ```
   bao auth enable kubernetes
   bao write auth/kubernetes/config \
     kubernetes_host="https://${KUBERNETES_SERVICE_HOST}:${KUBERNETES_SERVICE_PORT}"
   bao write auth/kubernetes/role/forge-eso \
     bound_service_account_names=external-secrets \
     bound_service_account_namespaces=external-secrets \
     policies=forge-providers
   ```

4. OpenBao secrets populated:
   ```
   bao kv put secret/forge/providers/openai api_key=sk-...
   bao kv put secret/forge/providers/anthropic api_key=sk-ant-...
   ```

## Quick install

```bash
helm install forge-external-secrets ./deploy/helm/forge-coder/charts/external-secrets/ \
  --set openbao.server=https://openbao.your-domain.com \
  --set openbao.auth.role=forge-eso
```
