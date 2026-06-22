# S3 — HA & Scale (Coder Premium parity)

**Document type:** Subsystem design spec (design-level)
**Status:** Proposed — design (2026-06-21)
**Parity IDs:** PP-12 (HA), PP-13 (workspace proxies), PP-14 (external provisioners) · **Index:** [Coder parity index](./2026-06-21-coder-premium-parity-index-design.md) · **Shared assumptions:** see index §4
**Replaces:** Coder Premium **High Availability** (multi-replica coderd + Postgres HA + LB), **Workspace Proxies** (geo-distributed relays), **External Provisioners** (decoupled build daemons).
**Coder CE surface used:** coderd multi-replica mode, `coder provisionerd` external daemon + provisioner keys, `coder wsproxy` registration, Prometheus metrics. (Multi-replica coderd + workspace proxies are license-gated in Coder; this spec builds the **OSS-deployable equivalent topology** using CE binaries and standard K8s primitives where licensing permits, and documents where a CE limitation requires a substitute — see §5.)

---

## 1. Goal & parity target

Run Coder at org scale with no single point of failure and low-latency global access. Parity bar = Coder **Validated Architecture (2K users)** (Firecrawl): **coderd 4 vCPU/12 GB × 3 replicas**, **workspace proxies × 3**, **external provisioners × up to 120**, **Postgres 16 vCPU/60 GB**, non-burstable nodes, proxies need only **:443**.

## 2. Architecture & component boundaries

```mermaid
flowchart TB
  LB[Ingress / LB :443] --> CD1 & CD2 & CD3
  subgraph CP[coderd control plane]
    CD1[coderd-1]; CD2[coderd-2]; CD3[coderd-3]
  end
  CP --> PGHA[(Postgres HA\nprimary + replicas)]
  CP --> EPQ[Provisioner job queue]
  EPQ --> P1[external provisioner pool\nHPA up to 120]
  subgraph Regions
    WPE[wsproxy us-east]; WPW[wsproxy eu-west]
  end
  USER[Cursor desktop] -->|nearest region| WPE & WPW --> CP
  CP --> METRICS[Prometheus -> SigNoz]
```

| Unit | Responsibility | Depends on |
|------|----------------|------------|
| **coderd replicas (≥3)** | Stateless API/UI; share state via Postgres; behind LB | Postgres HA |
| **Postgres HA** | CloudNativePG (primary + ≥2 replicas, sync commit, automated failover, PITR backups) or external managed PG | storage, Velero/PITR |
| **External provisioners (pool)** | Run `terraform`/`tofu` builds off the coderd hot path; scale independently via HPA; authenticated with **provisioner keys** scoped per org | coderd queue, registry cache |
| **Workspace proxies (regional)** | Relay SSH / workspace-app / port-forward traffic over **:443**, each with its **own auth token**; reduce latency for distributed devs (no dashboard/API relay) | coderd, DNS |
| **LB / Ingress** | Terminate TLS, spread across coderd replicas, health-check `/healthz` | cert-manager |

**Boundary rule:** control plane is stateless (scale horizontally); all durable state is in Postgres; build execution is fully decoupled into provisioners; user data-path latency is solved by regional proxies independent of the control plane.

## 3. Interfaces & config schemas

### 3.1 Helm values (`coder` CE chart, HA topology)
```yaml
coder:
  replicaCount: 3
  resources: { requests: {cpu: 4, memory: 12Gi}, limits: {cpu: 4, memory: 12Gi} }
  env:
    - { name: CODER_PG_CONNECTION_URL, valueFrom: { secretKeyRef: { name: coder-pg, key: url } } }
    - { name: CODER_PROVISIONER_DAEMONS, value: "0" }   # builds run in EXTERNAL pool only
    - { name: CODER_DERP_SERVER_RELAY_URL, value: "https://coder.forge.internal" }
  service: { type: ClusterIP }   # front with Ingress :443
podDisruptionBudget: { minAvailable: 2 }
```

### 3.2 Postgres HA (CloudNativePG)
```yaml
apiVersion: postgresql.cnpg.io/v1
kind: Cluster
spec:
  instances: 3
  primaryUpdateStrategy: unsupervised
  storage: { size: 200Gi }
  resources: { requests: { cpu: 16, memory: 60Gi } }
  backup: { barmanObjectStore: { destinationPath: s3://forge-coder-pg-backups }, retentionPolicy: 30d }
```

### 3.3 External provisioner pool
```yaml
provisionerd:
  replicas: 10                # HPA target; CVA peak guidance up to 120
  hpa: { minReplicas: 6, maxReplicas: 120, targetCPUUtilizationPercentage: 60 }
  key: { existingSecret: provisioner-key-platform }   # scoped per org
  terraformCache: { pvc: tf-plugin-cache }            # pre-warmed providers
  resources: { requests: {cpu: 1, memory: 1Gi} }
```

