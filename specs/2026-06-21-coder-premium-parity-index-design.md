# Coder → Coder Premium Parity: Subsystem Design Index

**Document type:** Design-spec index / overview (supersedes §2 of the parity backlog)
**Status:** Proposed — design (brainstorming output, approved approaches 2026-06-21)
**Date:** 2026-06-21
**Parent:** [OSS → Top-Tier Paid Parity backlog](./2026-06-21-oss-top-tier-paid-parity-custom-build.md) (§2, PP-10…PP-21, PP-150) · [Architecture & paid-vs-OSS](./2026-06-21-paid-atomic-semgrep-custom-oss-stack-design.md) · [Forge product design](./2026-06-21-forge-enterprise-community-product-design.md)
**Research:** Firecrawl MCP — `coder.com/docs` (AI Gateway, Agent Firewall, Validated Architectures, Workspace Proxies, Groups & Roles, Audit Logs, Workspace Scheduling), June 2026.

---

## 1. Purpose

This index expands the single-table Coder section (§2) of the parity backlog into **eight granular, independently buildable subsystem design specs** (S1–S8). Each spec reimplements one cluster of **Coder Premium / Enterprise** capabilities on top of **Coder CE (open source)** so the Forge distro reaches Coder-Premium-grade governance, scale, and AI-native control **without a Coder commercial license**.

This is the canonical Coder design reference. Where §2 of the backlog and this index disagree, **this index and the S1–S8 specs win**.

## 2. Subsystem map

| Spec | Subsystem | Replaces (Coder paid surface) | Parity IDs |
|------|-----------|-------------------------------|------------|
| [S1](./2026-06-21-coder-s1-ai-gateway-design.md) | **AI Gateway** | AI Governance Add-On → AI Gateway (LLM proxy, prompt/token/tool audit, MCP governance) | PP-10 |
| [S2](./2026-06-21-coder-s2-agent-firewall-design.md) | **Agent Firewall** | AI Governance Add-On → Agent Firewall (egress allow-list, HTTP-decision audit) | PP-11 |
| [S3](./2026-06-21-coder-s3-ha-scale-design.md) | **HA & Scale** | Premium HA, external provisioners, workspace proxies | PP-12, PP-13, PP-14 |
| [S4](./2026-06-21-coder-s4-identity-access-design.md) | **Identity & Access** | Multi-org, custom roles, SCIM, template RBAC | PP-15, PP-16, PP-17, PP-21 |
| [S5](./2026-06-21-coder-s5-audit-governance-design.md) | **Audit & Governance** | Premium audit logs + connect/session logging | PP-18 |
| [S6](./2026-06-21-coder-s6-resource-governance-design.md) | **Resource Governance** | Quotas, dormancy auto-delete, autostop-requirement, enforced updates | PP-19, PP-20 |
| [S7](./2026-06-21-coder-s7-branding-design.md) | **Branding** | Premium appearance / white-label | PP-150 |
| [S8](./2026-06-21-coder-s8-template-cursor-design.md) | **Default Template + Cursor/atomic-cursor** | (integration spine; no single paid feature) | Cursor entry, ties S1–S7 |

## 3. Build philosophy & legal boundary

**We do not bypass Coder's license.** Coder's Premium/Enterprise features ship in the `coder/coder` repo behind a license check (and the AI Governance Add-On features — AI Gateway, Agent Firewall — are separately licensed). The parity build **does not patch out or unlock those code paths**. Instead each subsystem is an **independent OSS component** (sidecar, proxy, controller, or CRD operator) that runs *alongside* Coder CE and uses only Coder CE's **public, license-free surfaces**: the REST API, the `coder`/`coderd` Terraform providers, workspace-agent hooks, OIDC claims, Prometheus metrics, and the Postgres event stream. Coder CE is AGPL-3.0 — our co-deployed components are kept as separate works with their own licensing, and any CE modifications are published per AGPL.

**Consequence:** every spec states which **Coder CE surface** it builds on, so none depends on a Premium code path.

## 4. Shared platform assumptions (all specs)

| Concern | Choice |
|---------|--------|
| Base | **Coder CE (AGPL-3.0)**, deployed via the official `coder` **Helm** chart on **Kubernetes** |
| Control-plane DB | **PostgreSQL HA** (CloudNativePG operator, or external managed PG) |
| IdP | **Keycloak** (OIDC + SAML); SCIM source of truth for users/groups |
| Secrets | **OpenBao** + **External Secrets Operator (ESO)** → K8s Secrets |
| Policy | **OPA** (Rego decisions) + **Kyverno** (admission) |
| Observability | **OpenTelemetry → SigNoz**; security events also fan out to **Wazuh/SIEM** |
| Unified UI | **Mission Control** (Enterprise console) subsumes per-tool premium dashboards (Decision D7) |
| IaC | **OpenTofu** for cluster/infra; Coder **templates** are Terraform/OpenTofu modules |
| Provenance | **Atomic** (canonical immutable changes) + `atomic-cursor` hook |
| IDE entry | **Cursor desktop** → Remote-SSH / Coder Desktop into the remote workspace (Decision D17) |
| Naming | Forge components are prefixed `forge-coder-*` (Helm releases, images, controllers) |

