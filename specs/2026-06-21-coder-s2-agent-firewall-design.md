# S2 — Agent Firewall (Coder Premium parity)

**Document type:** Subsystem design spec (design-level)
**Status:** Proposed — design (2026-06-21)
**Parity ID:** PP-11 · **Index:** [Coder parity index](./2026-06-21-coder-premium-parity-index-design.md) · **Shared assumptions:** see index §4
**Replaces:** Coder **AI Governance Add-On → Agent Firewall** — a process-level firewall that restricts and audits what autonomous programs (AI agents) can access; **network-policy enforcement**, **centralized audit-log streaming of HTTP requests**, **YAML allow-list** config; Coder ships two jail types: **nsjail** (network-namespace isolation) and **landjail** (Landlock V4) and logs every HTTP request decision.
**Coder CE surface used:** workspace-agent startup hooks, template-injected sidecars/init, Pod spec. No Premium code path.

---

## 1. Goal & parity target

Contain autonomous agents (Cursor agent, Claude Code, CI agents) so a compromised or prompt-injected agent **cannot exfiltrate data or reach unapproved destinations**, and every egress decision is **audited**. Parity bar = Coder Agent Firewall: per-workspace egress **allow-list**, **HTTP-request decision logging**, and **default-deny** posture, delivered on OSS.

**Approved approach (2026-06-21):** **network-layer egress proxy as primary** (domain allow-list + TLS-SNI/HTTP inspection + decision audit), backed by **Cilium/K8s NetworkPolicy default-deny**, with an **optional process-layer jail** (Landlock/nsjail) for in-workspace hardening — mirroring Coder's two-jail model while staying OSS.

## 2. Architecture & component boundaries

```mermaid
flowchart LR
  subgraph WS[Coder workspace pod]
    AG[Agent / Cursor process]
    JAIL[Optional process jail\nLandlock/nsjail]
    EPROXY[Egress proxy sidecar\nSquid/mitmproxy + policy]
  end
  AG -->|all outbound HTTP/S| EPROXY
  EPROXY -->|allowed| OUT[(Approved domains:\nLLM gateway, package mirrors,\nForgejo, Atomic, registry)]
  EPROXY -.->|denied| DROP[(blocked)]
  EPROXY --> AUDIT[OTel/audit stream] --> SIGNOZ[SigNoz + Wazuh]
  NP[Cilium NetworkPolicy\ndefault-deny egress] --- WS
  POLCTRL[forge-agent-firewall controller] -->|renders allow-list| EPROXY
  POLCTRL --> NP
```

| Unit | Responsibility | Depends on |
|------|----------------|------------|
| **Egress proxy sidecar** | Terminate workspace egress; enforce domain allow-list via **SNI** (HTTPS) + Host header (HTTP); allow CONNECT only to approved hosts; emit per-request decision log | Policy bundle, OTel |
| **NetworkPolicy (Cilium)** | Pod-level **default-deny** egress except to the proxy + DNS; forces all traffic through the proxy (no bypass) | Cilium/CNI |
| **forge-agent-firewall controller** | Watch `AgentEgressPolicy` CRDs; render proxy allow-lists + NetworkPolicies per template/org; hot-reload | K8s API, OPA |
| **Optional process jail** | Landlock V4 (or nsjail netns) wrapping the agent process for filesystem/network capability separation | kernel ≥ Landlock V4 |

**Boundary rule:** the proxy enforces *domain* egress (works for any agent/tool); the jail enforces *process* capabilities (defense-in-depth, opt-in). DNS is restricted to a controlled resolver to prevent DNS-tunneling and to resolve only allow-listed names.

## 3. Interfaces & config schemas

### 3.1 `AgentEgressPolicy` CRD (YAML allow-list, Coder-parity)
```yaml
apiVersion: forge.dev/v1
kind: AgentEgressPolicy
metadata: { name: default-agent-egress }
spec:
  scope: { templates: [ai-workspace], orgs: [platform] }
  defaultAction: deny
  allow:
    - host: ai-gateway.forge.internal      # S1 gateway (the only LLM path)
    - host: "*.forgejo.forge.internal"
    - host: atomic.forge.internal
    - host: harbor.forge.internal
    - host: "registry.npmjs.org"
    - host: "pypi.org"
    - host: "*.githubusercontent.com"      # package fetch only
  deny:
    - host: "*"                            # explicit catch-all
  dns: { resolver: forge-dns, allowOnlyAllowedHosts: true }
  audit: full                              # log every decision (allow+deny)
  processJail: { enabled: false, type: landlock }   # opt-in hardening
```

### 3.2 Helm values (`forge-coder-agent-firewall`)
```yaml
agentFirewall:
  injectSidecar: true            # template auto-adds egress proxy to AI workspaces
  proxy: { image: ghcr.io/forge/egress-proxy:stable, cpu: 100m, mem: 128Mi }
  failMode: closed               # deny on proxy failure (Enterprise); Community = open+log
  networkPolicy: { engine: cilium, defaultDenyEgress: true }
  audit: { otel: http://signoz-otel-collector:4317, siem: wazuh }
```

