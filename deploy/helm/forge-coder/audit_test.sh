#!/usr/bin/env bash
# TDD test: validates S5 audit Helm template values.
set -euo pipefail
PASS=0; FAIL=0
assert() { if eval "$2"; then echo "PASS: $1"; ((PASS++)); else echo "FAIL: $1"; ((FAIL++)); fi; }
TMPL="values-audit.yaml"
assert "FORGE_AUDIT env present" "grep -q 'FORGE_AUDIT' '$TMPL' 2>/dev/null"
assert "No plaintext SIEM secret" "! grep -qE 'FORGE_AUDIT_.*: [a-zA-Z0-9]{8}' '$TMPL' 2>/dev/null"
assert "secretKeyRef used for endpoints" "grep -q 'secretKeyRef' '$TMPL' 2>/dev/null"
assert "WORM bucket referenced" "grep -q 'FORGE_AUDIT_WORM' '$TMPL' 2>/dev/null"
echo "Results: $PASS passed, $FAIL failed"
[ "$FAIL" -eq 0 ]
