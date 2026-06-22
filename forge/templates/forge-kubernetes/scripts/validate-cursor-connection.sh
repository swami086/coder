#!/usr/bin/env bash
# validate-cursor-connection.sh: Validates the Cursor Remote-SSH connection
# path for a Forge workspace. Checks prerequisites, SSH connectivity,
# workspace agent health, and AI Gateway accessibility.
#
# Usage: bash validate-cursor-connection.sh [workspace-name] [coder-url]
#
# Prerequisites:
#   - coder CLI installed and authenticated
#   - Cursor desktop installed
#   - SSH key configured for Coder

set -euo pipefail

WORKSPACE="${1:-}"
CODER_URL="${2:-${CODER_URL:-}}"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

pass() { echo -e "${GREEN}PASS${NC}: $*"; }
warn() { echo -e "${YELLOW}WARN${NC}: $*"; }
fail() { echo -e "${RED}FAIL${NC}: $*"; }
info() { echo "INFO: $*"; }

echo "=== Forge Cursor Connection Validator ==="
echo ""

# ── 1. Check coder CLI ───────────────────────────────────────────────────────
if command -v coder &>/dev/null; then
  CODER_VERSION=$(coder version 2>/dev/null | head -1 || echo "unknown")
  pass "coder CLI found: $CODER_VERSION"
else
  fail "coder CLI not found. Install from: https://coder.com/docs/install"
  exit 1
fi

# ── 2. Check coder authentication ────────────────────────────────────────────
if coder whoami &>/dev/null; then
  CODER_USER=$(coder whoami 2>/dev/null | grep -m1 "Username" | awk '{print $2}' || echo "unknown")
  pass "Authenticated as: $CODER_USER"
else
  fail "Not authenticated. Run: coder login $CODER_URL"
  exit 1
fi

# ── 3. Check SSH config ───────────────────────────────────────────────────────
SSH_CONFIG="$HOME/.ssh/config"
if [[ -f "$SSH_CONFIG" ]] && grep -q "Host coder\." "$SSH_CONFIG" 2>/dev/null; then
  pass "SSH config contains Coder host entries"
elif coder config-ssh --dry-run &>/dev/null; then
  warn "SSH config not yet set up. Run: coder config-ssh"
else
  warn "Could not check SSH config"
fi

# ── 4. Check workspace ────────────────────────────────────────────────────────
if [[ -z "$WORKSPACE" ]]; then
  info "No workspace specified. Listing available workspaces:"
  coder ls 2>/dev/null || warn "Could not list workspaces"
else
  info "Checking workspace: $WORKSPACE"
  WORKSPACE_STATUS=$(coder ls 2>/dev/null | grep "$WORKSPACE" | awk '{print $2}' || echo "unknown")

  if [[ "$WORKSPACE_STATUS" == "Running" ]]; then
    pass "Workspace '$WORKSPACE' is running"
  elif [[ "$WORKSPACE_STATUS" == "Stopped" ]]; then
    warn "Workspace '$WORKSPACE' is stopped. Start with: coder start $WORKSPACE"
  else
    warn "Workspace '$WORKSPACE' status: $WORKSPACE_STATUS"
  fi

  # ── 5. Test SSH connectivity ────────────────────────────────────────────────
  info "Testing SSH to workspace (5s timeout)..."
  if ssh -o ConnectTimeout=5 -o StrictHostKeyChecking=no \
         "coder.${WORKSPACE}" "echo ssh-ok" 2>/dev/null | grep -q "ssh-ok"; then
    pass "SSH connection to $WORKSPACE successful"
  else
    fail "SSH connection to $WORKSPACE failed"
    info "Try: coder config-ssh && ssh coder.$WORKSPACE"
  fi

  # ── 6. Check AI Gateway env vars ────────────────────────────────────────────
  info "Checking AI Gateway environment in workspace..."
  OPENAI_URL=$(ssh -o ConnectTimeout=5 -o StrictHostKeyChecking=no \
                   "coder.${WORKSPACE}" "echo \$OPENAI_BASE_URL" 2>/dev/null || echo "")
  if [[ -n "$OPENAI_URL" ]]; then
    pass "OPENAI_BASE_URL configured: $OPENAI_URL"
  else
    warn "OPENAI_BASE_URL not set. AI mode may not be enabled for this workspace."
  fi

  # ── 7. Check boundary proxy ──────────────────────────────────────────────────
  HTTP_PROXY_VAL=$(ssh -o ConnectTimeout=5 -o StrictHostKeyChecking=no \
                       "coder.${WORKSPACE}" "echo \$HTTP_PROXY" 2>/dev/null || echo "")
  if [[ -n "$HTTP_PROXY_VAL" ]]; then
    pass "HTTP_PROXY configured: $HTTP_PROXY_VAL"
  else
    warn "HTTP_PROXY not set. Boundary proxy may not be active."
  fi
fi

# ── 8. Cursor desktop check ────────────────────────────────────────────────────
if [[ "$OSTYPE" == "darwin"* ]]; then
  if [[ -d "/Applications/Cursor.app" ]]; then
    pass "Cursor.app found in /Applications"
  else
    warn "Cursor.app not found. Download from: https://cursor.com"
  fi
elif command -v cursor &>/dev/null; then
  pass "cursor command found on PATH"
fi

echo ""
echo "=== Validation complete ==="
echo ""
echo "To open this workspace in Cursor:"
echo "  1. Run: coder config-ssh"
echo "  2. In Cursor: File → Open Remote → SSH → coder.${WORKSPACE:-<workspace-name>}"
echo "  3. Or use Coder Desktop for automatic connection management"
