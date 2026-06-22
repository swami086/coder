# forge-kubernetes

AI-native Coder workspace template for Kubernetes clusters. Extends the
standard kubernetes template with aibridge LLM proxying, Forge boundary
auditing, and Atomic provenance hooks.

## Overview

This template provisions a Kubernetes `Deployment` + `PersistentVolumeClaim`
per workspace. When **AI Mode** is enabled, all OpenAI and Anthropic SDK calls
are transparently routed through the in-cluster `aibridge` proxy so that every
LLM request is intercepted, logged, and attributed to the workspace owner.

## Connecting via Cursor Desktop

1. Install [Coder Desktop](https://coder.com/docs/v2/latest/install) or the
   `coder` CLI.
2. Open Cursor and install the **Coder** extension from the marketplace.
3. In the Coder extension sidebar, select your workspace and click
   **Open in Cursor**. Alternatively, click the **Open in Cursor** app button
   in the Coder dashboard. The button uses the `cursor://` URI scheme to open
   the workspace directly in Cursor Desktop over Remote-SSH.

Alternatively, connect via `coder ssh <workspace>` and use the Remote-SSH
extension manually.

## Parameters

| Parameter        | Type   | Default | Mutable | Description |
|------------------|--------|---------|---------|-------------|
| `cpu`            | string | `2`     | yes     | CPU core limit (2/4/6/8) |
| `memory`         | string | `2`     | yes     | Memory limit in GB (2/4/6/8) |
| `home_disk_size` | number | `10`    | no      | Home volume size in GB (1-99999) |
| `ai_mode`        | bool   | `false` | yes     | Enable AI mode (aibridge + boundary + Atomic) |

## AI Mode

When `ai_mode = true`:

- `OPENAI_BASE_URL` and `ANTHROPIC_BASE_URL` are set to the aibridge proxy
  (`<aibridge_url>/openai` and `<aibridge_url>/anthropic`). OpenAI and
  Anthropic SDK clients pick these up automatically; no code changes are
  required in user projects.
- The `startup.sh` script installs the `atomic-cursor` git hook and exits with
  an error if the installation fails. This is a mandatory gate: a workspace
  that cannot install the hook does not start in AI mode, preventing
  unaudited LLM sessions.
- No API keys are set in the template. Keys are delivered to the aibridge
  proxy at the cluster level; workspace containers never see them.

## Prerequisites

- **Kubernetes namespace** with sufficient quota for the chosen CPU/memory tier.
- **OpenBao / External Secrets Operator (ESO)** configured to sync the
  `atomic-token` secret into the workspace namespace. The `ATOMIC_TOKEN`
  environment variable is populated from the `atomic-token` Kubernetes Secret
  referenced in the `kubernetes_deployment_v1` resource. Workspaces without
  this secret simply skip the Atomic CLI installation.
- **aibridge** deployed in the cluster (default service address:
  `http://aibridge.svc.cluster.local`). Override the address by setting the
  `aibridge_url` Terraform variable.
