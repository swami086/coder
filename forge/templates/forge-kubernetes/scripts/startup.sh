#!/usr/bin/env bash
# startup.sh: Forge workspace initialization script.
# Runs inside the workspace container at agent startup.
#
# Environment variables read:
#   ATOMIC_TOKEN        - Injected from 'atomic-token' K8s Secret by ESO
#   ATOMIC_URL          - Atomic provenance API endpoint
#   AI_GATEWAY_URL      - Forge AI Gateway URL
#   CODER_SESSION_TOKEN - Set automatically by the Coder agent
#   AI_MODE             - "true" to enable AI instrumentation (fail-safe)
#   FORGE_EDITION       - "community" or "enterprise"

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

log() { echo "[forge-startup] $*" >&2; }

# ── Load OpenBao-injected credentials ────────────────────────────────────────
# The openbao-agent-init init container writes short-lived credentials here.
# Source the file so that FORGE_ATOMIC_TOKEN and any other secrets are available
# to subsequent steps without requiring static secrets in the pod spec.
if [ -f "/vault/secrets/forge-env" ]; then
  # shellcheck disable=SC1091
  set -a && source /vault/secrets/forge-env && set +a
  log "OpenBao credentials loaded from /vault/secrets/forge-env"
fi

# ── Install Atomic CLI ────────────────────────────────────────────────────────
# The atomic-cursor script ships alongside this startup.sh in the template.
ATOMIC_CURSOR_BIN="${SCRIPT_DIR}/atomic-cursor"
if [[ -f "${ATOMIC_CURSOR_BIN}" ]]; then
  chmod +x "${ATOMIC_CURSOR_BIN}"
  cp "${ATOMIC_CURSOR_BIN}" /usr/local/bin/atomic-cursor
  log "atomic-cursor installed to /usr/local/bin"
else
  log "WARN: atomic-cursor script not found at ${ATOMIC_CURSOR_BIN}"
fi

# ── Configure AI Gateway environment ─────────────────────────────────────────
if [[ -n "${AI_GATEWAY_URL:-}" ]]; then
  export OPENAI_BASE_URL="${AI_GATEWAY_URL}/v1"
  export ANTHROPIC_BASE_URL="${AI_GATEWAY_URL}/anthropic"
  log "AI Gateway configured: ${AI_GATEWAY_URL}"
fi

# ── AI mode gate ──────────────────────────────────────────────────────────────
# When AI_MODE=true the workspace MUST be properly instrumented.
# atomic-cursor install must succeed or the agent refuses to start.
if [[ "${AI_MODE:-false}" = "true" ]]; then
  set -e
  log "AI mode enabled: installing atomic-cursor hook"
  if ! atomic-cursor install --force; then
    log "ERROR: atomic-cursor hook installation failed. AI mode requires the hook."
    exit 1
  fi
  log "atomic-cursor hook installed successfully"
  set +e
fi

log "Forge workspace initialization complete (edition=${FORGE_EDITION:-community})"
