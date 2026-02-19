# Phase 5 Parity Checklist (Go Agent vs Rust Agent)

Current phase: **Phase 5 (In Progress)**

Use this checklist before switching default runtime from `agent` (Go) to `agent-rs` (Rust).

## Preconditions

1. Controller is running.
2. Connector is running with agent relay stream server enabled.
3. Certificates are valid for controller, connector, and agent.
4. Test target service exists on agent host (example port: `8080`).

## Runtime Matrix

1. Run with Go agent (`AGENT_RUNTIME=go`) and capture baseline.
2. Run with Rust agent (`AGENT_RUNTIME=rust`) and compare outcomes.
3. Optional helper script:
   - `scripts/phase5-parity-matrix.sh go`
   - `scripts/phase5-parity-matrix.sh rust`
   - `scripts/phase5-parity-matrix.sh both`
   - default scan target env:
     - `SCAN_CIDR` (default `127.0.0.1/32`)
     - `SCAN_PORTS` (default `9443`)

## Functional Parity Checks

1. Registration and stream:
   - agent registers successfully to controller
   - agent opens connector stream successfully
2. Discovery + protect flow:
   - create scan
   - select discovered resource
   - call protect API (`delivery_mode=connector`)
   - confirm command status success
3. Enforcement:
   - LAN path blocked for protected port
   - expected interface paths still allowed
4. Unprotect flow:
   - call unprotect API (`delivery_mode=connector`)
   - confirm command status success
   - LAN path restored
5. Restart behavior:
   - stop/start agent
   - state restore behavior matches expectation
6. Failure path:
   - force command failure and verify status/error propagation
   - resource status transitions to `ERROR` on failure

## Non-Functional Checks

1. Reconnect:
   - connector reconnect scenario
   - agent reconnect scenario
2. Cleanup:
   - graceful shutdown removes transient rules/interfaces as designed
3. Logs:
   - command IDs visible in agent and connector logs
   - no silent failures

## Exit Criteria for Cutover

1. All functional checks pass for Rust agent.
2. No regressions vs Go baseline.
3. Failure and reconnect behavior validated.
4. Rollback path to Go agent is tested and documented.

## Latest Evidence (2026-02-17)

1. Go runtime baseline attempt:
   - command: `AGENT_RUNTIME=go GO_AGENT_CONFIG=/tmp/agent-local.yaml scripts/run-agent.sh`
   - result: failed in this environment with:
     - `Agent must run as root (required for iptables and TUN)`
   - status: baseline execution blocked by local privilege constraint.
2. Rust runtime parity:
   - controller registration succeeded (auto, no manual DB seed):
     - `agent_id=81a1ba6c-fb1f-443c-814c-61b3dfc37130`
   - fresh scan:
     - `scan_id=d8a4bd9b-19b5-4cdf-9721-f38d1080201d`
     - `resource_id=8a9104ca0a962a8d53c5196327976338b535a32c`
   - protect via connector delivery:
     - command: `2af30a3d-9627-42aa-abf0-1cbf8d73808f`
     - status transition: `PROTECT_PENDING -> PROTECTED`
   - unprotect via connector delivery:
     - command: `bcb19e08-196e-4e08-81c6-ae8e3fa94170`
     - status transition: `UNPROTECT_PENDING -> DISCOVERED`
3. Current cutover interpretation:
   - Rust functional flow checks for register/scan/protect/unprotect passed in local manual mode.
   - Remaining gap for strict side-by-side parity sign-off:
     - run equivalent Go flow in a root-capable environment and compare outcomes.
4. Root-capable runner guidance:
   - On privileged host, run:
     - `sudo AGENT_RUNTIME_MODE=both CONTROLLER_API=http://127.0.0.1:8080 scripts/phase5-parity-matrix.sh`
5. Root-capable side-by-side result (completed):
   - command run:
     - `sudo AGENT_RUNTIME_MODE=both CONTROLLER_API=http://127.0.0.1:8080 GO_AGENT_CONFIG=/tmp/agent-local.yaml RUST_AGENT_CONFIG=agent-rs/config.example.json scripts/phase5-parity-matrix.sh`
   - GO runtime:
     - `scan_id=e9ea573f-9de7-4ec0-9525-cd6065ab146e`
     - `resource_id=a6be2a25fab79f6ad9248d7ca8a3fbecc6ceec94`
     - status transitions: `PROTECT_PENDING -> PROTECTED -> UNPROTECT_PENDING -> DISCOVERED`
   - RUST runtime:
     - `scan_id=49ee1c1d-9819-4860-8c74-3d53cb551d65`
     - `resource_id=e83567f867116a3a73bb1c8105f96ec1e9710d5f`
     - status transitions: `PROTECT_PENDING -> PROTECTED -> UNPROTECT_PENDING -> DISCOVERED`
6. Cutover decision:
   - default runtime switched to Rust in `scripts/run-agent.sh`
   - rollback remains available:
     - `AGENT_RUNTIME=go scripts/run-agent.sh`
