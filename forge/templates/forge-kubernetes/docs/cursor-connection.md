# Cursor Remote-SSH Connection Guide (FORGE-805)

This guide explains how to connect Cursor desktop to a Forge Kubernetes workspace
via Remote-SSH for AI-assisted coding with full gateway and firewall integration.

## Prerequisites

1. **Cursor desktop** — https://cursor.com (download and install)
2. **Coder CLI** — https://coder.com/docs/install
3. **Forge workspace** — created from the `forge-kubernetes` template with `AI Mode: true`

## Quick setup

```bash
# 1. Authenticate with Coder
coder login https://coder.your-domain.com

# 2. Configure SSH
coder config-ssh

# 3. Validate connection prerequisites
bash forge/templates/forge-kubernetes/scripts/validate-cursor-connection.sh my-workspace

# 4. Open in Cursor
# In Cursor: File → Open Remote → SSH
# Host: coder.my-workspace
```

## Connection methods

### Method 1: Cursor Remote-SSH (recommended)

1. Install the **Remote - SSH** extension in Cursor (usually pre-installed)
2. Press `Ctrl+Shift+P` → `Remote-SSH: Connect to Host`
3. Enter `coder.my-workspace` (where `my-workspace` is your workspace name)
4. Select the remote folder (usually `/home/coder`)

### Method 2: Coder Desktop

1. Install Coder Desktop from https://coder.com/docs/coder-desktop
2. Sign in to your Coder deployment
3. Click the workspace name → Open in IDE → Cursor

## Verifying AI mode

When your workspace has `AI Mode: true`, verify the setup:

```bash
# In the workspace terminal:
echo "AI Gateway: $OPENAI_BASE_URL"
echo "Proxy: $HTTP_PROXY"
curl -s "$OPENAI_BASE_URL/../healthz" && echo "Gateway reachable"
```

Expected output:

```
AI Gateway: http://forge-ai-gateway.coder.svc.cluster.local:4000/v1
Proxy: http://localhost:8888
Gateway reachable
```

## Using Cursor agents in the workspace

With AI mode enabled:

- Cursor's AI features (Tab, Chat, Composer) route through the Forge AI Gateway
- No API keys needed — your Coder session token is used automatically
- All LLM calls are attributed to your user in the AI governance dashboard
- Egress is controlled by the Agent Firewall allow-list

## Troubleshooting

| Problem | Solution |
|---------|---------|
| "Host not found" | Run `coder config-ssh` to update SSH config |
| "Connection refused" | Check workspace is running: `coder ls` |
| "Permission denied (publickey)" | Run `coder config-ssh --force-unix-newlines` |
| AI Gateway not reachable | Verify `AI Mode=true` when creating workspace |
| High latency | Check workspace region and proxy settings |

## Validation script

Run the validation script to check all prerequisites:

```bash
bash forge/templates/forge-kubernetes/scripts/validate-cursor-connection.sh <workspace-name> <coder-url>
```

The script checks: coder CLI, authentication, SSH config, workspace status,
SSH connectivity, AI Gateway env vars, boundary proxy configuration, and Cursor installation.
