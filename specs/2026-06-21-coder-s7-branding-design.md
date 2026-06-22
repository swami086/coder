# S7 — Branding / White-Label (Coder Premium parity)

**Document type:** Subsystem design spec (design-level)
**Status:** Proposed — design (2026-06-21)
**Parity ID:** PP-150 · **Index:** [Coder parity index](./2026-06-21-coder-premium-parity-index-design.md) · **Shared assumptions:** see index §4
**Replaces:** Coder Premium **custom branding / appearance** (logo, service banner, application name, theme).
**Coder CE surface used:** appearance config (logo URL, service banner, app name), static-asset serving, REST appearance endpoint where present. (Custom branding is Premium-gated upstream; this spec provides an **OSS appearance layer** — config + optional reverse-proxy asset injection — see §5.)

---

## 1. Goal & parity target

Let an org white-label the developer-facing surfaces (Coder dashboard + Mission Control) with its **logo, application name, service banner, and theme/colors**, so Forge looks like the customer's internal platform. Parity bar = Coder appearance (logo, service banner, theme) — the smallest subsystem, but required for enterprise "looks like ours" expectations and consistent with the distro's Mission Control shell.

## 2. Architecture & component boundaries

```mermaid
flowchart LR
  POL[BrandingProfile CRD] --> CTRL[forge-branding-controller]
  CTRL -->|appearance config| CD[coderd]
  CTRL -->|theme tokens + assets| MC[Mission Control]
  CTRL --> CDN[(Asset store / CDN\nlogos, favicons)]
  RP[Optional reverse-proxy\nasset/theme injection] --- CD
```

| Unit | Responsibility | Depends on |
|------|----------------|------------|
| **BrandingProfile CRD** | Declarative brand: app name, logos, colors, banner, support links — per org | — |
| **forge-branding-controller** | Apply brand to Coder appearance config + push theme tokens/assets to Mission Control; serve assets | Coder appearance API, MC, asset store |
| **Asset store / CDN** | Host logos/favicons/theme CSS | object store |
| **Reverse-proxy injection (optional)** | Where CE can't set a given appearance field, inject logo/theme via the ingress layer (CSS/asset override) | Ingress |

**Boundary rule:** branding is config + assets only — no functional behavior change. Mission Control is the primary themed surface; the Coder dashboard is themed to whatever extent CE exposes, with reverse-proxy injection as the OSS fallback.

## 3. Interfaces & config schemas

### 3.1 `BrandingProfile` CRD
```yaml
apiVersion: forge.dev/v1
kind: BrandingProfile
metadata: { name: acme-brand }
spec:
  scope: { orgs: [platform] }       # per-org branding (or global)
  applicationName: "Acme DevPlatform"
  logo:    { lightUrl: "https://cdn/acme-logo.svg", darkUrl: "https://cdn/acme-logo-dark.svg" }
  favicon: "https://cdn/acme-favicon.ico"
  theme:   { primary: "#0A5", accent: "#073", radius: "8px", mode: "auto" }
  serviceBanner: { enabled: true, message: "Internal use only — Acme Confidential", backgroundColor: "#073", visible: true }
  support: { docsUrl: "https://devhelp.acme", contact: "platform@acme" }
```

### 3.2 Helm values (`forge-coder-branding`)
```yaml
branding:
  controller: { enabled: true }
  assetStore: { bucket: s3://forge-brand-assets, cdn: https://cdn.forge.internal }
  reverseProxyInjection: { enabled: true }   # OSS fallback for CE-ungated fields
  missionControlTheming: true
```

### 3.3 Coder appearance (native CE, applied by controller)
- Application name, logo URL, service banner (message + color + visibility) set via Coder appearance config/REST.

## 4. Data flow & sequence

1. Admin commits a `BrandingProfile` (GitOps).
2. Controller validates assets (size/format/CSP), uploads to asset store/CDN.
3. Controller applies app-name/logo/banner to Coder appearance config; pushes theme tokens + assets to Mission Control.
4. For fields CE doesn't expose, the **reverse-proxy injection** overrides logo/favicon/theme CSS at the ingress.
5. Users see branded dashboard + Mission Control on next load; banner appears immediately.

## 5. Failure modes & limits

| Failure | Behavior |
|---------|----------|
| Asset URL broken | Controller validation rejects at apply time; falls back to default Forge brand (no broken UI). |
| CE field not settable | Reverse-proxy injection covers it; if injection disabled, that field stays default (documented per-field coverage). |
| CDN down | Assets cached at ingress; stale-while-revalidate. |
| Conflicting org profiles | One profile per org scope; global is fallback; conflicts blocked at CRD validation. |
| **CE boundary** | Native appearance is Premium-gated upstream; controller uses whatever CE exposes + reverse-proxy injection for the rest. No Premium unlock (index §3). |

## 6. Security & RBAC

- Only Org Owner/Admin (S4) may edit a `BrandingProfile`.
- Asset uploads are content-type/size validated; served with strict CSP; SVGs sanitized (no embedded scripts).
- Service-banner text is escaped (no HTML injection).

## 7. Observability

- Metrics: `forge_branding_apply_total{result}`, `forge_brand_asset_bytes`.
- Audit (S5): every branding change with actor + before/after.
- Alert: branding apply failures, broken-asset detections.

## 8. Edition

| Capability | Community | Enterprise |
|-----------|-----------|-----------|
| Service banner + app name | ✅ basic | ✅ |
| Logo (light/dark) + favicon | basic | ✅ |
| Full theme tokens / colors | ➖ | ✅ |
| Per-org branding | ➖ (global only) | ✅ |
| Reverse-proxy asset injection | ➖ | ✅ |

## 9. Acceptance criteria

- [ ] Applying a `BrandingProfile` shows the org logo + app name + banner on dashboard and Mission Control.
- [ ] Per-org branding renders differently for two orgs.
- [ ] A broken asset URL is rejected at apply time, not shown to users.
- [ ] A non-admin cannot change branding.
- [ ] SVG logo with an embedded script is sanitized/rejected.

## 10. Traceability

PP-150 (Coder custom branding gap item). **Depends on:** Coder appearance, Mission Control, asset store/CDN, Ingress, S4 (admin RBAC), S5 (audit). **Cross-ref:** parity §20 PP-150, Forgejo branding PP-149 (shared brand-asset pipeline opportunity).

---

*Self-review: grounded in Coder appearance (logo/banner/theme/app-name); config-only boundary; reverse-proxy injection as OSS fallback for CE-ungated fields; SVG sanitization + CSP; per-org scope. No silent TBDs.*
