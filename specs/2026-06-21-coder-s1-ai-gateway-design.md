# S1 — AI Gateway (Coder Premium parity)

**Document type:** Subsystem design spec (design-level)
**Status:** Proposed — design (2026-06-21)
**Parity ID:** PP-10 · **Index:** [Coder parity index](./2026-06-21-coder-premium-parity-index-design.md) · **Shared assumptions:** see index §4
**Replaces:** Coder **AI Governance Add-On → AI Gateway** (LLM proxy; records user prompts, token usage, tool invocations; centralized provider-credential management; approved-server/tool governance for MCP).
**Coder CE surface used:** OIDC session/JWT, workspace-agent env injection, REST API (`/api/v2/users/me`), Prometheus metrics. No Premium code path.

---

## 1. Goal & parity target

Provide a single, self-hosted **LLM egress control point** that every coding agent and IDE (primarily **Cursor**, also Claude Code / Continue / CLI agents in the workspace) routes through, so the org gets:

- **Centralized provider credentials** — developers never hold raw OpenAI/Anthropic/Bedrock keys; they authenticate with their **Coder session**, which the gateway exchanges for a scoped virtual key.
- **Per-user attribution & audit** — every request (prompt metadata, model, tokens in/out, latency, cost, tool calls) is attributed to a Coder identity.
- **Cost & budget governance** — per-user / per-org / per-team budgets, rate limits, model allow/deny.
- **MCP tool governance** — a registry of approved MCP servers/tools; calls to unapproved tools are blocked and logged.
- **Provenance linkage** — each agent turn is correlated to its **Atomic** change (the "why" behind the code).

Parity bar = Coder AI Gateway's three documented functions (centralized auth, auditing/attribution, approved server & tool management), delivered on OSS.

**Approved approach (2026-06-21):** adopt **LiteLLM** as the proxy core; add a thin **Forge auth/provenance shim** rather than building a proxy from scratch.

## 2. Architecture & component boundaries

```mermaid
flowchart LR
  subgraph WS[Coder workspace remote]
    AG[Agent / Cursor]
  end
  AG -->|OpenAI-compatible request\nBearer = Coder session| SHIM
  subgraph GWPOD[forge-coder-ai-gateway pod]
    SHIM[Auth/Provenance Shim\nFastAPI/Go]
    LITE[LiteLLM proxy core]
    MCPREG[MCP Policy Sidecar]
  end
  SHIM -->|virtual key| LITE
  LITE -->|routed call| PROV[(LLM providers:\nOpenAI/Anthropic/Bedrock/\nself-hosted vLLM)]
  SHIM --> MCPREG
  SHIM --> OTEL[OTel exporter] --> SIGNOZ[SigNoz]
  SHIM --> ATOMIC[Atomic provenance API]
  LITE --> PGGW[(Gateway Postgres:\nkeys, spend, logs)]
  KEYS[OpenBao] -->|provider creds via ESO| LITE
```

**Units & responsibilities:**

| Unit | Responsibility | Depends on |
|------|----------------|------------|
| **Auth/Provenance Shim** | Validate Coder session → resolve user/org/team → mint/lookup LiteLLM virtual key → stamp request with `forge_session_id`, `atomic_change_id` → emit OTel + Atomic events | Coder REST API, LiteLLM admin API, OpenBao, Atomic API |
| **LiteLLM proxy core** | OpenAI/Anthropic-compatible endpoints, provider routing/fallback, virtual keys, budgets, rate limits, token+cost accounting, spend logs | Gateway Postgres, provider creds |
| **MCP Policy Sidecar** | Maintain approved MCP server/tool registry (CRD-backed); authorize tool invocations; block+log unapproved | OPA, Gateway Postgres |
| **Gateway Postgres** | Virtual keys, spend ledger, request logs (separate DB from coderd) | — |

**Boundary rule:** the shim is the *only* component that talks to Coder; LiteLLM stays Coder-agnostic (swappable). MCP governance is isolated so it can evolve with the MCP spec independently.

## 3. Interfaces & config schemas

### 3.1 Workspace-side contract (what agents see)
Injected by the S8 template into every workspace:
```bash
OPENAI_BASE_URL=https://ai-gateway.forge.internal/v1
ANTHROPIC_BASE_URL=https://ai-gateway.forge.internal/anthropic
OPENAI_API_KEY=${CODER_SESSION_TOKEN}   # shim accepts Coder session as bearer
FORGE_GATEWAY=1
```
Agents use standard OpenAI/Anthropic SDKs unchanged — the gateway is wire-compatible.

### 3.2 Helm values (`forge-coder-ai-gateway`)
```yaml
gateway:
  replicas: 2
  litellm:
    image: ghcr.io/berriai/litellm:stable
    database: { existingSecret: gateway-pg }
    routerSettings: { routing_strategy: latency-based, num_retries: 2, fallbacks: true }
  shim:
    coderUrl: https://coder.forge.internal
    atomic: { enabled: true, endpoint: https://atomic.forge.internal }
    otel: { endpoint: http://signoz-otel-collector:4317 }
    sessionCacheTtlSeconds: 60
  budgets:
    defaultUserMonthlyUsd: 200
    defaultTeamMonthlyUsd: 5000
    hardStopOnExceed: true        # Enterprise; Community = observe-only (never blocks)
  providers:                      # creds resolved from OpenBao via ESO, never inline
    - name: openai     ; models: [gpt-5.1, gpt-5.1-mini]      ; secretRef: openbao/ai/openai
    - name: anthropic  ; models: [claude-opus-4-6, claude-sonnet-4-6] ; secretRef: openbao/ai/anthropic
    - name: self-hosted; models: [llama-4-70b]               ; apiBase: http://vllm:8000
```

