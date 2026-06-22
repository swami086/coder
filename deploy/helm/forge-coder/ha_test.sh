#!/usr/bin/env bash
# TDD: validates S3 HA Helm values
set -euo pipefail
PASS=0; FAIL=0
assert() { if eval "$2"; then echo "PASS: $1"; ((PASS++)); else echo "FAIL: $1"; ((FAIL++)); fi; }
TMPL="values-ha.yaml"
assert "replica count >= 3" "grep -q 'replicaCount: 3' '$TMPL' 2>/dev/null"
assert "PodDisruptionBudget enabled" "grep -q 'minAvailable: 2' '$TMPL' 2>/dev/null"
assert "External Postgres configured" "grep -q 'forge-postgres-rw' '$TMPL' 2>/dev/null"
assert "No plaintext password" "! grep -qE 'password: [a-zA-Z0-9]{8}' '$TMPL' 2>/dev/null"
assert "Provisioner autoscaling" "grep -q 'maxReplicas: 120' '$TMPL' 2>/dev/null"
echo "Results: $PASS passed, $FAIL failed"
[ "$FAIL" -eq 0 ]
