#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ENV_FILE="${ZTNA_CONNECTOR_ENV_FILE:-$ROOT_DIR/scripts/env/connector.env}"

if [[ -f "$ENV_FILE" ]]; then
  set -a
  # shellcheck source=/dev/null
  source "$ENV_FILE"
  set +a
fi

CONTROLLER_HOST="${CONTROLLER_HOST:-192.168.1.213}"
export ZTNA_ENROLL_TOKEN="${ZTNA_ENROLL_TOKEN:-ztna-dev-token}"
export CONNECTOR_FORCE_ENROLL="${CONNECTOR_FORCE_ENROLL:-1}"
export CONNECTOR_ID="${CONNECTOR_ID:-connector.local}"
export CONNECTOR_CONTROLLER_ADDR="${CONNECTOR_CONTROLLER_ADDR:-https://$CONTROLLER_HOST:50051}"
export CONNECTOR_CONTROLLER_API="${CONNECTOR_CONTROLLER_API:-http://$CONTROLLER_HOST:8080}"
export CONNECTOR_CONTROLLER_SERVER_NAME="${CONNECTOR_CONTROLLER_SERVER_NAME:-controller.local}"
export CONNECTOR_AGENT_LISTEN="${CONNECTOR_AGENT_LISTEN:-0.0.0.0:9443}"
export CONNECTOR_DYNAMIC_PROXY="${CONNECTOR_DYNAMIC_PROXY:-1}"
export CONNECTOR_RELAY_MODE="${CONNECTOR_RELAY_MODE:-grpc-agent}"
export CONNECTOR_TUN_MODE="${CONNECTOR_TUN_MODE:-0}"

CONNECTOR_CERT_DIR="${CONNECTOR_CERT_DIR:-/tmp/ztna-connector}"
mkdir -p "$CONNECTOR_CERT_DIR"
export CONNECTOR_CA_CERT="${CONNECTOR_CA_CERT:-$CONNECTOR_CERT_DIR/workspace-ca.crt}"
export CONNECTOR_CLIENT_CERT="${CONNECTOR_CLIENT_CERT:-$CONNECTOR_CERT_DIR/connector.crt}"
export CONNECTOR_CLIENT_KEY="${CONNECTOR_CLIENT_KEY:-$CONNECTOR_CERT_DIR/connector.key}"
export CONNECTOR_SERVER_CERT="${CONNECTOR_SERVER_CERT:-$CONNECTOR_CERT_DIR/connector.crt}"
export CONNECTOR_SERVER_KEY="${CONNECTOR_SERVER_KEY:-$CONNECTOR_CERT_DIR/connector.key}"
export CONNECTOR_AGENT_CLIENT_CA="${CONNECTOR_AGENT_CLIENT_CA:-$CONNECTOR_CERT_DIR/workspace-ca.crt}"

echo "=========================================="
echo "ZTNA Connector Launcher"
echo "Controller gRPC: $CONNECTOR_CONTROLLER_ADDR"
echo "Controller API : $CONNECTOR_CONTROLLER_API"
echo "Connector ID   : $CONNECTOR_ID"
echo "Cert dir       : $CONNECTOR_CERT_DIR"
echo "TUN mode       : $CONNECTOR_TUN_MODE"
echo "=========================================="

cd "$ROOT_DIR/connector"
exec "$ROOT_DIR/bin/connector"