### 3.3 Decision log schema (one row per egress attempt)
```json
{ "ts":"...", "workspace":"maya-ai-1", "user":"maya", "org":"platform",
  "method":"CONNECT", "host":"api.openai.com", "sni":"api.openai.com",
  "decision":"deny", "policy":"default-agent-egress", "rule":"deny:*",
  "bytes_out":0, "reason":"not in allow-list" }
```
(Note: direct `api.openai.com` is **denied** — agents must use the S1 gateway host, so all LLM traffic stays governed.)

## 4. Data flow & sequence

1. S8 template provisions the workspace with the **egress proxy sidecar** + a Cilium **default-deny** egress NetworkPolicy (only proxy + forge-dns reachable).
2. Agent process env (`HTTP_PROXY`/`HTTPS_PROXY`) points at the sidecar; transparent-proxy iptables redirect catches anything that ignores env.
3. Agent attempts outbound to host H. Proxy resolves H via **forge-dns** (allow-listed names only), matches H against the rendered allow-list.
4. **Allow** → CONNECT/forward; log decision (host, bytes, user). **Deny** → 403/connection refused; log with reason.
5. Decision logs stream to SigNoz + Wazuh; denials over threshold raise a Mission Control alert (possible compromise/prompt-injection).
6. Policy changes (CRD edit) → controller re-renders allow-list + NetworkPolicy and hot-reloads the proxy (no workspace restart).

## 5. Failure modes & limits

| Failure | Behavior |
|---------|----------|
| Proxy crashes | `failMode: closed` (Enterprise) → NetworkPolicy already blocks all non-proxy egress, so agent has **no** internet (safe). Community `open+log` degrades to NetworkPolicy-only. |
| Agent tries to bypass proxy | iptables transparent redirect + default-deny NetworkPolicy means non-proxy egress is dropped at the CNI. |
| DNS tunneling attempt | forge-dns answers only allow-listed names; arbitrary lookups fail + logged. |
| Encrypted SNI / ECH | Documented limit: domain-fronting via ECH can evade SNI matching → mitigate with IP/CIDR allow-list fallback + egress to known provider ranges only. |
| Kernel lacks Landlock V4 | Process jail auto-disabled; network-layer enforcement still fully effective. |

**Known gaps vs Coder:** Coder's landjail/nsjail is per-process and tightly integrated with Coder Tasks; our primary control is network-layer (broader coverage, simpler ops). Content-level inspection (secret-leak/prompt-injection payload scanning) is **out of scope here** — handled upstream by the S1 gateway's audit + DLP hooks.

## 6. Security & RBAC

- Default-deny is the foundation; allow-lists are additive and reviewed via GitOps (CRDs in a policy repo, OPA-linted).
- Only Template Admins / Security role may edit `AgentEgressPolicy` (S4 RBAC).
- All LLM egress is forced through the S1 gateway host — agents cannot reach providers directly, closing the "agent uses its own key" hole.
- Decision logs are tamper-evident (shipped immediately to append-only SIEM).

## 7. Observability

- Metrics: `forge_egress_allow_total`, `forge_egress_deny_total{reason}`, `forge_egress_bytes_total`, `forge_firewall_proxy_up`.
- SigNoz dashboard: top denied hosts, deny-rate per workspace, agents hitting unusual destinations.
- Alerts: deny-spike per workspace (possible injection), proxy-down, NetworkPolicy drift.

## 8. Edition

| Capability | Community | Enterprise |
|-----------|-----------|-----------|
| Default-deny NetworkPolicy + egress proxy | ✅ | ✅ |
| Domain allow-list + decision logging | ✅ (log) | ✅ |
| `failMode: closed` enforcement | ➖ open+log | ✅ closed |
| Process jail (Landlock/nsjail) | ➖ | ✅ |
| SIEM fan-out + deny-spike alerts | basic | ✅ |
| GitOps policy + OPA lint | ➖ | ✅ |

## 9. Acceptance criteria

- [ ] An agent in an AI workspace can reach the S1 gateway + package mirrors but **cannot** reach `api.openai.com` directly (denied + logged).
- [ ] Removing a host from the allow-list blocks it within one controller reconcile, no workspace restart.
- [ ] Killing the proxy in `failMode: closed` leaves the agent with zero egress (verified at CNI).
- [ ] Every allow/deny is present in SigNoz with user/workspace attribution.
- [ ] A deny-spike triggers a Mission Control alert.
- [ ] (Enterprise) Landlock jail blocks the agent from writing outside its project dir.

## 10. Traceability

PP-11 (catalog CF-aligned agent egress control). **Depends on:** Cilium CNI, S4 RBAC, S8 template injection, forge-dns. **Pairs with:** S1 (forces LLM traffic through gateway), S5 (audit pipeline). **Cross-ref:** stack-design PP-11, product-design §7.5 (agent safety).

---

*Self-review: grounded in Coder Agent Firewall (allow-list, HTTP-decision logging, nsjail/landjail two-jail model); network-primary + optional process-jail decision explicit; default-deny + forced-through-gateway closes direct-provider hole; ECH limit documented. No TBDs.*
