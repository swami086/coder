# forge-boundary-proxy Helm Chart

Deploys the Forge Agent Firewall (HTTP CONNECT proxy) as part of the Forge distro.
Implements Coder Premium **Agent Firewall** parity (FORGE-201, PP-11).

## How it works

The `forge-boundary-proxy` binary runs as a sidecar process started by the
workspace startup script. Workspace agents set `HTTP_PROXY` / `HTTPS_PROXY`
to route all traffic through it. Destinations not in the allow-list receive
a 403 response.

## Integration with templates

In `forge/templates/forge-kubernetes/scripts/startup.sh`, the proxy is started:

```bash
forge-boundary-proxy &
export HTTP_PROXY="http://localhost:8888"
export HTTPS_PROXY="http://localhost:8888"
export NO_PROXY="localhost,127.0.0.1,.cluster.local"
```

## Policy file format (ConfigMap: forge-boundary-policy)

```yaml
allowed_hosts:
  - ai-gateway.forge.internal
  - "*.pypi.org"
  - github.com
```
