#!/usr/bin/env bash
set -euo pipefail

# Minimal parity test flow for connector-delivery path.
# Preconditions:
# - controller and connector are already running
# - at least one discovered resource exists
# - chosen agent_id is online
#
# Env vars:
#   CONTROLLER_API (default: http://127.0.0.1:8080)
#   AGENT_ID      (required)
#   RESOURCE_ID   (required)

API="${CONTROLLER_API:-http://127.0.0.1:8080}"
AGENT_ID="${AGENT_ID:-}"
RESOURCE_ID="${RESOURCE_ID:-}"

if [[ -z "$AGENT_ID" ]]; then
  echo "AGENT_ID is required"
  exit 1
fi

if [[ -z "$RESOURCE_ID" ]]; then
  echo "RESOURCE_ID is required"
  exit 1
fi

echo "=========================================="
echo "Phase 5 Parity Smoke Test"
echo "Controller API: $API"
echo "Agent ID:       $AGENT_ID"
echo "Resource ID:    $RESOURCE_ID"
echo "=========================================="

echo ""
echo "1) Protect via connector delivery"
PROTECT_RESP="$(curl -fsS -X POST "$API/api/resources/$RESOURCE_ID/protect" \
  -H 'Content-Type: application/json' \
  -d "{\"agent_id\":\"$AGENT_ID\",\"delivery_mode\":\"connector\"}")"
echo "$PROTECT_RESP"

echo ""
echo "2) Wait for command propagation"
sleep 3

echo ""
echo "3) Fetch resource status"
SCAN_ID="$(curl -fsS "$API/api/scans/list" | jq -r '.[0].ID // .[0].id // empty')"
if [[ -n "$SCAN_ID" ]]; then
  curl -fsS "$API/api/scans/$SCAN_ID/results" | jq -c ".[] | select((.id // .ID) == \"$RESOURCE_ID\")"
else
  echo "No scan id discovered from /api/scans/list (continuing)"
fi

echo ""
echo "4) Unprotect via connector delivery"
UNPROTECT_RESP="$(curl -fsS -X POST "$API/api/resources/$RESOURCE_ID/unprotect" \
  -H 'Content-Type: application/json' \
  -d "{\"delivery_mode\":\"connector\"}")"
echo "$UNPROTECT_RESP"

echo ""
echo "5) Done"
echo "Check controller + connector + agent logs for command status and parity signals."
