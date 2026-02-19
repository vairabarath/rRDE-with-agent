# Phase 6 UI Runbook (Primary Operator Path)

This runbook defines the manual local workflow using the unified Controller UI.

## Prerequisites

1. Controller running:
   - gRPC: `:50051`
   - HTTP API: `:8080`
2. Connector running and connected to controller.
3. At least one agent runtime online.
4. Controller UI running (`RDE/controller-ui`).

## Start services

### Controller

```bash
cd controller
GOCACHE=/tmp/go-build go run . -config config.yaml
```

### Connector

```bash
cd RDE/rde-connector
CONNECTOR_ID=connector.local \
CONNECTOR_CONTROLLER_ADDR=https://127.0.0.1:50051 \
CONNECTOR_CONTROLLER_SERVER_NAME=controller.local \
CONNECTOR_CA_CERT=../../certs/ca/ca.crt \
CONNECTOR_CLIENT_CERT=../../certs/connector/connector.crt \
CONNECTOR_CLIENT_KEY=../../certs/connector/connector.key \
CONNECTOR_SERVER_CERT=../../certs/connector/connector.crt \
CONNECTOR_SERVER_KEY=../../certs/connector/connector.key \
CONNECTOR_AGENT_CLIENT_CA=../../certs/ca/ca.crt \
CONNECTOR_RELAY_MODE=grpc-agent \
cargo run --offline
```

### Agent (default runtime: Rust)

```bash
AGENT_RUNTIME=rust scripts/run-agent.sh
```

Optional local non-root test mode:

```bash
ZTNA_AGENT_RS_SKIP_SYSTEM=1 AGENT_RUNTIME=rust scripts/run-agent.sh
```

## Start UI

```bash
cd RDE/controller-ui
npm run dev
```

## RDE view workflow

1. Open `RDE` tab.
2. Enter CIDR and ports, click `Start Discovery`.
3. Open scan results.
4. For each discovered resource:
   - pick target agent
   - click `Protect` or `Unprotect`
5. Verify status transitions in table:
   - `DISCOVERED -> PROTECT_PENDING -> PROTECTED`
   - `PROTECTED -> UNPROTECT_PENDING -> DISCOVERED`

## Agents view workflow

1. Open `Agents` tab.
2. Verify agent is `ONLINE`.
3. Select agent.
4. Use actions:
   - `Ping Agent`
   - `Direct Protect`
   - `Direct Unprotect`
5. Verify command/policy tables update.

## Rollback runtime (if needed)

```bash
AGENT_RUNTIME=go scripts/run-agent.sh
```

## Notes

1. CLI remains available as a fallback path, but UI is now the default operator path.
2. Controller API base in UI is currently hardcoded to `http://localhost:8080` (`RDE/controller-ui/src/App.jsx`).
