# S8 — Default Template + Cursor / atomic-cursor Integration (Coder spine)

**Document type:** Subsystem design spec (design-level)
**Status:** Proposed — design (2026-06-21)
**Parity ID:** Cursor entry / integration spine (ties S1–S7) · **Index:** [Coder parity index](./2026-06-21-coder-premium-parity-index-design.md) · **Shared assumptions:** see index §4
**Replaces:** No single Coder paid feature — this is the **opinionated default workspace template** that wires the Forge stack together and makes **Cursor (desktop) → Coder workspace** the workflow entry point (Decision D17).
**Coder CE surface used:** Coder **templates** (Terraform/OpenTofu), `coder_agent`, `coder_app`, workspace-agent startup scripts, `coder` + `coderd` Terraform providers. No Premium code path.

---

## 1. Goal & parity target

Ship a **golden Coder template** so that, on first workspace create, a developer's **Cursor desktop** connects in (Remote-SSH / Coder Desktop) to a remote workspace that is already wired for: the **S1 AI Gateway** (LLM env), the **S2 Agent Firewall** (egress sidecar), **Atomic** (canonical VCS) with the **`atomic-cursor` hook** (every agent turn → immutable change), **OpenBao** (secrets), and **MCP** servers. This is **Step 1 (ACCESS)** of the canonical 7-phase flow.

Firecrawl-verified connection model (prior session, re-confirmed): Coder Remote uses the **Remote-SSH** extension; **Coder Desktop / Coder Connect** is a native app with auto port-forwarding + SSH; Coder **templates are Terraform** and pre-provision the workspace (tools, MCP, creds). Cursor is **brokered/BYOL** — we integrate, we do not rebuild an IDE.

## 2. Architecture & component boundaries

```mermaid
flowchart LR
  CUR[Cursor desktop\nVS Code-based] -->|Remote-SSH / Coder Desktop| WPROXY[Workspace proxy :443]
  WPROXY --> AGENT[coder_agent in pod]
  subgraph POD[Workspace pod from golden template]
    AGENT
    TOOLS[Toolchain + Atomic CLI]
    HOOK[atomic-cursor hook]
    EPROXY[S2 egress proxy sidecar]
    ENV[S1 gateway env]
  end
  HOOK --> ATM[Atomic provenance]
  ENV --> GW[S1 AI Gateway]
  EPROXY --> FW[S2 allow-list]
  AGENT --> BAO[OpenBao creds via agent init]
```

| Unit | Responsibility | Depends on |
|------|----------------|------------|
| **Golden template (Terraform/OpenTofu module)** | Define pod, agent, apps, startup script; parameterize size/region/image | Coder providers, K8s |
| **Workspace-agent startup script** | Install/verify Atomic CLI, register `atomic-cursor` hook, inject S1 gateway env, fetch creds from OpenBao, register MCP servers | OpenBao, S1, Atomic |
| **`atomic-cursor` hook** | Intercept each Cursor agent turn → record an immutable Atomic change with model/provider/session/cost (correlates to S1 provenance event) | Atomic, S1 |
| **Cursor connection registration** | Provide SSH config / Coder Desktop metadata so Cursor connects cleanly; document Remote-SSH setup | Coder CE SSH, workspace proxy (S3) |

**Boundary rule:** the template is *declarative glue only* — it references S1/S2 as injected env + sidecars, never re-implements them. Cursor runs on the developer's machine; only the agent's execution + provenance happen in the workspace.

## 3. Interfaces & config schemas

### 3.1 Template parameters (Coder `coder_parameter`)
```hcl
coder_parameter "cpu"    { default = 4 ; options = [2,4,8,16] }
coder_parameter "memory" { default = 8 ; options = [4,8,16,32] }
coder_parameter "region" { default = "us-east" }
coder_parameter "ai_mode"{ default = "on" ; description = "Wire S1 gateway + S2 firewall" }
```

### 3.2 Agent startup script (responsibilities, not full code)
```bash
# 1. Toolchain + Atomic
atomic --version || install_atomic
atomic init --remote "$ATOMIC_REMOTE"           # canonical VCS
# 2. atomic-cursor hook: every agent turn -> immutable change
atomic-cursor install --hook on-agent-turn \
  --capture model,provider,session,cost --correlate-gateway "$FORGE_SESSION_ID"
# 3. S1 gateway env (LLM traffic governed + attributed)
export OPENAI_BASE_URL=https://ai-gateway.forge.internal/v1
export OPENAI_API_KEY="$CODER_SESSION_TOKEN"
# 4. Secrets from OpenBao (no static creds in image)
eval "$(bao agent export --paths workspace/$CODER_WORKSPACE)"
# 5. Register approved MCP servers (S1 governs tool calls)
forge-mcp register --from-policy
```

