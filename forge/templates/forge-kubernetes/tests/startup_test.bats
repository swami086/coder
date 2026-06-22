#!/usr/bin/env bats
# Tests for startup.sh using BATS (Bash Automated Testing System).

setup() {
  # Create a temp workspace directory.
  TMPDIR="$(mktemp -d)"
  export TMPDIR
  SCRIPT_DIR="${TMPDIR}/scripts"
  mkdir -p "${SCRIPT_DIR}"
  cp "${BATS_TEST_DIRNAME}/../scripts/startup.sh" "${SCRIPT_DIR}/"
  cp "${BATS_TEST_DIRNAME}/../scripts/atomic-cursor" "${SCRIPT_DIR}/"
  chmod +x "${SCRIPT_DIR}/startup.sh" "${SCRIPT_DIR}/atomic-cursor"
}

teardown() {
  rm -rf "${TMPDIR}"
}

@test "startup completes without AI_MODE" {
  run bash "${SCRIPT_DIR}/startup.sh"
  [ "$status" -eq 0 ]
}

@test "startup sets OPENAI_BASE_URL when AI_GATEWAY_URL is set" {
  export AI_GATEWAY_URL="https://ai.example.com"
  run bash -c "source ${SCRIPT_DIR}/startup.sh && echo \$OPENAI_BASE_URL"
  [ "$status" -eq 0 ]
  [[ "$output" == *"https://ai.example.com/v1"* ]]
}

@test "atomic-cursor version command works" {
  run bash "${SCRIPT_DIR}/atomic-cursor" version
  [ "$status" -eq 0 ]
  [[ "$output" == *"atomic-cursor"* ]]
}

@test "atomic-cursor install creates binary in install dir" {
  export HOME="${TMPDIR}/home"
  mkdir -p "${HOME}"
  run bash "${SCRIPT_DIR}/atomic-cursor" install --force
  [ "$status" -eq 0 ]
  [ -f "${HOME}/.local/bin/atomic-cursor" ]
}

@test "atomic-cursor help does not exit with error" {
  run bash "${SCRIPT_DIR}/atomic-cursor" help
  [ "$status" -eq 0 ]
}
