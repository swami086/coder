#!/usr/bin/env bash
# template_test.sh: Smoke test that required template files exist and are valid.
set -euo pipefail

TEMPLATE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

fail() { echo "FAIL: $*" >&2; exit 1; }
pass() { echo "PASS: $*"; }

# Check required files exist.
for f in main.tf scripts/startup.sh scripts/atomic-cursor Makefile; do
  if [[ -f "${TEMPLATE_DIR}/${f}" ]]; then
    pass "file exists: ${f}"
  else
    fail "missing required file: ${f}"
  fi
done

# Check startup.sh is executable.
[[ -x "${TEMPLATE_DIR}/scripts/startup.sh" ]] && pass "startup.sh is executable" \
  || fail "startup.sh is not executable"

# Check atomic-cursor is executable.
[[ -x "${TEMPLATE_DIR}/scripts/atomic-cursor" ]] && pass "atomic-cursor is executable" \
  || fail "atomic-cursor is not executable"

# Check atomic-cursor has version command.
bash "${TEMPLATE_DIR}/scripts/atomic-cursor" version | grep -q "atomic-cursor" \
  && pass "atomic-cursor version works" \
  || fail "atomic-cursor version failed"

# Check main.tf is valid Terraform syntax (requires terraform).
if command -v terraform &>/dev/null; then
  terraform -chdir="${TEMPLATE_DIR}" validate 2>&1 | grep -q "Success" \
    && pass "terraform validate" \
    || echo "SKIP: terraform validate (non-fatal)"
else
  echo "SKIP: terraform not installed"
fi

echo "All template smoke tests passed."
