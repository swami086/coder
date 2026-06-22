# Forge SigNoz Dashboards

Pre-built dashboard definitions for the Forge distro. Import into SigNoz.

## Dashboards

| File | Purpose |
|------|---------|
| `forge-ai-gateway.json` | AI Gateway — requests, tokens, cost, budget blocks, MCP denials |
| `forge-agent-firewall.json` | Agent Firewall — egress allow/deny rates, top denied hosts |

## Import

In SigNoz: Dashboards → New Dashboard → Import JSON → paste file content.

## Metrics (emitted by forge components)

| Metric | Component | Description |
|--------|-----------|-------------|
| `forge_ai_requests_total` | forge-aibridge-shim | LLM requests routed through gateway |
| `forge_ai_tokens_total` | forge-aibridge-shim | Token usage (labels: direction=input/output) |
| `forge_ai_cost_usd_total` | forge-aibridge-shim | Cumulative USD cost |
| `forge_ai_budget_block_total` | forge-aibridge-shim | Requests blocked by budget gate |
| `forge_ai_mcp_denied_total` | coderd/aibridged | MCP policy denials |
| `forge_boundary_decisions_total` | forge-boundary-proxy | Egress allow/deny decisions |
