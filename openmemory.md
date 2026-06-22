# Coder OSS — OpenMemory Guide

## Overview
Forge parity project: reimplements Coder Premium/Enterprise features on Coder CE (OSS/AGPL) without a commercial license.

## Architecture
- Coder CE (AGPL-3.0) + Kubernetes
- forge/* packages: independent OSS components alongside Coder CE
- Seam strategy: wrap AGPL interfaces, inject via single flag-guarded call site

## Components Built (GA-1)
| Component | Package | Seam | Status |
|-----------|---------|------|--------|
| S1 AI Gateway | forge/aibridge/ | aibridge/recorder.Recorder | In Progress |
| S2 Agent Firewall | forge/boundary/ | boundarylogproxy.Reporter | In Progress |
| S5 Audit | forge/audit/ | coderd/audit.Auditor | In Progress |
| S4 Identity | forge/identity/ | coderd/idpsync + rbac/rolestore | In Progress |
| S8 Template | forge/templates/forge-kubernetes/ | coder_agent.main startup_script | In Progress |

## Patterns
- Feature flags: env vars (FORGE_AIBRIDGE=1, FORGE_AUDIT=1, FORGE_BOUNDARY_SIEM=...)
- No secrets in code: ESO secretKeyRef in Helm values
- Best-effort sinks: transport errors swallowed+logged, never fail the primary path
- Fail-closed for budget: FORGE_AI_BUDGET_ENFORCE=1 blocks over-budget requests

## Helm Overlays (deploy/helm/forge-coder/)
| File | Sprint | Purpose |
|------|--------|---------|
| values-aibridge.yaml | S1 | AI Bridge env vars + MCP policy volume |
| values-boundary.yaml | S2 | Boundary SIEM/Wazuh env vars |
| values-audit.yaml | S5 | Audit OTLP/Wazuh/WORM env vars |
| templates/cilium-default-deny.yaml | S2 | Cilium egress deny policy template |
| audit_test.sh | S5 | TDD shell validator for audit values |

## User Defined Namespaces
- forge-s1: AI Gateway (aibridge recorder, MCP policy)
- forge-s2: Agent Firewall (boundary TeeReporter, Cilium policy)
- forge-s4: Identity & Access (Keycloak bridge, custom roles)
- forge-s5: Audit & Governance (ForgeAuditor, SIEM/WORM backends)
- forge-s8: Default Template (Cursor entry, atomic-cursor hook)
