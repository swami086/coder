# S5 — Audit & Governance (Coder Premium parity)

**Document type:** Subsystem design spec (design-level)
**Status:** Proposed — design (2026-06-21)
**Parity ID:** PP-18 · **Index:** [Coder parity index](./2026-06-21-coder-premium-parity-index-design.md) · **Shared assumptions:** see index §4
**Replaces:** Coder Premium **Audit Logs** (auditor view of user operations; resource/action coverage; API retrieval; retention/purge) + **connect/session ("Connect") logging**.
**Coder CE surface used:** coderd **Postgres `audit_logs` table** + REST `GET /api/v2/audit`, structured service logs, Prometheus, "connect" events. (Audit Logs require a Premium license upstream; this spec builds an **OSS audit pipeline** that reads Coder's event surfaces it can access on CE and **adds the session/command capture Coder gates** — see §5.)

---

## 1. Goal & parity target

Give Auditors a complete, queryable, exportable trail of who did what, including **workspace connect/session** activity and (new) **in-workspace command logging**, fanned out to **SigNoz + SIEM (Wazuh)** with retention/immutability. Parity bar = Coder Audit Logs (Firecrawl: tracks resources e.g. AIProviders/APIKeys/Users with actions create/write/delete/login; filterable by resource/user/action; API-retrievable; retention purge + `VACUUM`).

## 2. Architecture & component boundaries

```mermaid
flowchart LR
  CD[coderd] -->|audit_logs table / REST| SHIP[forge-audit-shipper]
  WSAGENT[workspace agent\nsession recorder] -->|connect+command events| SHIP
  S1[AI Gateway] --> SHIP
  S2[Agent Firewall] --> SHIP
  S4[Identity bridge] --> SHIP
  SHIP --> SIG[SigNoz\nquery + dashboards]
  SHIP --> WZ[Wazuh / SIEM\nappend-only]
  SHIP --> COLD[(Object store\nimmutable, object-lock)]
  MC[Mission Control] --> SHIP
```

| Unit | Responsibility | Depends on |
|------|----------------|------------|
| **forge-audit-shipper** | Tail coderd `audit_logs` (+REST) and the cross-subsystem event buses; normalize to a common schema (OCSF-style); fan out to SigNoz, Wazuh, cold store; enforce retention | Coder PG/REST, SigNoz, Wazuh, object store |
| **Session recorder (workspace agent)** | Capture **connect** events + opt-in **shell command logging** (auditd/shell-hook) in the workspace; stream to shipper | workspace agent, S8 template |
| **Retention/immutability** | Tiered retention (hot SigNoz, warm Wazuh, cold object-lock); purge hot per policy (Coder `VACUUM` guidance) while cold stays immutable | object store WORM |
| **Mission Control audit view** | Auditor-facing search/export across the normalized stream | S4 (Auditor role) |

**Boundary rule:** the shipper is the single normalization/fan-out point; every other subsystem just emits events to it, so audit coverage and retention policy live in one place.

## 3. Interfaces & config schemas

### 3.1 Normalized audit event (OCSF-inspired)
```json
{ "ts":"...", "actor":{"user":"maya","org":"platform"},
  "action":"workspace.connect", "target":"maya-ai-1",
  "source":"coderd|agent|s1|s2|s4", "outcome":"success",
  "metadata":{"method":"ssh","ip":"...","template":"ai-workspace"},
  "before":null, "after":null, "trace_id":"..." }
```

### 3.2 Helm values (`forge-coder-audit`)
```yaml
audit:
  shipper:
    coder: { pgReadReplica: coder-pg-ro, restPoll: 30s }
    sinks: { signoz: http://signoz-otel-collector:4317, wazuh: tcp://wazuh:1514 }
    cold:  { bucket: s3://forge-audit-cold, objectLock: compliance, retentionDays: 2555 }  # 7y
  retention: { hotDays: 90, warmDays: 365 }
  sessionRecording:
    connectEvents: true
    commandLogging: { enabled: true, mode: metadata }   # metadata|full; full = Enterprise + consent banner
```

### 3.3 Query/export REST (Mission Control)
- `GET /forge/audit?actor=&action=&target=&from=&to=&outcome=` (paginated).
- `POST /forge/audit/export` → signed CSV/JSON bundle for eDiscovery/compliance.

## 4. Data flow & sequence

1. Any privileged action (login, template edit, role change, workspace start/stop, AI key mint, egress deny, dormancy delete) emits an event to the shipper (native coderd `audit_logs` for core actions; direct emit for S1/S2/S4/S6).
2. **Connect** events ("SSH session to workspace opened/closed") + opt-in **command logs** come from the session recorder.
3. Shipper normalizes → SigNoz (fast query/dash), Wazuh (correlation/alerting), cold object-lock store (immutable long-term).
4. Auditors search/export via Mission Control (S4 Auditor role only).
5. Retention: hot purged at 90d (`VACUUM` reclaim), warm at 365d; cold immutable to 7y (object-lock).

## 5. Failure modes & limits

| Failure | Behavior |
|---------|----------|
| A sink is down | Shipper buffers (disk-backed queue) + retries; cold-store write is the durability guarantee. |
| coderd CE lacks an audit field | Shipper supplements from service logs + own emits; documents any coverage delta vs Premium per pinned version (writing-plans confirms). |
| High command-log volume | `mode: metadata` default (cmd, exit, cwd, user — not full keystrokes); full mode opt-in + sampled. |
| Clock skew | Events carry source + ingestion ts; SigNoz uses ingestion for ordering. |
| Tampering attempt | Cold store object-lock (WORM) makes the compliance copy immutable; SIEM append-only. |

**Coverage note:** "connect" events are filterable by workspace owner (per Coder issue #18317 fix); our normalized schema always carries `actor.user` so connect events are user-queryable from day one.

## 6. Security & RBAC

- Only **Auditor** role (S4) reads audit/exports; admins can't silently alter the trail.
- Command logging is **off→metadata→full**, with **user-facing consent banner** when full is enabled (privacy/works-council compliance).
- Cold store is WORM with `compliance` object-lock; keys in OpenBao; export bundles are signed.
- PII redaction pass before cold storage (configurable fields).

## 7. Observability

- Metrics: `forge_audit_events_total{source,action}`, `forge_audit_sink_lag`, `forge_audit_buffer_depth`, `forge_audit_export_total`.
- SigNoz dashboards: actions/day, top actors, deny/sensitive-action trends, failed-action spikes.
- Alerts: sink lag, buffer near full, sensitive-action bursts (mass delete, role escalations).

## 8. Edition

| Capability | Community | Enterprise |
|-----------|-----------|-----------|
| Core action audit (login/template/workspace) | ✅ basic | ✅ |
| Connect/session events | ✅ | ✅ |
| Command logging (metadata) | ➖ | ✅ |
| Command logging (full + consent) | ➖ | ✅ |
| SIEM fan-out + WORM cold store + export | ➖ | ✅ |
| Auditor role separation | basic | ✅ |

## 9. Acceptance criteria

- [ ] Every privileged action across coderd/S1/S2/S4/S6 appears in the normalized stream with actor attribution.
- [ ] Connect events are queryable by workspace owner/user.
- [ ] Command logging (metadata) records cmd/exit/cwd per session in Enterprise; off in Community.
- [ ] Cold-store entries cannot be modified/deleted before retention (object-lock verified).
- [ ] An Auditor can export a signed compliance bundle for a date range; a non-Auditor cannot.
- [ ] A sink outage does not lose events (buffer + replay verified).

## 10. Traceability

PP-18 (catalog CF-aligned audit). **Depends on:** Coder PG/REST, SigNoz, Wazuh, object-lock store, S4 (Auditor role), S8 (session recorder in template). **Consumes events from:** S1, S2, S4, S6. **Cross-ref:** SigNoz parity (§11), product-design compliance (§8/§9).

---

*Self-review: grounded in Coder Audit Logs (resource/action model, API retrieval, purge/VACUUM, connect events incl. #18317 user-filter fix); single-normalization-point boundary; session+command capture added (the Coder-gated piece); WORM cold store + Auditor separation + consent banner. CE coverage-delta confirmation deferred to writing-plans (named, not silent).*
