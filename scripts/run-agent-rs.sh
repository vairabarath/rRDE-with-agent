#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ENV_FILE="${ZTNA_AGENT_RS_ENV_FILE:-$ROOT_DIR/scripts/env/agent-rs.env}"

if [[ -f "$ENV_FILE" ]]; then
  set -a
  # shellcheck source=/dev/null
  source "$ENV_FILE"
  set +a
fi

CONTROLLER_HOST="${CONTROLLER_HOST:-192.168.1.213}"
CONNECTOR_HOST="${CONNECTOR_HOST:-$CONTROLLER_HOST}"

AGENT_CONTROLLER_ADDR="${AGENT_CONTROLLER_ADDR:-https://$CONTROLLER_HOST:50051}"
AGENT_CONNECTOR_ADDR="${AGENT_CONNECTOR_ADDR:-https://$CONNECTOR_HOST:9443}"
AGENT_CONTROLLER_SERVER_NAME="${AGENT_CONTROLLER_SERVER_NAME:-controller.local}"
AGENT_CONNECTOR_SERVER_NAME="${AGENT_CONNECTOR_SERVER_NAME:-connector.local}"
AGENT_CERT_DIR="${AGENT_CERT_DIR:-/tmp/ztna-agent}"
AGENT_ID="${AGENT_ID:-agent-lan-1}"
AGENT_HOSTNAME="${AGENT_HOSTNAME:-$(hostname)}"
AGENT_VERSION="${AGENT_VERSION:-0.1.0}"
AGENT_TUN_NAME="${AGENT_TUN_NAME:-ztna0}"
AGENT_STATE_FILE="${AGENT_STATE_FILE:-/tmp/ztna-agent-state.json}"
AGENT_CONFIG_OUTPUT="${AGENT_CONFIG_OUTPUT:-/tmp/ztna-agent-config.generated.json}"

export ZTNA_ENROLL_TOKEN="${ZTNA_ENROLL_TOKEN:-ztna-dev-token}"
export ZTNA_AGENT_RS_SKIP_SYSTEM="${ZTNA_AGENT_RS_SKIP_SYSTEM:-0}"
export ZTNA_AGENT_RS_DRYRUN_SUCCESS="${ZTNA_AGENT_RS_DRYRUN_SUCCESS:-0}"

mkdir -p "$AGENT_CERT_DIR"

cat > "$AGENT_CONFIG_OUTPUT" <<EOF
{
  "controller": {
    "address": "$AGENT_CONTROLLER_ADDR",
    "server_name": "$AGENT_CONTROLLER_SERVER_NAME",
    "tls": {
      "ca_cert": "$AGENT_CERT_DIR/ca.crt",
      "client_cert": "$AGENT_CERT_DIR/agent.crt",
      "client_key": "$AGENT_CERT_DIR/agent.key"
    }
  },
  "connector": {
    "address": "$AGENT_CONNECTOR_ADDR",
    "server_name": "$AGENT_CONNECTOR_SERVER_NAME",
    "tls": {
      "ca_cert": "$AGENT_CERT_DIR/ca.crt",
      "client_cert": "$AGENT_CERT_DIR/agent.crt",
      "client_key": "$AGENT_CERT_DIR/agent.key"
    }
  },
  "agent": {
    "agent_id": "$AGENT_ID",
    "hostname": "$AGENT_HOSTNAME",
    "version": "$AGENT_VERSION",
    "tun_name": "$AGENT_TUN_NAME",
    "state_file": "$AGENT_STATE_FILE"
  }
}
EOF

export ZTNA_AGENT_RS_CONFIG="$AGENT_CONFIG_OUTPUT"

echo "=========================================="
echo "ZTNA Rust Agent Launcher"
echo "Controller gRPC: $AGENT_CONTROLLER_ADDR"
echo "Connector gRPC : $AGENT_CONNECTOR_ADDR"
echo "Agent ID       : $AGENT_ID"
echo "Cert dir       : $AGENT_CERT_DIR"
echo "Config file    : $AGENT_CONFIG_OUTPUT"
echo "Skip system    : $ZTNA_AGENT_RS_SKIP_SYSTEM"
echo "=========================================="

cd "$ROOT_DIR"
exec "$ROOT_DIR/bin/agent-rs"