### 3.3 Cursor connection (developer-side, documented)
- **Coder extension (Remote-SSH):** install Coder extension in Cursor → login with Coder URL + session token → pick workspace → Cursor opens a Remote-SSH session into the pod.
- **Coder Desktop / Coder Connect:** native app provides hostname + auto port-forward; Cursor connects over SSH to `workspace.coder`.
- Template publishes an `coder_app` "Connect with Cursor" deep-link/instructions in the dashboard.

## 4. Data flow & sequence (ACCESS = Step 1)

1. Developer opens **Cursor on the desktop**, picks the Coder workspace (or creates one from the golden template).
2. Cursor connects via **Remote-SSH / Coder Desktop** through the S3 **workspace proxy (:443)** to the `coder_agent`.
3. On first start, the **startup script** runs: Atomic init, `atomic-cursor` hook registration, S1 env injection, OpenBao cred fetch, MCP registration, S2 egress sidecar active.
4. Developer + Cursor agent work in the remote workspace. Each **agent turn** → `atomic-cursor` records an **immutable Atomic change** (PLAN→BUILD phases); LLM calls flow through **S1** (governed/attributed); all egress through **S2** (allow-listed).
5. Subsequent phases (REVIEW→SHIP→OBSERVE) consume the Atomic changes downstream (Forgejo mirror, Circuit Breaker CI, etc.) — out of scope here.

## 5. Failure modes & limits

| Failure | Behavior |
|---------|----------|
| OpenBao unreachable at start | Startup script fails fast; workspace marked unhealthy (no half-provisioned creds). |
| Atomic remote unreachable | Local Atomic still records; pushes when remote returns (patch-theory tolerates offline). |
| `atomic-cursor` hook not installed | Startup is **blocking** on hook success in AI mode → no unrecorded agent turns. |
| Cursor version drift | Documented minimum Coder-extension version; Remote-SSH fallback always available. |
| S1/S2 down | Template still starts but AI mode flagged degraded (gateway/firewall health surfaced in dashboard). |

**Known limit:** Cursor itself is commercial/BYOL — the template integrates it but cannot manage Cursor licensing; org SSO for Cursor Business/Enterprise is handled via Keycloak (S4), not here.

## 6. Security & RBAC

- No static secrets in the image; everything via **OpenBao** at runtime, scoped to the workspace identity.
- The `atomic-cursor` hook is **mandatory in AI mode** so there are no unattributed agent changes.
- Template publishing/editing is gated by **Template Admin** role (S4); low-trust orgs use read-only template consumption.
- Egress sidecar (S2) + gateway env (S1) are injected by the template, not optional toggles in AI mode.

## 7. Observability

- Workspace build success/latency metrics → SigNoz (also feeds S3 provisioner sizing).
- `atomic-cursor` emits a provenance heartbeat; missing heartbeats in AI workspaces alert.
- "Connect with Cursor" usage events (which connection method) for adoption analytics (DevLake).

## 8. Edition

| Capability | Community | Enterprise |
|-----------|-----------|-----------|
| Golden template + Cursor connect + Atomic + atomic-cursor | ✅ | ✅ |
| S1 gateway env + S2 firewall injection | basic (observe) | full (enforce) |
| OpenBao-backed secrets | ✅ | ✅ |
| Multi-region / proxy-aware connect | ➖ single region | ✅ (S3 proxies) |
| Org-managed Cursor SSO | ➖ | ✅ (Keycloak, S4) |

## 9. Acceptance criteria

- [ ] From a clean machine, a developer connects Cursor desktop → golden workspace via Remote-SSH/Coder Desktop and starts coding.
- [ ] An agent turn in Cursor produces an immutable Atomic change with model/provider/session/cost recorded.
- [ ] LLM traffic is attributed in S1; direct provider egress is blocked by S2.
- [ ] No static secret exists in the workspace image; creds resolve from OpenBao at start.
- [ ] In AI mode, a workspace with a failed `atomic-cursor` hook is marked unhealthy (no unrecorded turns).

## 10. Traceability

Integration spine for Decision **D17** (Cursor default IDE / entry point). **Depends on:** S1 (gateway env), S2 (egress sidecar), S3 (workspace proxy connect), S4 (template RBAC, Cursor SSO), OpenBao, Atomic OSS. **Cross-ref:** stack-design L1/§6.2/C5, product-design §7.1/§7.5/GA-1, parity §2 Cursor note.

---

*Self-review: declarative-glue boundary explicit (no re-implementation of S1/S2); Cursor=desktop connecting in via Remote-SSH/Coder Desktop (Firecrawl-confirmed); mandatory atomic-cursor in AI mode; no static secrets. No TBDs.*
