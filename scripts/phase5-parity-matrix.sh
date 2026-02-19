#!/usr/bin/env bash
set -euo pipefail

# Phase 5 parity matrix runner.
# Runs parity for one runtime (go|rust) or both (default: both).
#
# Preconditions:
# - controller + connector already running
# - this script runs from repo root
#
# Env vars:
#   CONTROLLER_API        default: http://127.0.0.1:8080
#   AGENT_RUNTIME_MODE    go|rust|both (or first CLI arg)
#   GO_AGENT_CONFIG       optional, passed to scripts/run-agent.sh
#   RUST_AGENT_CONFIG     optional, passed to scripts/run-agent.sh
#   RUST_SKIP_SYSTEM      default: 1 (sets ZTNA_AGENT_RS_SKIP_SYSTEM for rust runtime)
#   SCAN_CIDR             default: 127.0.0.1/32
#   SCAN_PORTS            default: 9443
#   WAIT_TIMEOUT_SEC      default: 30
#
# Note:
# - Go runtime usually requires root privileges due to TUN/firewall operations.

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
API="${CONTROLLER_API:-http://127.0.0.1:8080}"
MODE="${1:-${AGENT_RUNTIME_MODE:-both}}"
SCAN_CIDR="${SCAN_CIDR:-127.0.0.1/32}"
SCAN_PORTS="${SCAN_PORTS:-9443}"
WAIT_TIMEOUT_SEC="${WAIT_TIMEOUT_SEC:-30}"
RUST_SKIP_SYSTEM="${RUST_SKIP_SYSTEM:-1}"
LOG_DIR="${PARITY_LOG_DIR:-$ROOT_DIR/.tmp/parity-logs}"

mkdir -p "$LOG_DIR"

LAST_SCAN_ID=""
LAST_RESOURCE_ID=""
LAST_AGENT_ID=""

extract_first_id() {
  sed -n 's/.*"ID":"\([^"]*\)".*/\1/p' | head -n1
}

wait_for_agent_id() {
  local elapsed=0
  local agent_id=""
  while [[ "$elapsed" -lt "$WAIT_TIMEOUT_SEC" ]]; do
    agent_id="$(curl -sS "$API/api/agents" | extract_first_id || true)"
    if [[ -n "$agent_id" ]]; then
      echo "$agent_id"
      return 0
    fi
    sleep 1
    elapsed=$((elapsed + 1))
  done
  return 1
}

run_scan_and_pick_resource() {
  local scan_resp scan_id results resource_id
  scan_resp="$(curl -sS -X POST "$API/api/scans" \
    -H 'Content-Type: application/json' \
    -d "{\"cidrs\":[\"$SCAN_CIDR\"],\"ports\":[$SCAN_PORTS],\"max_hosts\":8,\"timeout_sec\":2,\"rate_limit\":50}")"
  scan_id="$(printf '%s' "$scan_resp" | extract_first_id || true)"
  if [[ -z "$scan_id" ]]; then
    echo "failed: could not parse scan id from response: $scan_resp" >&2
    return 1
  fi

  sleep 2
  results="$(curl -sS "$API/api/scans/$scan_id/results")"
  resource_id="$(printf '%s' "$results" | extract_first_id || true)"
  if [[ -z "$resource_id" ]]; then
    echo "failed: could not parse resource id from results: $results" >&2
    return 1
  fi

  LAST_SCAN_ID="$scan_id"
  LAST_RESOURCE_ID="$resource_id"
}

run_protect_unprotect() {
  local runtime="$1"
  local agent_id="$2"
  local protect_resp after_protect unprotect_resp final_state

  protect_resp="$(curl -sS -X POST "$API/api/resources/$LAST_RESOURCE_ID/protect" \
    -H 'Content-Type: application/json' \
    -d "{\"agent_id\":\"$agent_id\",\"delivery_mode\":\"connector\"}")"
  sleep 1
  after_protect="$(curl -sS "$API/api/scans/$LAST_SCAN_ID/results")"

  unprotect_resp="$(curl -sS -X POST "$API/api/resources/$LAST_RESOURCE_ID/unprotect" \
    -H 'Content-Type: application/json' \
    -d '{"delivery_mode":"connector"}')"
  sleep 1
  final_state="$(curl -sS "$API/api/scans/$LAST_SCAN_ID/results")"

  echo ""
  echo "----- ${runtime^^} EVIDENCE -----"
  echo "scan_id=$LAST_SCAN_ID"
  echo "resource_id=$LAST_RESOURCE_ID"
  echo "agent_id=$agent_id"
  echo "protect_resp=$protect_resp"
  echo "after_protect=$after_protect"
  echo "unprotect_resp=$unprotect_resp"
  echo "final_state=$final_state"
  echo "----- END ${runtime^^} -----"
}

run_runtime_case() {
  local runtime="$1"
  local pid=""
  local agent_id=""
  local log_file="$LOG_DIR/agent-runtime-${runtime}-$$.log"

  echo ""
  echo "=========================================="
  echo "Phase 5 Parity Runtime: $runtime"
  echo "Controller API: $API"
  echo "=========================================="

  if [[ "$runtime" == "go" && "${EUID:-$(id -u)}" -ne 0 ]]; then
    echo "go runtime skipped: requires root in this environment"
    return 2
  fi

  if [[ "$runtime" == "rust" ]]; then
    ZTNA_AGENT_RS_SKIP_SYSTEM="$RUST_SKIP_SYSTEM" AGENT_RUNTIME=rust \
      GO_AGENT_CONFIG="${GO_AGENT_CONFIG:-}" \
      RUST_AGENT_CONFIG="${RUST_AGENT_CONFIG:-}" \
      "$ROOT_DIR/scripts/run-agent.sh" >"$log_file" 2>&1 &
    pid=$!
  else
    AGENT_RUNTIME=go \
      GO_AGENT_CONFIG="${GO_AGENT_CONFIG:-}" \
      RUST_AGENT_CONFIG="${RUST_AGENT_CONFIG:-}" \
      "$ROOT_DIR/scripts/run-agent.sh" >"$log_file" 2>&1 &
    pid=$!
  fi

  trap '[[ -n "$pid" ]] && kill "$pid" >/dev/null 2>&1 || true' RETURN

  sleep 1
  if ! kill -0 "$pid" >/dev/null 2>&1; then
    echo "runtime $runtime failed: process exited immediately"
    echo "log tail:"
    tail -n 40 "$log_file" || true
    return 1
  fi

  if ! agent_id="$(wait_for_agent_id)"; then
    echo "runtime $runtime failed: agent did not appear via /api/agents within ${WAIT_TIMEOUT_SEC}s"
    echo "log tail:"
    tail -n 40 "$log_file" || true
    return 1
  fi
  LAST_AGENT_ID="$agent_id"

  run_scan_and_pick_resource
  run_protect_unprotect "$runtime" "$agent_id"

  kill "$pid" >/dev/null 2>&1 || true
  wait "$pid" >/dev/null 2>&1 || true
  trap - RETURN
}

echo "Phase 5 parity matrix mode: $MODE"
echo "API: $API"
echo "Scan target: $SCAN_CIDR ports=$SCAN_PORTS"

case "$MODE" in
  go)
    run_runtime_case go
    ;;
  rust)
    run_runtime_case rust
    ;;
  both)
    run_runtime_case go || true
    run_runtime_case rust
    ;;
  *)
    echo "invalid mode: $MODE (expected go|rust|both)" >&2
    exit 1
    ;;
esac

echo ""
echo "Phase 5 parity matrix complete."