### 3.4 Workspace proxy (per region)
```yaml
wsproxy:
  region: eu-west
  primaryAccessUrl: https://coder.forge.internal
  accessUrl: https://eu.coder.forge.internal
  tokenSecret: wsproxy-eu-token       # unique token per proxy
  service: { port: 443 }
```

## 4. Data flow & sequence

- **API/UI:** LB → any coderd replica → Postgres. Replica loss is transparent (PDB keeps ≥2).
- **Build:** create/start/stop enqueues a provisioner job → external pool picks it up → runs `tofu` with pre-warmed plugin cache → reports back. Pool scales on queue depth/CPU.
- **Connect:** Cursor desktop resolves to the nearest **wsproxy** (:443) → relayed to the agent (DERP/WireGuard). Dashboard/API always go to the core (proxies don't relay those).
- **DB failover:** CloudNativePG promotes a replica; coderd reconnects; in-flight builds retry.

## 5. Failure modes & limits

| Failure | Behavior |
|---------|----------|
| coderd replica dies | LB reroutes; PDB `minAvailable: 2`; no state lost (stateless). |
| Postgres primary fails | CNPG auto-failover (seconds); coderd reconnect with backoff; builds retry idempotently. |
| Provisioner pool saturated | Queue backs up; HPA scales out; `terraform init` pre-cache keeps build start fast (per Coder issue #14858 guidance). |
| Workspace proxy down | Clients fall back to core access URL (higher latency, still works). |
| Region partition | Other regions unaffected; proxy marked `unreachable` in health. |

**CE licensing caveat (explicit):** some HA/proxy capabilities are license-gated in upstream Coder. Where a capability cannot run on pure CE, this spec's substitute is: (a) **N-active coderd** behind LB using shared Postgres for API/UI scale; (b) **external provisioner daemons** (CE-supported) for build scale; (c) for geo relay, a **DERP/WireGuard relay mesh** as the OSS stand-in for proxies if `wsproxy` is unavailable on CE. The writing-plans phase will confirm per-capability CE availability for the pinned Coder version and pick the substitute where needed. This keeps the legal boundary in index §3 intact (no license bypass).

## 6. Security & RBAC

- Provisioner keys are **org-scoped**, stored in OpenBao, rotated; a leaked key can only build for its org.
- Workspace-proxy tokens are unique per proxy; compromise is contained to relay (no control-plane authority).
- Postgres creds via ESO; backups encrypted (object-lock target, see Velero/S6 immutability).
- LB enforces TLS 1.2+; internal mTLS between coderd and proxies/provisioners where supported.

## 7. Observability

- Metrics → SigNoz: coderd request rate/latency/errors per replica; provisioner queue depth + build duration; proxy health/latency; PG replication lag.
- Dashboards: "build start p95", "queue depth vs pool size", "replica availability", "region latency".
- Alerts: PG replication lag, queue depth > pool, proxy unreachable, PDB at floor.

## 8. Edition

| Capability | Community | Enterprise |
|-----------|-----------|-----------|
| Single coderd + local provisioners | ✅ | ✅ |
| Multi-replica coderd + PDB | ➖ | ✅ |
| Postgres HA + PITR | basic backup | ✅ HA + PITR |
| External provisioner pool + HPA | ➖ | ✅ |
| Regional workspace proxies / DERP mesh | ➖ | ✅ |

## 9. Acceptance criteria

- [ ] Killing one coderd replica causes no user-visible API/UI downtime.
- [ ] Postgres primary failover completes automatically; workspaces remain reachable.
- [ ] Build throughput scales with provisioner HPA under load; build-start p95 stays within target with warm plugin cache.
- [ ] A developer in a second region connects via the regional proxy at lower latency than via core.
- [ ] PG PITR restore validated in a drill (ties to Velero/S6).

## 10. Traceability

PP-12, PP-13, PP-14 (catalog CF-aligned scale). **Depends on:** CloudNativePG/managed PG, Cilium, cert-manager, OpenBao/ESO, Velero (backups). **Supports:** S8 (proxy connect), S6 (quota sizing), S1/S2 (pod capacity). **Cross-ref:** Coder Validated Architectures (2K users), stack-design.

---

*Self-review: sizing anchored to Coder CVA 2K-users; HA/provisioner/proxy boundaries separated; CE licensing caveat + OSS substitutes stated explicitly to preserve the no-bypass boundary; failover paths defined. No silent TBDs (CE-availability confirmation deferred to writing-plans with named substitutes).*