### 3.3 MCP registry CRD
```yaml
apiVersion: forge.dev/v1
kind: MCPServerPolicy
metadata: { name: github-mcp }
spec:
  endpoint: https://mcp.github.internal
  approved: true
  allowedTools: [list_issues, create_pr, get_file]   # deny-by-default for the rest
  scopes: { orgs: [platform, payments] }             # which Coder orgs may use it
  audit: full
```

### 3.4 Admin/report REST (consumed by Mission Control)
- `GET /forge/ai/usage?user=&org=&from=&to=` → tokens, cost, top models.
- `GET /forge/ai/keys/:user` → virtual-key status, budget remaining.
- `POST /forge/ai/keys/:user/rotate` · `POST /forge/ai/budgets` (org/team/user).

## 4. Data flow & sequence

1. Cursor agent issues an OpenAI-compatible call with the Coder session token as bearer.
2. **Shim** checks a 60s session cache; on miss, calls Coder `/api/v2/users/me` to resolve identity (user, org, groups). Rejects invalid/expired sessions (401).
3. Shim looks up (or lazily provisions) the user's **LiteLLM virtual key**, attaching budget + model allow-list derived from the user's org/team.
4. If the request carries an MCP tool invocation, **MCP Policy Sidecar** authorizes it against `MCPServerPolicy` (OPA decision). Unapproved → 403 + audit.
5. Shim forwards to **LiteLLM**, which routes to the provider (with fallback), streams the response back, and records **tokens + cost** in the spend ledger.
6. Shim emits an **OTel span** (`gen_ai.*` semantic conventions: model, input/output tokens, cost, latency) to SigNoz and a **provenance event** to Atomic, correlating `atomic_change_id` ↔ this turn.
7. Budgets: if `hardStopOnExceed` and the user/team is over budget → `429 budget_exceeded` (Enterprise). Community → request always proceeds; overage only recorded.

## 5. Failure modes & limits

| Failure | Behavior |
|---------|----------|
| Coder API unreachable | Shim serves from session cache; if cache miss → **fail-closed** (401) to avoid unattributed spend. Configurable grace window. |
| LiteLLM down | Gateway returns 503; agents retry. HA via ≥2 replicas + shared Postgres. |
| Provider outage | LiteLLM fallback to alternate provider/model per `routerSettings`. |
| Atomic/OTel sink down | Best-effort, async, buffered; never blocks the LLM call (provenance is at-least-once, not in critical path). |
| Budget service lag | Spend is eventually-consistent; hard-stop uses last-known + in-flight estimate (slight overspend tolerance documented). |

**Known gaps vs Coder AI Gateway:** Coder's native gateway is wired into Coder Tasks UI; ours surfaces via Mission Control instead. Prompt-content capture is **metadata + opt-in full-text** (privacy default = redacted) — matches enterprise privacy expectations.

## 6. Security & RBAC

- Provider credentials live only in **OpenBao**, projected to LiteLLM via **ESO**; never in workspaces, never in logs.
- Developers can never exfiltrate raw keys — they only ever hold a short-lived Coder session that the shim exchanges server-side.
- Virtual keys are per-user, rotatable, revoked automatically on SCIM deprovisioning (S4 hook).
- Full-text prompt logging is **off by default**; enabling it is an org policy gated by an Auditor role and surfaced to users (banner).
- MCP deny-by-default: only `approved: true` servers + explicitly `allowedTools` may be called.

## 7. Observability

- **OTel spans** per request using GenAI semantic conventions → SigNoz dashboards: cost/user, cost/model, tokens/day, p95 latency, error rate, budget burn-down.
- **Metrics:** `forge_ai_requests_total`, `forge_ai_tokens_total{direction}`, `forge_ai_cost_usd_total`, `forge_ai_budget_block_total`, `forge_ai_mcp_denied_total`.
- **Audit events** → S5 pipeline (and SIEM): key mint/rotate, budget change, MCP policy change, full-text-logging toggled.

## 8. Edition

| Capability | Community | Enterprise |
|-----------|-----------|-----------|
| Proxy + per-user attribution + cost dashboards | ✅ (observe-only) | ✅ |
| Centralized provider creds (no keys in workspaces) | ✅ | ✅ |
| Budgets / hard-stop enforcement | ➖ record only | ✅ enforce |
| MCP allow-list governance | ➖ observe | ✅ enforce |
| Provider routing/fallback, self-hosted models | basic | full |
| Atomic provenance correlation | ✅ (Atomic OSS is free) | ✅ |

## 9. Acceptance criteria

- [ ] A Cursor agent in a workspace completes a chat/completion via the gateway with **no provider key present** in the workspace.
- [ ] Each request appears in SigNoz attributed to the correct Coder user, with token + cost.
- [ ] Exceeding a user budget returns `429` in Enterprise mode; records-only in Community.
- [ ] A call to an unapproved MCP tool is blocked with `403` and audited.
- [ ] Provider key rotation in OpenBao propagates with zero workspace changes.
- [ ] SCIM deprovisioning revokes the user's virtual key within one reconcile cycle.
- [ ] Gateway survives one replica loss with no dropped in-flight budget accounting.

## 10. Traceability

PP-10 (catalog CF-aligned AI control plane). **Depends on:** S4 (identity/SCIM revocation), Atomic OSS client, OpenBao/ESO, SigNoz. **Consumed by:** S8 (template injects env), S2 (firewall allows gateway egress), Mission Control (usage UI). **Cross-ref:** stack-design PP-10, product-design §7.5.

---

*Self-review: grounded in Coder AI Gateway's three documented functions; LiteLLM-core decision explicit; no provider secret ever in workspace; fail-closed on attribution; MCP deny-by-default; edition split defined. No TBDs.*
