# Forge Premium Parity: Implementation Plan & Ticket Index

**Document type:** Implementation plan (task-level; converts S1–S8 design specs to shippable work)
**Status:** Approved for execution
**Date:** 2026-06-22
**Parent index:** [Coder Premium Parity Index](./2026-06-21-coder-premium-parity-index-design.md)
**Design specs:** S1–S8 in `specs/2026-06-21-coder-s*.md`
**Linear project:** Forge Coder Premium Parity
**Codebase snapshot:** Torbit index @ `d5ec26be` (2026-06-22)

---

## 1. Goal

Deliver **Forge**, an OSS sidecar distro on Coder CE (AGPL), that reaches **functional parity with [Coder Premium + AI Governance Add-On](https://coder.com/pricing)** without a commercial license. No bypass of `enterprise/` license gates; all capability ships via `forge/*`, Helm overlays, and CE public APIs.

## 2. Current state (Torbit-verified)

| Module | Go files | Key symbols | Wired to runtime |
|--------|----------|-------------|------------------|
| `forge/aibridge` | 5 | `ForgeRecorder`, `BudgetGate`, `LoadPolicy` | `MaybeWrap` in `coderd/aibridged/pool.go` |
| `forge/boundary` | 4 | `RenderCiliumPolicy`, `SIEMSink`, `TeeReporter` | `MaybeTee` in `agent/agent.go` |
| `forge/audit` | 7 | `ForgeAuditor`, OTLP/Wazuh/WORM backends | `MaybeForgeAuditor` in `coderd/coderd.go` |
| `forge/identity` | 4 | Keycloak `Reconciler`, custom roles, `Deprovisioner` | Not wired |
| `forge/governance` | 4 | `QuotaEnforcer`, `DormancyController`, `AutostopController` | Not wired |
| `forge/branding` | 3 | `BrandingProfile`, sanitize, RBAC | Site UI only (`ForgeLogo`) |
| `forge/templates` | 2 | `forge-kubernetes/main.tf` | Not registered as default |
| `deploy/helm/forge-coder/` | 11 files | values overlays + shell tests | No unified chart |

**Estimated overall parity:** ~34%. **Build sequence:** S1 → S2 → S8 → S3 → S4 → S5 → S6 → S7 (per index §8).

## 3. Ticket taxonomy

Each Linear ticket includes:

- **Parity ID** (PP-10…PP-21, PP-150)
- **Spec section** reference
- **Files / packages** (Torbit paths)
- **Acceptance criteria** (testable)
- **Dependencies** (blocks/blockedBy)
- **Edition** (Community vs Enterprise behavior)

Labels: `subsystem:S1`…`S8`, `parity`, `forge`, `priority:P0|P1|P2`

---

## 4. Epic S1 — AI Gateway (PP-10)

**Design:** [S1 AI Gateway](./2026-06-21-coder-s1-ai-gateway-design.md)
**Gap:** Recorder decorator exists; no LiteLLM pod, no auth shim, MCP policy not enforced in `coderd/aibridged`, budget source is noop.

### FORGE-101: Deploy LiteLLM gateway stack (Helm)

**Priority:** P0 | **Estimate:** 8

**Scope:** Ship `deploy/helm/forge-coder/charts/ai-gateway/` with LiteLLM (≥2 replicas), dedicated Gateway Postgres (CloudNativePG or external), ingress on `:443`, health checks.

**Acceptance:**
- [ ] `helm upgrade forge-ai-gateway` brings pods Ready
- [ ] OpenAI-compatible `/v1/chat/completions` returns 401 without auth
- [ ] Survives single pod kill with no ledger corruption

**Files:** new chart under `deploy/helm/forge-coder/`, extend `values-aibridge.yaml`

**Blocks:** FORGE-102, FORGE-103

---

### FORGE-102: Auth/provenance shim (Coder session → virtual key)

**Priority:** P0 | **Estimate:** 8

**Scope:** Go or FastAPI shim in front of LiteLLM: validate Coder JWT/session, resolve user/org, mint/lookup LiteLLM virtual key, stamp `forge_session_id` + optional `atomic_change_id`, forward request.

**Acceptance:**
- [ ] Workspace agent completes LLM call with `OPENAI_API_KEY=$CODER_SESSION_TOKEN` only
- [ ] SigNoz span shows correct Coder user attribution
- [ ] Invalid/expired session returns 401

**Files:** new `forge/aibridge/shim/` (or separate service repo path in chart)

**Blocked by:** FORGE-101 | **Blocks:** FORGE-108

---

### FORGE-103: Wire MCP policy enforcement into coderd/aibridged

**Priority:** P0 | **Estimate:** 5

**Scope:** Call `forge/aibridge/mcp.LoadPolicy` from `coderd/aibridged/mcp.go` (or pool init). Deny unapproved MCP servers/tools with 403 + audit event when `FORGE_MCP_POLICY_PATH` set.

**Acceptance:**
- [ ] Approved MCP tool succeeds; unapproved returns 403
- [ ] Denial appears in S5 audit stream
- [ ] Policy hot-reload on ConfigMap change (or documented restart)

**Files:** `coderd/aibridged/mcp.go`, `coderd/aibridged/pool.go`, `forge/aibridge/mcp/policy.go`

**Torbit baseline:** `LoadPolicy` exists; zero call sites from `coderd/`

---

### FORGE-104: Real BudgetSource (replace noopBudgetSource)

**Priority:** P1 | **Estimate:** 5

**Scope:** Implement `BudgetSource` querying Gateway Postgres or coderd REST. Wire into `MaybeWrap`. Honor `FORGE_AI_BUDGET_ENFORCE=1` → 429 on exceed.

**Acceptance:**
- [ ] Budget exceeded → 429 in Enterprise mode
- [ ] Community mode records spend without blocking
- [ ] Unit tests with mock store

**Files:** `coderd/aibridged/forge_hook.go`, `forge/aibridge/recorder/budget.go`, new `forge/aibridge/recorder/budget_db.go`

---

### FORGE-105: OpenBao + ESO provider credential pipeline

**Priority:** P1 | **Estimate:** 5

**Scope:** ExternalSecret → LiteLLM provider keys. Document rotation runbook. No keys in workspace env or logs.

**Acceptance:**
- [ ] Provider key rotation in OpenBao works without workspace restart
- [ ] `grep -r sk-` in workspace pod returns nothing

**Files:** Helm templates, `deploy/helm/forge-coder/charts/ai-gateway/templates/`

**Blocked by:** FORGE-101

---

### FORGE-106: SigNoz AI governance dashboards

**Priority:** P2 | **Estimate:** 3

**Scope:** Dashboards for cost/user, tokens/day, p95 latency, budget burn-down, MCP denials. Metrics from spec §7.

**Acceptance:**
- [ ] Dashboard JSON importable to SigNoz
- [ ] Sample traffic populates all panels

---

### FORGE-107: SCIM deprovision → virtual key revocation

**Priority:** P1 | **Estimate:** 3

**Scope:** Hook S4 deprovisioner to LiteLLM admin API key revoke.

**Acceptance:**
- [ ] SCIM delete user → virtual key revoked within one reconcile cycle
- [ ] Subsequent gateway calls return 401

**Blocked by:** FORGE-102, FORGE-401 (S4 SCIM)

---

### FORGE-108: S1 end-to-end integration test

**Priority:** P0 | **Estimate:** 5

**Scope:** Extend `forge/aibridge/integration/smoke_test.go` to full e2e: template workspace → gateway → SigNoz event.

**Acceptance:** All S1 design spec §9 acceptance criteria pass in CI (or documented manual gate).

**Blocked by:** FORGE-101, FORGE-102, FORGE-103

---

## 5. Epic S2 — Agent Firewall (PP-11)

**Design:** [S2 Agent Firewall](./2026-06-21-coder-s2-agent-firewall-design.md)

### FORGE-201: Egress proxy sidecar Helm chart

**Priority:** P0 | **Estimate:** 8

**Scope:** Sidecar (connect-style or custom Go proxy) injected by S8 template. Default-deny with allow-list for S1 gateway + package mirrors.

**Acceptance:**
- [ ] Direct `curl api.openai.com` from agent fails (denied + logged)
- [ ] Gateway endpoint succeeds

**Files:** new `deploy/helm/forge-coder/charts/boundary-sidecar/`, `forge/boundary/`

---

### FORGE-202: Cilium NetworkPolicy reconciler

**Priority:** P0 | **Estimate:** 5

**Scope:** Controller reads `AgentEgressPolicy` CRD (or ConfigMap), renders `RenderCiliumPolicy`, applies to workspace namespace.

**Acceptance:**
- [ ] Removing host from allow-list blocks within one reconcile
- [ ] `failMode: closed` → zero egress on proxy kill

**Files:** `forge/boundary/cilium.go`, new `forge/boundary/controller/`

**Torbit baseline:** `RenderCiliumPolicy` exists; `deploy/helm/forge-coder/templates/cilium-default-deny.yaml` is static only

---

### FORGE-203: HTTP decision audit pipeline (complete S2→S5 path)

**Priority:** P1 | **Estimate:** 3

**Scope:** Ensure `MaybeTee` + `SIEMSink` events land in SigNoz/Wazuh with user/workspace attribution. Mission Control deny-spike alert.

**Acceptance:** Every allow/deny in SigNoz; spike alert fires on test burst

**Files:** `agent/boundary_hook.go`, `forge/boundary/sink.go`, `forge/boundary/reporter.go`

---

### FORGE-204: Landlock process jail (Enterprise edition)

**Priority:** P2 | **Estimate:** 8

**Scope:** Optional landjail restricting agent filesystem writes outside project dir.

**Acceptance:** S2 spec §9 Enterprise criterion passes

**Files:** new `forge/boundary/landlock/`, template startup integration

---

### FORGE-205: S2 integration test suite

**Priority:** P1 | **Estimate:** 5

**Scope:** Extend `forge/boundary/integration/smoke_test.go` to network-level deny/allow tests.

**Blocked by:** FORGE-201, FORGE-202

---

## 6. Epic S8 — Default Template + Cursor (integration spine)

**Design:** [S8 Template](./2026-06-21-coder-s8-template-cursor-design.md)

### FORGE-801: Register forge-kubernetes as golden template

**Priority:** P0 | **Estimate:** 3

**Scope:** Publish `forge/templates/forge-kubernetes/` to coderd; document push flow; CI template test.

**Acceptance:** `coder templates list` shows forge-kubernetes; bats tests pass

**Files:** `forge/templates/forge-kubernetes/`, provisioner CI

---

### FORGE-802: atomic-cursor hook in workspace startup

**Priority:** P0 | **Estimate:** 5

**Scope:** Startup script installs Atomic CLI, registers hook correlating agent turns to immutable changes + S1 provenance.

**Acceptance:** Agent turn → Atomic change with model/session/cost metadata

**Files:** `forge/templates/forge-kubernetes/scripts/startup.sh`

---

### FORGE-803: S1/S2 env + sidecar injection in template

**Priority:** P0 | **Estimate:** 5

**Scope:** Template parameters `ai_mode`; inject gateway env vars, boundary sidecar, OpenBao agent init.

**Acceptance:** S8 spec §9 items 3–4 pass

**Blocked by:** FORGE-101, FORGE-201

---

### FORGE-804: OpenBao workspace secret bootstrap

**Priority:** P1 | **Estimate:** 5

**Scope:** Agent init fetches short-lived creds from OpenBao; no static secrets in image.

**Acceptance:** `env | grep -i secret` shows no long-lived provider keys

---

### FORGE-805: Cursor Remote-SSH connection guide + validation

**Priority:** P1 | **Estimate:** 3

**Scope:** Docs + script validating Cursor desktop → workspace proxy → agent path.

**Blocked by:** FORGE-301 (workspace proxy)

---

### FORGE-806: S8 e2e acceptance gate

**Priority:** P0 | **Estimate:** 5

**Scope:** Automated test: provision workspace → Cursor-compatible SSH → gateway attribution → egress deny.

**Blocked by:** FORGE-801–803, FORGE-108, FORGE-205

---

## 7. Epic S3 — HA & Scale (PP-12, PP-13, PP-14)

**Design:** [S3 HA & Scale](./2026-06-21-coder-s3-ha-scale-design.md)

### FORGE-301: Workspace proxy Helm overlay

**Priority:** P1 | **Estimate:** 8

**Scope:** `values-wsproxy.yaml` + deployment based on CE wsproxy patterns (reference `enterprise/wsproxy/` behavior, implement in forge chart).

**Acceptance:** Regional proxy reduces latency vs direct coderd (measured)

---

### FORGE-302: Unified forge-coder meta-chart

**Priority:** P1 | **Estimate:** 8

**Scope:** Single `helm install forge-coder` composes coder CE + all value overlays + subcharts.

**Acceptance:** One command deploys HA coderd + PG + provisionerd HPA

**Files:** `deploy/helm/forge-coder/Chart.yaml`, templates/

---

### FORGE-303: CloudNativePG production wiring

**Priority:** P1 | **Estimate:** 5

**Scope:** Complete `cloudnativepg-cluster.yaml` integration with failover tests.

**Acceptance:** Primary failover automatic; workspaces reachable

---

### FORGE-304: External provisioner HPA validation

**Priority:** P2 | **Estimate:** 3

**Scope:** Load test proving 2→120 replica scale; build p95 within target.

**Files:** `deploy/helm/forge-coder/values-ha.yaml`, `ha_test.sh`

---

### FORGE-305: Postgres PITR drill automation

**Priority:** P2 | **Estimate:** 5

**Scope:** Scripted restore drill; document RPO/RTO.

---

## 8. Epic S4 — Identity & Access (PP-15, PP-16, PP-17, PP-21)

**Design:** [S4 Identity](./2026-06-21-coder-s4-identity-access-design.md)

### FORGE-401: OSS SCIM endpoint (Keycloak-sourced)

**Priority:** P1 | **Estimate:** 8

**Scope:** New `forge/identity/scim/` HTTP handler; map to Coder REST user lifecycle. **Do not** enable `enterprise/coderd/scim/`.

**Acceptance:** SCIM create → user; SCIM delete → suspend + deprovision pipeline

**Reference only:** Torbit `enterprise/coderd/scim/` (license-gated)

---

### FORGE-402: Keycloak bridge operator (cron/deployment)

**Priority:** P1 | **Estimate:** 5

**Scope:** Run `forge/identity/bridge.Reconciler` on schedule; GitOps-friendly config.

**Acceptance:** Keycloak user → Coder user with correct org

**Files:** `forge/identity/bridge/reconciler.go`, new `cmd/forge-identity-bridge/`

---

### FORGE-403: Custom roles GitOps reconciler deployment

**Priority:** P1 | **Estimate:** 5

**Scope:** Deploy `forge/identity/roles.Reconciler`; OPA validation at PR time.

**Acceptance:** Custom role in Git → exact permission set in coderd

---

### FORGE-404: Multi-org OIDC claim mapping

**Priority:** P1 | **Estimate:** 5

**Scope:** Map Keycloak groups/claims → Coder org membership.

**Acceptance:** User lands in correct org with mapped role (S4 §9)

---

### FORGE-405: Template ACL sync

**Priority:** P2 | **Estimate:** 3

**Scope:** Wire `UpdateTemplateACL` from bridge reconciler.

---

### FORGE-406: Atomic deprovision pipeline

**Priority:** P1 | **Estimate:** 5

**Scope:** Deploy `forge/identity/deprovision.Deprovisioner`: revoke sessions, S1 keys, kill workspaces.

**Acceptance:** SCIM delete completes full teardown within one reconcile

**Blocks:** FORGE-107

---

### FORGE-407: SAML via Keycloak federation

**Priority:** P2 | **Estimate:** 3

**Scope:** Document + Helm values for SAML IdP → Keycloak → Coder OIDC chain.

---

## 9. Epic S5 — Audit & Governance (PP-18)

**Design:** [S5 Audit](./2026-06-21-coder-s5-audit-governance-design.md)

### FORGE-501: Normalize privileged action event stream

**Priority:** P1 | **Estimate:** 5

**Scope:** Extend `ForgeAuditor` to cover S1/S2/S4/S6 events with unified schema.

**Acceptance:** All subsystems appear in normalized stream

**Files:** `forge/audit/auditor.go`, backends

---

### FORGE-502: Connect + session logging

**Priority:** P1 | **Estimate:** 8

**Scope:** Capture workspace connect/disconnect events; queryable by owner.

**Acceptance:** S5 spec §9 connect events criterion

---

### FORGE-503: Workspace command logging agent hook

**Priority:** P1 | **Estimate:** 8

**Scope:** Agent metadata capture (cmd, exit, cwd) → audit pipeline. Enterprise on; Community off.

**Acceptance:** Command metadata recorded per session

**Gap vs Coder Premium:** not in forge today

---

### FORGE-504: WORM cold store + retention policies

**Priority:** P2 | **Estimate:** 5

**Scope:** Object-lock verified storage; retention purge automation.

**Files:** `forge/audit/backends/worm.go`

---

### FORGE-505: Compliance export API (Auditor RBAC)

**Priority:** P2 | **Estimate:** 5

**Scope:** Signed bundle export for date range; 403 for non-Auditor.

---

### FORGE-506: Sink buffer + replay on outage

**Priority:** P2 | **Estimate:** 5

**Scope:** Local buffer when OTLP/Wazuh down; replay verified.

---

## 10. Epic S6 — Resource Governance (PP-19, PP-20)

**Design:** [S6 Governance](./2026-06-21-coder-s6-resource-governance-design.md)

### FORGE-601: Deploy QuotaEnforcer controller

**Priority:** P1 | **Estimate:** 5

**Scope:** Cron/operator calling Coder API; block builds exceeding credits.

**Files:** `forge/governance/quota.go`, new `cmd/forge-governance/`

---

### FORGE-602: Deploy DormancyController

**Priority:** P1 | **Estimate:** 5

**Scope:** Warn 7/2/1d then auto-delete; restore-before-delete.

**Files:** `forge/governance/dormancy.go`

---

### FORGE-603: Autostop requirement enforcement

**Priority:** P1 | **Estimate:** 5

**Scope:** Stop workspace outside quiet hours even with active connection.

**Files:** `forge/governance/autostop.go`

---

### FORGE-604: Enforce workspace updates controller

**Priority:** P2 | **Estimate:** 5

**Scope:** Force rebuild after template version grace period.

**Gap:** not in forge library today; new package required

---

### FORGE-605: Failed build cleanup job

**Priority:** P2 | **Estimate:** 3

**Scope:** Delete failed build artifacts after configured window.

---

### FORGE-606: S6 fail-safe integration tests

**Priority:** P1 | **Estimate:** 3

**Scope:** Controller downtime causes no destructive action.

---

## 11. Epic S7 — Branding (PP-150)

**Design:** [S7 Branding](./2026-06-21-coder-s7-branding-design.md)

### FORGE-701: BrandingProfile REST API in coderd seam

**Priority:** P2 | **Estimate:** 8

**Scope:** CRUD for per-org branding via CE appearance API extension or forge sidecar API.

**Files:** `forge/branding/profile.go`, new HTTP handler or coderd patch

---

### FORGE-702: Per-org asset store + CDN pipeline

**Priority:** P2 | **Estimate:** 5

**Scope:** Upload/validate logos/banners; reject broken URLs at apply time.

---

### FORGE-703: Site appearance API integration

**Priority:** P2 | **Estimate:** 5

**Scope:** Replace static `ForgeLogo` fallback with API-driven per-org branding.

**Files:** `site/src/utils/appearance.ts`, `site/src/components/Icons/ProductLogo.tsx`

---

### FORGE-704: SVG sanitization enforcement

**Priority:** P2 | **Estimate:** 3

**Scope:** Reject embedded scripts in uploaded SVGs.

**Files:** `forge/branding/sanitize.go`

---

## 12. Cross-cutting

### FORGE-901: Mission Control unified console (Enterprise UI)

**Priority:** P2 | **Estimate:** 13

**Scope:** Single pane for S1 usage, S2 denies, S5 audit, S6 quotas. Subsumes per-tool dashboards (index D7).

---

### FORGE-902: Edition feature flags (Community vs Enterprise)

**Priority:** P1 | **Estimate:** 3

**Scope:** Central config for observe-only vs enforce modes across S1/S2/S5/S6.

---

### FORGE-903: Premium parity validation suite

**Priority:** P1 | **Estimate:** 8

**Scope:** CI job running acceptance checklists from all S1–S8 specs; publishes parity scorecard.

---

### FORGE-904: forge-coder Linux distribution binary

**Priority:** P2 | **Estimate:** 5

**Scope:** Ship `forge-coder` fat binary / container bundling controllers (identity, governance, gateway shim).

**Torbit note:** `forge-coder` binary exists untracked in repo root

---

## 13. Dependency graph (critical path)

```mermaid
flowchart LR
  FORGE101[FORGE-101 LiteLLM] --> FORGE102[FORGE-102 Shim]
  FORGE102 --> FORGE108[FORGE-108 S1 e2e]
  FORGE103[FORGE-103 MCP wire] --> FORGE108
  FORGE201[FORGE-201 Egress sidecar] --> FORGE205[FORGE-205 S2 e2e]
  FORGE202[FORGE-202 Cilium] --> FORGE205
  FORGE108 --> FORGE806[FORGE-806 S8 e2e]
  FORGE205 --> FORGE806
  FORGE803[FORGE-803 Template inject] --> FORGE806
  FORGE401[FORGE-401 SCIM] --> FORGE406[FORGE-406 Deprovision]
  FORGE406 --> FORGE107[FORGE-107 Key revoke]
  FORGE302[FORGE-302 Meta-chart] --> FORGE903[FORGE-903 Parity CI]
```

## 14. Linear ticket index

| ID | Title | Epic | Priority |
|----|-------|------|----------|
| FORGE-101 | Deploy LiteLLM gateway stack | S1 | P0 |
| FORGE-102 | Auth/provenance shim | S1 | P0 |
| FORGE-103 | Wire MCP policy into aibridged | S1 | P0 |
| FORGE-104 | Real BudgetSource | S1 | P1 |
| FORGE-105 | OpenBao + ESO provider keys | S1 | P1 |
| FORGE-106 | SigNoz AI dashboards | S1 | P2 |
| FORGE-107 | SCIM → key revocation | S1 | P1 |
| FORGE-108 | S1 e2e integration test | S1 | P0 |
| FORGE-201 | Egress proxy sidecar chart | S2 | P0 |
| FORGE-202 | Cilium policy reconciler | S2 | P0 |
| FORGE-203 | HTTP decision audit pipeline | S2 | P1 |
| FORGE-204 | Landlock jail Enterprise | S2 | P2 |
| FORGE-205 | S2 integration tests | S2 | P1 |
| FORGE-301 | Workspace proxy overlay | S3 | P1 |
| FORGE-302 | Unified forge-coder meta-chart | S3 | P1 |
| FORGE-303 | CloudNativePG wiring | S3 | P1 |
| FORGE-304 | Provisioner HPA validation | S3 | P2 |
| FORGE-305 | PITR drill automation | S3 | P2 |
| FORGE-401 | OSS SCIM endpoint | S4 | P1 |
| FORGE-402 | Keycloak bridge operator | S4 | P1 |
| FORGE-403 | Custom roles reconciler deploy | S4 | P1 |
| FORGE-404 | Multi-org OIDC mapping | S4 | P1 |
| FORGE-405 | Template ACL sync | S4 | P2 |
| FORGE-406 | Atomic deprovision pipeline | S4 | P1 |
| FORGE-407 | SAML via Keycloak | S4 | P2 |
| FORGE-501 | Normalize audit event stream | S5 | P1 |
| FORGE-502 | Connect + session logging | S5 | P1 |
| FORGE-503 | Command logging agent hook | S5 | P1 |
| FORGE-504 | WORM cold store | S5 | P2 |
| FORGE-505 | Compliance export API | S5 | P2 |
| FORGE-506 | Sink buffer + replay | S5 | P2 |
| FORGE-601 | QuotaEnforcer deploy | S6 | P1 |
| FORGE-602 | DormancyController deploy | S6 | P1 |
| FORGE-603 | Autostop requirement | S6 | P1 |
| FORGE-604 | Enforce workspace updates | S6 | P2 |
| FORGE-605 | Failed build cleanup | S6 | P2 |
| FORGE-606 | S6 fail-safe tests | S6 | P1 |
| FORGE-701 | BrandingProfile REST API | S7 | P2 |
| FORGE-702 | Asset store + CDN | S7 | P2 |
| FORGE-703 | Site appearance integration | S7 | P2 |
| FORGE-704 | SVG sanitization | S7 | P2 |
| FORGE-801 | Register golden template | S8 | P0 |
| FORGE-802 | atomic-cursor hook | S8 | P0 |
| FORGE-803 | S1/S2 template injection | S8 | P0 |
| FORGE-804 | OpenBao workspace bootstrap | S8 | P1 |
| FORGE-805 | Cursor connection validation | S8 | P1 |
| FORGE-806 | S8 e2e acceptance gate | S8 | P0 |
| FORGE-901 | Mission Control console | XC | P2 |
| FORGE-902 | Edition feature flags | XC | P1 |
| FORGE-903 | Parity validation CI | XC | P1 |
| FORGE-904 | forge-coder distribution binary | XC | P2 |

**Total:** 8 epics, 47 implementation tickets, 4 cross-cutting.

## 15. Linear project (created 2026-06-22)

**Project:** [Forge Coder Premium Parity](https://linear.app/swami-personal/project/forge-coder-premium-parity-c7d62efa3914)

| Epic | Linear ID | Child tickets |
|------|-----------|---------------|
| S1 AI Gateway | [SWA-111](https://linear.app/swami-personal/issue/SWA-111) | SWA-120…127 |
| S2 Agent Firewall | [SWA-112](https://linear.app/swami-personal/issue/SWA-112) | SWA-128…132 |
| S3 HA & Scale | [SWA-113](https://linear.app/swami-personal/issue/SWA-113) | SWA-139…143 |
| S4 Identity | [SWA-114](https://linear.app/swami-personal/issue/SWA-114) | SWA-144…150 |
| S5 Audit | [SWA-115](https://linear.app/swami-personal/issue/SWA-115) | SWA-151…156 |
| S6 Governance | [SWA-116](https://linear.app/swami-personal/issue/SWA-116) | SWA-157…162 |
| S7 Branding | [SWA-117](https://linear.app/swami-personal/issue/SWA-117) | SWA-163…168 |
| S8 Template | [SWA-118](https://linear.app/swami-personal/issue/SWA-118) | SWA-133…138 |
| Cross-cutting | [SWA-119](https://linear.app/swami-personal/issue/SWA-119) | SWA-166…170 |

**Suggested first sprint (P0 critical path):** SWA-120 → SWA-123 → SWA-121 → SWA-128 → SWA-129 → SWA-133 → SWA-135 → SWA-127 → SWA-132 → SWA-138

---

*Self-review: All Coder Premium pricing-table features mapped to S1–S8 or cross-cutting tickets; Torbit baseline cited; legal boundary preserved; dependencies explicit; aligns with approved build sequence S1→S2→S8→S3→S4→S5→S6→S7.*
