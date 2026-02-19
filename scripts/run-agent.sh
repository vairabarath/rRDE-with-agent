#!/usr/bin/env bash
set -euo pipefail

# Runtime selector for controlled cutover testing.
# Usage:
#   AGENT_RUNTIME=go   scripts/run-agent.sh
#   AGENT_RUNTIME=rust scripts/run-agent.sh
# Default runtime is now rust. Use AGENT_RUNTIME=go for rollback.

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RUNTIME="${AGENT_RUNTIME:-rust}"

GO_CONFIG="${GO_AGENT_CONFIG:-$ROOT_DIR/agent/config.yaml}"
RUST_CONFIG="${RUST_AGENT_CONFIG:-$ROOT_DIR/agent-rs/config.example.json}"

echo "=========================================="
echo "ZTNA Agent Runtime Selector"
echo "Runtime: ${RUNTIME}"
echo "=========================================="

case "$RUNTIME" in
  go)
    echo "Starting Go agent with config: $GO_CONFIG"
    cd "$ROOT_DIR/agent"
    exec go run . -config "$GO_CONFIG"
    ;;
  rust)
    echo "Starting Rust agent with config: $RUST_CONFIG"
    cd "$ROOT_DIR/agent-rs"
    export ZTNA_AGENT_RS_CONFIG="$RUST_CONFIG"
    exec cargo run --offline
    ;;
  *)
    echo "Unsupported AGENT_RUNTIME: $RUNTIME"
    echo "Valid values: go | rust"
    exit 1
    ;;
esac
