#!/usr/bin/env bash
# forge-command-hook.sh: Forge workspace command metadata logger.
# Source this file in your shell profile to enable audit logging.
# Only active when FORGE_SESSION_RECORDER=1 and FORGE_COMMAND_FIFO is set.
#
# Usage: source /usr/local/share/forge/bash_hook.sh

_forge_log_command() {
  local exit_code=$?
  # Only log when the FIFO is configured and the forge recorder is active.
  if [[ -z "${FORGE_COMMAND_FIFO:-}" ]] || [[ "${FORGE_SESSION_RECORDER:-}" != "1" ]]; then
    return
  fi
  # Extract the command binary name (first token) from BASH_COMMAND.
  local cmd_binary
  cmd_binary="$(echo "${BASH_COMMAND}" | awk '{print $1}')"
  # Skip forge internals and empty commands.
  [[ -z "${cmd_binary}" ]] && return
  [[ "${cmd_binary}" == "_forge_log_command" ]] && return

  local payload
  payload="$(printf '{"cmd":"%s","exit":%d,"cwd":"%s","shell":"bash","workspace_id":"%s"}' \
    "${cmd_binary}" "${exit_code}" "$(pwd)" "${FORGE_WORKSPACE_ID:-}")"

  # Write to FIFO non-blocking; skip if the FIFO is full or missing.
  if [[ -p "${FORGE_COMMAND_FIFO}" ]]; then
    echo "${payload}" >> "${FORGE_COMMAND_FIFO}" 2>/dev/null || true
  fi
}

# Register the DEBUG trap only when running in an interactive shell.
if [[ $- == *i* ]]; then
  trap '_forge_log_command' DEBUG
fi
