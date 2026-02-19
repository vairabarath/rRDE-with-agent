#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ENV_FILE="${ZTNA_CONTROLLER_ENV_FILE:-$ROOT_DIR/scripts/env/controller.env}"

if [[ -f "$ENV_FILE" ]]; then
  set -a
  # shellcheck source=/dev/null
  source "$ENV_FILE"
  set +a
fi

resolve_path() {
  local p="$1"
  if [[ "$p" = /* ]]; then
    echo "$p"
  else
    echo "$ROOT_DIR/$p"
  fi
}

export ZTNA_ENROLL_TOKEN="${ZTNA_ENROLL_TOKEN:-ztna-dev-token}"
CONTROLLER_CONFIG="$(resolve_path "${CONTROLLER_CONFIG:-controller/config.yaml}")"

echo "=========================================="
echo "ZTNA Controller Launcher"
echo "Config: $CONTROLLER_CONFIG"
echo "=========================================="

cd "$ROOT_DIR/controller"
exec "$ROOT_DIR/bin/ztna-controller" -config "$CONTROLLER_CONFIG"

