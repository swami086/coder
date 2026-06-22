# S6 — Resource Governance (Coder Premium parity)

**Document type:** Subsystem design spec (design-level)
**Status:** Proposed — design (2026-06-21)
**Parity IDs:** PP-19 (quotas + dormancy cleanup), PP-20 (enforce updates + scheduling/autostop) · **Index:** [Coder parity index](./2026-06-21-coder-premium-parity-index-design.md) · **Shared assumptions:** see index §4
**Replaces:** Coder Premium **Resource Quotas**, **Dormancy threshold + auto-deletion**, **Failure cleanup**, **Autostop-requirement**, **User quiet hours**, **Enforced template updates**.
**Coder CE surface used:** template scheduling fields (autostart/autostop/activity-bump — CE), `coderd_template` Terraform resource (`auto_stop_requirement`, ACL), workspace lifecycle REST, quota credits. (Failure cleanup, dormancy auto-delete, autostop-requirement, enforced updates are **Premium-gated** per Coder docs/issue #15905; this spec adds an **OSS lifecycle controller** that enforces the equivalent via Coder's REST API — see §5.)

---

## 1. Goal & parity target

Control cloud cost and lifecycle: per-user/org **quotas**, **dormancy auto-deletion** of unused workspaces, **failure cleanup**, **autostop-requirement** (workspaces can't run forever regardless of connections), **quiet hours**, and **enforced template updates**. Parity bar = Coder Workspace Scheduling (Firecrawl: default autostop, activity bump, dormancy auto-delete [Premium], failure cleanup [Premium], autostop-requirement [Premium], user quiet hours [Premium]) + quota credits.

## 2. Architecture & component boundaries

```mermaid
flowchart LR
  CTRL[forge-lifecycle-controller] -->|REST lifecycle ops| CD[coderd]
  CTRL --> PG[(coder PG read: activity, state)]
  CTRL --> QUOTA[Quota evaluator\nOPA credits]
  CTRL --> AUD[S5 audit]
  CTRL --> NOTIFY[Slack/email warnings]
  POL[GovernancePolicy CRD] --> CTRL
```

| Unit | Responsibility | Depends on |
|------|----------------|------------|
| **forge-lifecycle-controller** | Reconcile loop: evaluate workspace activity/age/state vs policy; stop/delete/cleanup via REST; send pre-action warnings; respect quiet hours | Coder REST, Coder PG (read) |
| **Quota evaluator** | Credit-based quotas per user/group/org (sum of running workspace "costs"); deny build that exceeds budget | OPA, S4 (org/group) |
| **GovernancePolicy CRD** | Declarative dormancy/autostop/failure/update/quiet-hours/quota rules per template/org | — |
| **Notifier** | Warn users before dormancy delete / forced stop (grace windows) | Slack, email |

**Boundary rule:** native CE scheduling (autostart/autostop/activity-bump) stays in templates; the controller adds the **enforcement + auto-deletion + quota** layer Coder gates, driving everything through the public REST API (no Premium code path).

## 3. Interfaces & config schemas

### 3.1 `GovernancePolicy` CRD
```yaml
apiVersion: forge.dev/v1
kind: GovernancePolicy
metadata: { name: platform-governance }
spec:
  scope: { templates: [ai-workspace], orgs: [platform] }
  autostop:        { defaultTtlHours: 8, requirement: { cron: "0 2 * * *", enforce: true } }  # can't run forever
  activityBump:    { hours: 2 }
  dormancy:        { thresholdDays: 14, autoDelete: true, warnDays: [7,2,1] }
  failureCleanup:  { enabled: true, afterHours: 6 }
  quietHours:      { default: "22:00-06:00", tz: "user", overrideAllowed: false }
  enforcedUpdate:  { requireLatestTemplate: true, graceHours: 48 }
  quota:
    creditsPerUser: 1000
    creditsPerOrg:  50000
    workspaceCost:  { "ai-workspace": 50, "lite": 10 }   # credits while running
```

### 3.2 Native template scheduling (CE, Terraform)
```hcl
resource "coderd_template" "ai" {
  auto_stop_requirement { days_of_week = ["sun"]; weeks = 1 }
  # autostart/activity-bump set via template defaults (CE)
}
```

### 3.3 Controller REST usage (against coderd)
- Stop: `PUT /workspaces/{id}/builds` (transition=stop) when TTL/quiet-hours/requirement hit.
- Dormancy: detect `last_used_at` > threshold → mark dormant → warn → `DELETE` after grace.
- Quota: pre-build check sums running cost per user/org; exceed → block + notify.

## 4. Data flow & sequence

1. Controller polls workspace activity/state from Coder PG (read replica) each reconcile.
2. **Autostop/requirement/quiet-hours:** stop workspaces past TTL or at the requirement cron (skipping quiet hours), regardless of idle connections.
3. **Dormancy:** workspaces idle > `thresholdDays` → warn at 7/2/1 days → auto-delete after grace (cost savings; Skydio-style 90% cited by Coder).
4. **Failure cleanup:** failed builds older than `afterHours` are torn down to stop leaking resources.
5. **Quota:** a build that would exceed user/org credits is blocked pre-provision with a clear message.
6. **Enforced update:** workspaces not on latest template version are nudged, then forced to update after `graceHours`.
7. All actions emit to **S5 audit** + notify the owner.

## 5. Failure modes & limits

| Failure | Behavior |
|---------|----------|
| Controller down | No auto-stop/delete occurs (fail-safe: nothing destructive happens); native CE autostop still applies; reconcile resumes on recovery. |
| Warning delivery fails | Delete is **deferred** until at least one warning is confirmed delivered (no silent data loss). |
| Quota race | Pre-build check uses current running set + in-flight; slight over-allocation tolerated, reconciled next loop. |
| Clock/timezone | Quiet hours computed in user tz (S4 profile); DST handled via tz database. |
| **CE boundary** | Dormancy auto-delete / autostop-requirement / failure cleanup / enforced update are Premium upstream (issue #15905). Controller implements equivalents via REST; writing-plans confirms each REST capability for the pinned version; no Premium unlock (index §3). |

**Safety principle:** every destructive action (delete, forced stop) is **warn-then-act with a grace window** and is fully audited and reversible-by-policy (dormant→restore before delete).

## 6. Security & RBAC

- Only Org/Template Admins (S4) edit `GovernancePolicy`; changes GitOps-reviewed + audited.
- Controller uses a scoped service token (OpenBao) limited to lifecycle ops.
- Quota bypass requires an explicit, audited admin override (time-boxed).

## 7. Observability

- Metrics: `forge_ws_autostopped_total`, `forge_ws_dormant_deleted_total`, `forge_ws_failed_cleaned_total`, `forge_quota_block_total`, `forge_quota_credits_used{org}`.
- SigNoz dashboards: running workspaces vs quota, dormant pipeline, cost saved, forced-update compliance.
- Alerts: quota near limit, mass-delete anomaly, controller reconcile errors.

## 8. Edition

| Capability | Community | Enterprise |
|-----------|-----------|-----------|
| Autostart/autostop/activity-bump (self-serve) | ✅ | ✅ |
| Autostop-requirement (enforced) | ➖ | ✅ |
| Dormancy auto-delete + warnings | ➖ | ✅ |
| Failure cleanup | ➖ | ✅ |
| Quiet hours (admin-enforced) | basic | ✅ |
| Enforced template updates | ➖ | ✅ |
| Credit quotas per user/org | ➖ | ✅ |

## 9. Acceptance criteria

- [ ] A workspace idle past the dormancy threshold is warned (7/2/1d) then auto-deleted after grace; restore-before-delete works.
- [ ] Autostop-requirement stops a workspace even with an active idle connection, outside quiet hours.
- [ ] A build exceeding user/org credits is blocked with a clear message and audited.
- [ ] A failed build is cleaned up after the configured window.
- [ ] A workspace on an old template version is forced to update after grace.
- [ ] Controller downtime causes **no** destructive action.

## 10. Traceability

PP-19, PP-20 (catalog CF-aligned cost/lifecycle). **Depends on:** Coder REST/PG, OPA, S4 (org/group + admin RBAC), S5 (audit), Slack/email. **Sized by:** S3 (capacity). **Cross-ref:** Coder Workspace Scheduling, stack-design.

---

*Self-review: grounded in Coder Workspace Scheduling (autostop/activity-bump/dormancy/failure-cleanup/autostop-requirement/quiet-hours, Premium gating per issue #15905) + quota credits; native-CE scheduling vs added enforcement boundary clear; warn-then-act safety + fail-safe controller; CE boundary named. No silent TBDs.*
