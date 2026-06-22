# forge-workspace-proxy Helm Chart

Deploys Coder workspace proxies for low-latency regional workspace access.
Implements Coder Premium workspace proxy parity (FORGE-301, PP-14).

## How it works

Workspace proxies run `coder wsproxy server`, connecting to the primary coderd
via a registration token. Developers in a given region connect to the proxy's
`accessURL`, reducing latency for SSH, port forwarding, and workspace apps.

## Quick start

```bash
# 1. Create the proxy on primary Coder.
coder wsproxy create --name us-east --display-name "US East"
# Copy the session token from output.

# 2. Store the token.
kubectl create secret generic forge-wsproxy-token \
  --from-literal=token=<SESSION_TOKEN>

# 3. Install the chart.
helm install forge-wsproxy-us-east \
  deploy/helm/forge-coder/charts/workspace-proxy/ \
  --set coder.primaryURL=https://coder.your-domain.com \
  --set accessURL=https://proxy-us-east.your-domain.com \
  --set ingress.host=proxy-us-east.your-domain.com
```

## Multi-region deployment

Run one helm install per region with different release names and accessURLs.
Each release needs its own proxy token and TLS secret.

## HA sizing

Default: 3 replicas + HPA (3-10) + PDB (minAvailable: 2).
Proxy pods are stateless, so they can be scaled freely.
