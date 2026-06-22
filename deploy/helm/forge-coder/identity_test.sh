#!/usr/bin/env bash
# TDD test: validates that forge-coder Helm template sets Coder OIDC env correctly.
# Asserts:
#   - CODER_OIDC_ISSUER_URL is set from Helm values
#   - OIDC client secret uses secretKeyRef (not plaintext)
#   - idpsync group/role/org field mappings are set
#   - No plaintext *_SECRET literal values

set -uo pipefail
PASS=0; FAIL=0
assert() { if eval "$2"; then echo "PASS: $1"; PASS=$((PASS+1)); else echo "FAIL: $1"; FAIL=$((FAIL+1)); fi; }

# These assertions use grep on a values template file
TMPL="values-identity.yaml"
assert "OIDC issuer URL present" "grep -q 'CODER_OIDC_ISSUER_URL' '$TMPL' 2>/dev/null || grep -q 'oidc.issuerUrl' '$TMPL' 2>/dev/null"
assert "No plaintext OIDC secret" "! grep -q 'CODER_OIDC_CLIENT_SECRET: [a-zA-Z0-9]' '$TMPL' 2>/dev/null"
assert "secretKeyRef present for secret" "grep -q 'secretKeyRef' '$TMPL' 2>/dev/null"
assert "OIDC group field mapping present" "grep -q 'CODER_OIDC_GROUP_FIELD' '$TMPL' 2>/dev/null"
assert "OIDC role field mapping present" "grep -q 'CODER_OIDC_ROLE_FIELD' '$TMPL' 2>/dev/null"
assert "OIDC org field mapping present" "grep -q 'CODER_OIDC_ORG_FIELD' '$TMPL' 2>/dev/null"

echo "Results: $PASS passed, $FAIL failed"
[ "$FAIL" -eq 0 ]