### Coder Validated Architecture sizing anchor (Firecrawl, "2K users")
Used as the reference scale point across S3/S6: **coderd** 4 vCPU / 12 GB × **3 replicas**; **workspace proxies** 4 vCPU / 12 GB × 3; **external provisioners** 1 vCPU / 1 GB × up to **120 replicas**; **Postgres** 16 vCPU / 60 GB; Prometheus + Grafana/SigNoz for metrics; non-burstable instance types; workspace proxies need only **:443**.

## 5. Shared spec anatomy

Every S1–S8 spec uses the same 10 sections:

1. **Goal & parity target** — the Coder paid feature replaced, and the Coder CE surface used.
2. **Architecture & component boundaries** — units, responsibilities, what each depends on.
3. **Interfaces & config schemas** — Helm values, CRDs, Terraform, YAML, REST contracts.
4. **Data flow & sequence** — request/lifecycle walkthroughs.
5. **Failure modes & limits** — degradation, fail-open vs fail-closed, known gaps vs Coder.
6. **Security & RBAC** — authN/authZ, secret handling, blast radius.
7. **Observability** — OTel spans/metrics, audit events, dashboards.
8. **Edition** — Community vs Enterprise split for each capability.
9. **Acceptance criteria** — checklist that defines "parity reached."
10. **Traceability** — PP-IDs, catalog CF-IDs, cross-spec dependencies.

## 6. Cross-subsystem dependency graph

```mermaid
flowchart TB
  subgraph Entry
    CUR[Cursor desktop]
  end
  subgraph Coder[Coder CE control plane]
    CD[coderd x3]
    PG[(Postgres HA)]
    EP[External provisioners]
    WP[Workspace proxies]
  end
  subgraph Forge[Forge parity components]
    GW[S1 AI Gateway\nLiteLLM core + shim]
    FW[S2 Agent Firewall\negress proxy]
    TPL[S8 Default template\n+ atomic-cursor]
    IAM[S4 Identity/SCIM bridge]
    AUD[S5 Audit shipper]
    QUO[S6 Quota/dormancy controller]
    BR[S7 Branding]
  end
  KC[Keycloak] --> IAM --> CD
  CUR -->|Remote-SSH/Coder Desktop| WP --> CD
  CD --> PG
  CD --> EP
  TPL --> CD
  CUR -->|agent LLM traffic| GW --> Providers[(LLM providers)]
  CUR -->|all egress| FW --> Internet[(Allowed domains)]
  GW --> SIG[SigNoz]
  FW --> SIG
  AUD --> SIG
  GW --> ATM[Atomic provenance]
  QUO --> CD
  BR --> CD
```

## 7. Edition allocation (summary; details per spec)

- **Community (table-stakes):** OIDC SSO, single-org RBAC, basic groups→template access, basic autostart/autostop, self-serve scheduling, basic branding, free Atomic provenance, single-replica deploy, AI Gateway in **observe-only** mode.
- **Enterprise (governance/scale):** SAML + SCIM, multi-org + custom roles, full audit + session/command logging + SIEM fan-out, dormancy auto-delete + autostop-requirement + enforced updates + quotas, HA + workspace proxies + external provisioners, AI Gateway **enforcement** (budgets, MCP allow-lists, provider keys) + Agent Firewall, white-label branding, Mission Control.

## 8. Build sequence (approved: AI-first)

`S1 → S2 → S8 → S3 → S4 → S5 → S6 → S7`. Rationale: the AI-native control plane (gateway + firewall) plus the template/Cursor spine is the distro's differentiator and the riskiest to design; platform/governance subsystems (S3–S7) are better-understood operational work.

## 9. Traceability

Covers backlog §2 items **PP-10…PP-21** and gap item **PP-150**, plus catalog **CF-6…CF-19**. Each subsystem spec closes with its own PP/CF mapping. On approval, **writing-plans** converts S1–S8 into task-level implementation plans (GA-1 first: S1, S2, S8, S4, S5).

---

*Self-review: 8 subsystems mapped to PP-10…PP-21 + PP-150; legal boundary (no license bypass) explicit; platform assumptions and edition split centralized here to keep S1–S8 DRY; sizing anchored to Coder Validated Architecture. No TBDs.*
