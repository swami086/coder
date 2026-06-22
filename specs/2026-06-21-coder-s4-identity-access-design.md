# S4 — Identity & Access (Coder Premium parity)

**Document type:** Subsystem design spec (design-level)
**Status:** Proposed — design (2026-06-21)
**Parity IDs:** PP-15 (multi-org), PP-16 (SCIM), PP-17 (template RBAC), PP-21 (custom roles) · **Index:** [Coder parity index](./2026-06-21-coder-premium-parity-index-design.md) · **Shared assumptions:** see index §4
**Replaces:** Coder Premium **Organizations** (multi-org), **Custom Roles** (org-scoped), **SCIM** provisioning, **Template RBAC/permissions**.
**Coder CE surface used:** OIDC login + claim/group sync, built-in roles (Owner, User-Admin, Template-Admin, Auditor), groups→template ACL, REST API for users/groups/roles. (Custom roles, multi-org, and SCIM are license-gated upstream; this spec adds an **OSS identity bridge** that drives Coder CE's public API from Keycloak — see §5 for the CE boundary.)

---

## 1. Goal & parity target

Centralize identity on **Keycloak** and deliver enterprise authZ: multiple organizations, **custom roles** (e.g., "Banking Compliance Auditor", "Org Lead"), **SCIM** lifecycle (auto provision/deprovision), and **group→template** access control. Parity bar = Coder Premium Groups & Roles (Firecrawl: custom roles created under *Organizations → My Organization → Roles*; groups gate template access; built-in roles Auditor/User-Admin/Template-Admin/Owner).

## 2. Architecture & component boundaries

```mermaid
flowchart LR
  IDP[Keycloak\nOIDC + SAML] -->|OIDC login + groups claim| CD[coderd]
  IDP -->|SCIM 2.0| BRIDGE[forge-identity-bridge]
  BRIDGE -->|REST: users/groups/roles/org membership| CD
  BRIDGE --> OPA[OPA role policies]
  CD --> PG[(coder PG)]
  BRIDGE --> AUD[S5 audit]
```

| Unit | Responsibility | Depends on |
|------|----------------|------------|
| **Keycloak** | Source of truth for users, groups, MFA, SSO (OIDC/SAML); emits `groups`/`roles` claims | — |
| **forge-identity-bridge** | SCIM 2.0 endpoint Keycloak pushes to; reconciles users/groups/org-membership/role-bindings into Coder via REST; maps Keycloak groups → Coder orgs/roles/template-ACLs declaratively | Coder REST API, OPA, OpenBao |
| **OIDC sync (native CE)** | On login, Coder maps OIDC `groups` claim → Coder groups (CE feature) | Keycloak |
| **Role/ACL policy** | Declarative mapping (GitOps) of group → (org, role, template permissions) | OPA |

**Boundary rule:** Keycloak owns identity; the bridge owns the *projection* of identity into Coder; Coder owns enforcement at its API. The bridge is the only writer of org/role/ACL state, so mappings are reproducible from Git.

## 3. Interfaces & config schemas

### 3.1 Coder OIDC (native CE, group sync)
```yaml
env:
  - CODER_OIDC_ISSUER_URL=https://keycloak.forge.internal/realms/forge
  - CODER_OIDC_SCOPES=openid,profile,email,groups
  - CODER_OIDC_GROUP_FIELD=groups
  - CODER_OIDC_GROUP_AUTO_CREATE=true
```

### 3.2 Role/Org mapping (GitOps, bridge-applied)
```yaml
apiVersion: forge.dev/v1
kind: AccessMapping
metadata: { name: platform-access }
spec:
  organizations:
    - name: platform
      groups: [kc:platform-eng, kc:platform-leads]
  roles:                      # custom roles (parity to Coder org custom roles)
    - name: banking-compliance-auditor
      org: platform
      permissions: [audit_log:read, workspace:read, template:read]
      assignTo: [kc:compliance]
    - name: org-lead
      org: platform
      permissions: [member:assign_role, group:manage, template:read]
      assignTo: [kc:platform-leads]
  templateAcls:
    - template: ai-workspace
      org: platform
      groups: { kc:platform-eng: use, kc:platform-leads: admin }
```

### 3.3 SCIM 2.0 (Keycloak → bridge)
- `POST/PUT/PATCH/DELETE /scim/v2/Users` and `/scim/v2/Groups`.
- New user → created in mapped org with default role; group change → role/ACL re-reconcile; **DELETE/deactivate → Coder user suspended + S1 virtual key revoked + sessions invalidated** (deprovision hook).

## 4. Data flow & sequence

- **Login (SSO):** Cursor/dashboard → Keycloak OIDC → Coder creates/updates user, syncs groups from claim.
- **Provisioning (SCIM):** HR/IdP change → Keycloak SCIM push → bridge reconciles org membership, role bindings, template ACLs.
- **AuthZ:** Coder enforces built-in + custom role permissions at its API; template visibility/use/admin governed by group ACLs.
- **Deprovision:** IdP disable → SCIM delete → bridge suspends Coder user, calls S1 to revoke virtual key, terminates sessions; S5 records the chain.

## 5. Failure modes & limits

| Failure | Behavior |
|---------|----------|
| Keycloak down | Existing sessions valid until expiry; new logins blocked (fail-closed); bridge queues SCIM ops. |
| Bridge down | No new provisioning; existing access intact; reconcile resumes on recovery (idempotent). |
| Mapping conflict | OPA lint rejects ambiguous group→role mappings at GitOps PR time (pre-merge). |
| **CE boundary** | Multi-org / custom-roles / SCIM are license-gated upstream. The bridge implements the **equivalent** by driving Coder's REST API and, where a CE endpoint is missing, by maintaining the projection in the bridge + enforcing via OPA at the S1/S2 perimeter. writing-plans confirms per-endpoint CE availability for the pinned version; no Premium code is unlocked (index §3). |

## 6. Security & RBAC

- Least-privilege default role; custom roles are additive, GitOps-reviewed, OPA-linted.
- Deprovisioning is **atomic across the stack** (Coder + S1 key + sessions) to avoid orphaned access.
- SCIM endpoint authenticated with a rotating bearer from OpenBao; mTLS Keycloak↔bridge.
- Auditor role is read-only to audit logs (S5) — separation of duties from admins.

## 7. Observability

- Metrics: `forge_scim_ops_total{op}`, `forge_idp_login_total{result}`, `forge_role_binding_drift`.
- Audit (S5): every provision/deprovision/role-change/template-ACL change with actor + before/after.
- Alerts: SCIM backlog, login failure spike, role-binding drift vs Git.

## 8. Edition

| Capability | Community | Enterprise |
|-----------|-----------|-----------|
| OIDC SSO + group sync + built-in roles | ✅ | ✅ |
| Single org | ✅ | — |
| Multi-organization | ➖ | ✅ |
| Custom roles (org-scoped) | ➖ | ✅ |
| SCIM provisioning/deprovisioning | ➖ | ✅ |
| Group→template ACLs (use/admin) | basic | ✅ granular |
| SAML | ➖ | ✅ |

## 9. Acceptance criteria

- [ ] A user logging in via Keycloak lands in the correct org with the mapped role and template visibility.
- [ ] Creating a custom role in GitOps grants exactly its permission set (verified by attempted actions).
- [ ] SCIM create provisions a Coder user; SCIM delete suspends the user, revokes the S1 key, and kills sessions within one reconcile.
- [ ] Group→template ACL change updates who can use/admin a template.
- [ ] OPA blocks an ambiguous role mapping at PR time.

## 10. Traceability

PP-15, PP-16, PP-17, PP-21 (catalog CF-aligned identity). **Depends on:** Keycloak, OPA, OpenBao, Coder REST. **Drives:** S1 (key revocation), S2 (policy-edit RBAC), S6 (quota-by-org/group), S7 (who can brand), S8 (template RBAC, Cursor SSO). **Cross-ref:** Keycloak parity (§13 PP-104…110), stack-design.

---

*Self-review: grounded in Coder Groups & Roles (custom roles org-scoped, group→template ACL, built-in role set); Keycloak-as-source + bridge-as-projection boundary clear; atomic deprovision across stack; CE license boundary stated with OSS substitute. No silent TBDs.*
