# ZTNA Unified Architecture Plan (Controller + RDE Connector + Agent)

## 1. Objective

This document is the complete phased plan to merge and evolve the current codebase into a single ZTNA platform with:

- One unified `controller` (single control plane and policy authority)
- One `rde-connector` runtime (resource discovery + command relay)
- One `agent` runtime (host enforcement/firewall)
- One unified `controller-ui` (RDE + Agent operations)
- Removal of duplicate controller logic and CLI dependency

This plan is written so work can continue tomorrow without losing context.

---

## 2. Current State (As-Is)

Two parallel stacks exist:

### Stack A: Agent control stack (root)

- `controller/` (Go, gRPC server + HTTP API)
- `agent/` (Go, mTLS gRPC client to controller; firewall/TUN enforcement)
- `proto/ztna.proto` (agent registration and command stream)
- `cli/` (Go CLI to call `/api/protect`, `/api/unprotect`, `/api/ping`, `/api/agents`)

### Stack B: Discovery stack (`RDE/`)

- `RDE/controller/` (Go, separate gRPC control plane + HTTP scan API)
- `RDE/rde-connector/` (Rust, discovery execution + scan reporting)
- `RDE/controller-ui/` (React UI for scans/results)
- `RDE/controller/proto/control.proto` and `RDE/rde-connector/proto/control.proto`

### Problem

- There are two controllers and two protocol definitions.
- Operator features are split between UI and CLI.
- Protect/unprotect control path and scan path are not unified.
- Future flow requires `controller -> connector -> agent`, which is not fully implemented end-to-end.

---

## 3. Target Architecture (To-Be)

## 3.1 Components

- `controller` (Go): certificate authority, identity enrollment, policy engine, orchestration, state store, API gateway.
- `rde-connector` (Rust): network discovery worker + relay for commands to agents.
- `agent` (Rust target): applies/removes firewall rules and enforces TUN-only access for protected resources.
- `controller-ui` (React): single operator UI for both discovery and agent/policy operations.

## 3.2 Control/Data Flows

### Discovery flow

1. Admin submits CIDR + ports in `controller-ui`.
2. UI calls controller REST API.
3. Controller sends scan command to selected connector over mTLS gRPC.
4. Connector executes scan, reports discovered resources.
5. Controller persists resources and exposes them to UI.

### Protect flow

1. Admin clicks Protect for a discovered resource in UI.
2. UI calls controller Protect API.
3. Controller validates policy + determines connector/agent path.
4. Controller sends protect command to connector.
5. Connector pushes protect command to agent over existing persistent mTLS stream.
6. Agent applies firewall rules and reports status on the same stream.
7. Connector relays status back to controller.
8. Controller updates policy/resource status and UI shows final state.

### Auth/Enrollment flow

- Connector enrollment:
  - connector -> controller enrollment -> certificate issued -> connector establishes persistent mTLS gRPC stream with controller
- Agent enrollment:
  - agent -> controller enrollment -> certificate issued
  - agent uses issued cert to establish persistent bidirectional mTLS gRPC stream to connector

### Final directional communication model

- Downstream: `controller -> connector -> agent`
- Upstream: `agent -> connector -> controller`
- Connector-agent connection initiator: `agent` (connector does not dial agent)

---

## 4. Non-Functional Requirements

- mTLS everywhere for component-to-component channels.
- Certificate issuance, rotation readiness, and revocation support.
- Persistent bidirectional gRPC streams for low-latency commanding.
- Idempotent protect/unprotect operations.
- Durable state for scans, resources, commands, and policies.
- Observable system: audit logs, health endpoints, and command tracing.
- Zero-trust principle: protected services reachable only through TUN path.

---

## 5. Phase Plan (Detailed)

## Phase 0: Baseline, Scope Lock, and Safety Net

### Goal

Freeze scope and establish migration-safe baseline.

### Tasks

1. Freeze current behavior of:
   - root `controller` APIs
   - root `agent` protect/unprotect behavior
   - `RDE` scan workflow
2. Record all currently used ports, cert paths, and hardcoded values.
3. Add migration feature flags:
   - `ENABLE_UNIFIED_PROTO`
   - `ENABLE_CONNECTOR_RELAY`
   - `ENABLE_RUST_AGENT`
   - `ENABLE_UI_PROTECT`
4. Define compatibility window where old paths still work.
5. Capture current manual runbooks (startup sequence, cert generation scripts).

### Deliverables

- Architecture decision record (`ADR`) for unified direction.
- Inventory of current endpoints/protos/services.
- Risk register and rollback approach.

### Acceptance Criteria

- Team agrees on single-controller strategy (root `controller` canonical).
- No code removed yet; only visibility and guardrails added.

---

## Phase 1: Unified Contract (Proto + IDs + State Model)

### Goal

Replace split protocol definitions with one canonical control contract.

### Tasks

1. Create a unified proto package (single source of truth) including:
   - Connector registration + heartbeat
   - Scan command + scan report
   - Protect/unprotect relay command + execution result
   - Agent execution status stream (through connector)
   - Enrollment and cert issuance RPCs (or separate enrollment service proto)
2. Define canonical identifiers:
   - `connector_id`, `agent_id`, `scan_id`, `resource_id`, `policy_id`, `command_id`
3. Define status enums:
   - Scan: `PENDING`, `RUNNING`, `COMPLETED`, `FAILED`
   - Resource: `DISCOVERED`, `PROTECT_PENDING`, `PROTECTED`, `UNPROTECT_PENDING`, `ERROR`
   - Command: `QUEUED`, `SENT`, `ACKED`, `SUCCESS`, `FAILED`, `TIMEOUT`
4. Generate Go and Rust stubs from the same proto source.
5. Document compatibility mapping from old messages to new messages.

### Deliverables

- Canonical `.proto` files.
- Generated bindings in Go and Rust.
- Mapping doc from `ztna.proto` + `control.proto` to unified contract.

### Acceptance Criteria

- Both controller and connector compile against the same proto contract.
- No hardcoded message translation hacks left in runtime paths.

---

## Phase 2: Controller Consolidation (Merge Two Controllers into One)

### Goal

Move all discovery control logic into root `controller` and retire `RDE/controller`.

### Tasks

1. Port scan APIs from `RDE/controller` into root `controller` HTTP server:
   - `POST /api/scans`
   - `GET /api/scans`
   - `GET /api/scans/{id}/results`
2. Implement connector registry in root `controller` stream manager:
   - track active connectors, last heartbeat, capabilities, version
3. Remove hardcoded connector usage (`connector-A`) and implement selection strategy:
   - default strategy: first healthy connector
   - future strategy: proximity/load-aware selection
4. Persist scan requests/results in root controller DB.
5. Add timeout and failure management for scans.
6. Keep current agent command APIs in place during transition.

### Deliverables

- Root `controller` provides both agent APIs and scan APIs.
- Connector stream support added in root controller.
- `RDE/controller` marked deprecated.

### Acceptance Criteria

- UI scan feature works entirely via root controller.
- No runtime dependency on `RDE/controller` for scanning.

---

## Phase 3: Data Model Unification (DB Schema + Repositories)

### Goal

Create complete persistent state model for discovery and protection lifecycles.

### Tasks

1. Add/extend DB tables:
   - `connectors`
   - `scans`
   - `discovered_resources`
   - `policies` (if needed extend existing)
   - `commands` (if needed extend existing)
   - `audit_logs`
2. Add relationships:
   - resource belongs to scan
   - resource mapped to connector and candidate agent
   - policy references resource and agent
   - command references policy/resource
3. Add indexes for:
   - scan status lookups
   - resource state filtering
   - policy active state by agent+port
4. Add repository methods + transactions for state transitions.
5. Add migration scripts with safe forward-only behavior.

### Deliverables

- SQL migration files.
- Repository methods and unit tests.

### Acceptance Criteria

- Scan and protect states survive restart.
- Duplicate protect requests are safely idempotent.

---

## Phase 4: Connector Evolution (Discovery + Relay)

### Goal

Enhance `rde-connector` from discovery-only worker to discovery + relay node.

### Tasks

1. Keep current discovery engine and policy validation logic.
2. Add connector command handler for:
   - protect resource
   - unprotect resource
   - ping/test agent path
3. Add connector-side server for agent-initiated mTLS stream:
   - agents dial connector and maintain persistent bidirectional streams
   - maintain `agent_id -> stream` session map
   - route commands by `agent_id` over existing streams
4. Add relay acknowledgements:
   - immediate ack on receipt
   - final execution status from agent
5. Ensure connector forwards structured status back to controller.
6. Add retry/backoff rules for transient disconnects (agent reconnects + stale session eviction).

### Deliverables

- New relay modules in `RDE/rde-connector/src`.
- End-to-end command correlation using `command_id`.

### Acceptance Criteria

- Controller can send protect command to connector and receive final status.
- Connector reconnects to controller without losing command integrity.

---

## Phase 5: Agent in Rust (Feature Parity then Switch)

### Goal

Recreate `@agent` functionality in Rust and make it the default after parity.

### Tasks

1. Implement Rust agent modules:
   - enrollment client (controller cert flow)
   - connector session client (agent-initiated persistent stream)
   - firewall enforcer (protect/unprotect)
   - TUN manager integration
   - local state persistence and restore
2. Map existing Go behavior exactly:
   - protect rule semantics
   - unprotect rollback
   - cleanup on shutdown
3. Add status reporting model compatible with unified proto.
4. Run side-by-side validation with Go agent in lab environment.
5. Cutover using feature flag `ENABLE_RUST_AGENT`.

### Deliverables

- Rust agent crate with runnable binary and config.
- Migration runbook from Go agent to Rust agent.

### Acceptance Criteria

- Rust agent passes all protect/unprotect and restart-resume tests.
- Go agent can be disabled without functional loss.

---

## Phase 6: UI Consolidation and CLI Retirement

### Goal

Make `RDE/controller-ui` the single operator plane and move CLI operations to UI.

### Tasks

1. Extend UI with two primary sections:
   - `RDE` page (scan/scan history/resource list)
   - `Agents` page (agent list/status/policies/command actions)
2. Add protect/unprotect actions directly on discovered resources.
3. Add command status timeline in UI:
   - queued -> sent -> acked -> success/failed
4. Add filter/search:
   - by connector
   - by agent
   - by resource state
5. Integrate all existing CLI features:
   - list agents
   - agent detail
   - protect/unprotect
   - ping
6. Keep CLI only for fallback until UI reaches parity.
7. Remove or archive `cli/` after parity confirmation.

### Deliverables

- Unified UI routes and components.
- API client layer in UI for all operations.
- CLI deprecation note.

### Acceptance Criteria

- Admin can complete full scan-to-protect workflow from UI only.
- CLI no longer required for normal operations.

---

## Phase 7: Certificate and Identity Hardening

### Goal

Formalize production-grade trust model and enrollment lifecycle.

### Tasks

1. Define PKI hierarchy and certificate profiles by role:
   - controller cert
   - connector cert
   - agent cert
2. Enforce SAN/CN role validation at each endpoint.
3. Add cert expiration monitoring and rotation process.
4. Add cert revocation handling (CRL or denylist strategy).
5. Secure private key storage expectations (filesystem permissions/secret store).
6. Audit every enrollment and trust decision.

### Deliverables

- PKI policy document.
- Enrollment/rotation scripts.
- Certificate validation tests.

### Acceptance Criteria

- Only valid role-bound certs can connect.
- Rotation and reconnect path tested without downtime.

---

## Phase 8: Reliability, Observability, and Operations

### Goal

Prepare for stable day-2 operation.

### Tasks

1. Add health/readiness endpoints for all services.
2. Add metrics:
   - active connectors/agents
   - command latency
   - scan duration
   - protect success rate
3. Add structured logs with correlation IDs (`scan_id`, `command_id`, `policy_id`).
4. Add watchdog logic:
   - mark stale connectors offline
   - handle stream dead sessions
5. Define retry policy and dead-letter behavior for failed commands.
6. Add operational dashboards and alert thresholds.

### Deliverables

- Metrics and logging integration.
- Runbooks for common incidents.

### Acceptance Criteria

- Operators can diagnose failures with IDs and logs quickly.
- System recovers predictably from disconnects.

---

## Phase 9: Testing, Staging, and Rollout

### Goal

Safely move to production-ready unified platform.

### Test Matrix

1. Connector registration and stream persistence
2. Agent enrollment and connector session establishment
3. Scan lifecycle end-to-end
4. Protect/unprotect lifecycle end-to-end
5. Failure cases:
   - connector down
   - agent down
   - command timeout
   - invalid cert
6. Reconnect/resume behavior after restart
7. Idempotency under repeated API calls

### Rollout Stages

1. Stage A: Unified controller + discovery merged, old agent path unchanged
2. Stage B: Connector relay protect path enabled for subset
3. Stage C: Rust agent default in pilot
4. Stage D: Full cutover, CLI retired, old controller removed

### Deliverables

- Integration test suite and pass report.
- Rollout checklist and rollback checklist.

### Acceptance Criteria

- All critical E2E tests pass in staging.
- Rollback path validated for each stage.

---

## 6. API Plan (Controller HTTP)

Minimum endpoints for unified UI:

- `POST /api/scans`
- `GET /api/scans`
- `GET /api/scans/{scan_id}`
- `GET /api/scans/{scan_id}/resources`
- `POST /api/resources/{resource_id}/protect`
- `POST /api/resources/{resource_id}/unprotect`
- `GET /api/connectors`
- `GET /api/agents`
- `GET /api/agents/{agent_id}`
- `POST /api/agents/{agent_id}/ping`
- `GET /api/commands/{command_id}`
- `GET /api/policies`

Response contracts should always include IDs + state + timestamps for UI polling and timeline rendering.

---

## 7. Command and State Transition Rules

## Protect transition

1. Resource `DISCOVERED`
2. API request accepted -> `PROTECT_PENDING`
3. Controller creates command `QUEUED` -> `SENT`
4. Connector ack -> `ACKED`
5. Agent success -> resource `PROTECTED`, policy `ACTIVE`, command `SUCCESS`
6. Agent failure -> resource `ERROR`, command `FAILED`, error reason persisted

## Unprotect transition

1. Resource `PROTECTED`
2. API request accepted -> `UNPROTECT_PENDING`
3. Command lifecycle same as above
4. Success -> resource `DISCOVERED`, policy `REMOVED`, command `SUCCESS`
5. Failure -> remain protected or error state based on execution result; explicit operator message

---

## 8. Mapping Existing Code to New Ownership

- Keep as base:
  - `controller/` (primary server, DB, agent command model)
  - `RDE/rde-connector/` (discovery engine in Rust)
  - `RDE/controller-ui/` (base UI)
- Migrate into root controller:
  - scan HTTP handlers from `RDE/controller/http.go`
  - connector stream behavior from `RDE/controller/main.go`
- Deprecate/remove:
  - `RDE/controller/` (duplicate control plane)
  - `cli/` (after UI parity)
- Recreate:
  - root `agent` as Rust component (feature-flag rollout)

---

## 9. Risks and Mitigations

1. Protocol drift between Go and Rust
   - Mitigation: single proto source + generated artifacts in CI
2. Cert complexity and handshake failures
   - Mitigation: strict role profiles, test cert matrix, startup validation logs
3. State inconsistency during partial failures
   - Mitigation: transaction boundaries + explicit state machine
4. UI/CLI parity gap
   - Mitigation: parity checklist before CLI retirement
5. Hardcoded assumptions (connector IDs, addresses)
   - Mitigation: config-driven registry and selection policies

---

## 10. Day-1 / Day-2 Suggested Work Split

## Next working day (tomorrow) priority

1. Finalize unified proto draft.
2. Lock connector-agent direction and session model:
   - agent initiates and maintains persistent bidirectional stream to connector.
3. Define DB schema additions and migration order.
4. Implement controller connector registry and scan endpoint migration.
5. Start UI route split (`RDE` and `Agents`) with API placeholders.

## Following day priority

1. Implement connector relay command path.
2. Hook protect action from UI to controller to connector path.
3. Begin Rust agent parity implementation.

---

## 11. Definition of Done (Program Level)

This initiative is complete when all are true:

1. Single controller handles both discovery and protection orchestration.
2. Connector and agent communications are mTLS-enforced with controller-issued certs.
3. Admin can run full workflow from UI only:
   - scan -> view resources -> protect/unprotect -> view status
4. Protected resources are blocked from LAN lateral access and reachable only through intended TUN path.
5. CLI and duplicate controller are retired.
6. E2E and failure-path test suites pass in staging.

---

## 12. Notes for Resume

- Canonical repository root: `/home/igris/Arise/ztna/resource-side/ztna-system`
- This document is the working migration source of truth.
- Resume from Phase 1 (Unified Contract) unless architecture decisions change.

## Current Phase

- Active phase: **Phase 7 (Certificate and Identity Hardening)**
- Current status: **In Progress**

---

## 13. Execution Log

### 2026-02-17

1. Phase 1 started.
2. Added unified proto draft at `proto/ztna-unified.proto` containing:
   - shared enums and IDs/status model
   - `EnrollmentService`
   - `ControllerConnectorService` stream contract
   - `ConnectorAgentService` stream contract
3. Added mapping guide `docs/PHASE1_PROTO_MAPPING.md` (legacy -> unified).
4. Updated `proto/generate.sh` to generate both:
   - legacy Go stubs (`ztna.proto`)
   - unified v1 Go stubs in `proto/ztna/v1/` (`ztna-unified.proto`)
5. Added controller adapter scaffold `controller/server/unified_adapter.go`:
   - `UnifiedControlPlane` interface
   - request/response view models for scans/resources/commands
6. Verified:
   - `cd proto && ./generate.sh` succeeds
   - `cd controller && GOCACHE=/tmp/go-build go build ./...` succeeds
7. Next action: start controller connector registry implementation and add scan endpoints to root controller using the adapter boundary.

### 2026-02-17 (Phase 2 start)

1. Added root controller connector control-plane proto:
   - `controller/proto/control.proto`
   - generated Go bindings in `controller/controlplane/`
2. Added connector runtime state and selection:
   - `controller/server/connector_registry.go`
   - active session registration, heartbeat touch, availability pick, list API model
3. Added in-memory scan state store:
   - `controller/server/scan_store.go`
   - scan lifecycle + results storage
4. Added connector gRPC stream server in root controller:
   - `controller/server/connector_controlplane.go`
   - mTLS CN-based connector identity extraction
   - scan report handling and status update
5. Extended root controller HTTP server with scan/connector endpoints:
   - `POST /api/scans`
   - `GET /api/scans/list`
   - `GET /api/scans/results?id=<scan_id>`
   - `GET /api/connectors`
6. Wired services in `controller/main.go`:
   - registered `ControlPlane` gRPC service on same gRPC server
   - injected shared `ConnectorRegistry` + `ScanStore` into HTTP server
7. Verified build:
   - `cd controller && GOCACHE=/tmp/go-build go build ./...` succeeds
8. Next action:
   - migrate scan persistence from in-memory store to DB tables (Phase 3)
   - add endpoint compatibility (`GET /api/scans/{id}/results`) for future UI routing

### 2026-02-17 (Phase 3 start)

1. Added DB schema for discovery persistence in `controller/db/schema.sql`:
   - `connectors`
   - `scans`
   - `scan_results`
   - indexes and update triggers
2. Added DB models in `controller/db/db.go`:
   - `Connector`
   - `Scan`
   - `ScanResult`
3. Added repository layer in `controller/db/scans.go`:
   - connector liveness upsert/status/list/stale-offline
   - scan create/get/list/running/status update
   - transactional scan-result replace and list
4. Rewired scan APIs (`controller/server/scan_api.go`) to use DB persistence:
   - create scan in DB
   - list scans from DB
   - list results from DB
   - list connectors from DB
5. Rewired connector stream handler (`controller/server/connector_controlplane.go`) to persist:
   - connector heartbeat/version/status
   - scan report results and completion status
6. Added stale connector background maintenance in `controller/main.go`:
   - mark stale connectors offline every minute (2m threshold)
7. Verified:
   - `cd controller && GOCACHE=/tmp/go-build go build ./...` succeeds
8. Next action:
   - add resource-oriented scan APIs (`/api/scans/{id}`, `/api/scans/{id}/results`)
   - begin policy/resource tables and protect-by-resource endpoint wiring

### 2026-02-17 (Phase 3 continuation)

1. Added canonical discovered-resource persistence in `controller/db/schema.sql`:
   - `discovered_resources` table with status/agent/connector linkage
2. Extended DB models and repository methods:
   - `controller/db/db.go`: `DiscoveredResource` model
   - `controller/db/scans.go`:
     - deterministic resource IDs from scan result data
     - `ReplaceScanResults(scanID, connectorID, rows)` now writes both `scan_results` and `discovered_resources`
     - resource list/get/status/agent-assignment methods
3. Added resource-oriented APIs in root controller:
   - `GET /api/scans/{scan_id}`
   - `GET /api/scans/{scan_id}/results` (returns discovered resources with IDs/status)
   - `POST /api/resources/{resource_id}/protect`
   - `POST /api/resources/{resource_id}/unprotect`
4. Updated router wiring in `controller/server/http_api.go` for new path-based handlers.
5. Updated connector report ingest path:
   - `controller/server/connector_controlplane.go` now persists connector-aware resources.
6. Verified:
   - `cd controller && GOCACHE=/tmp/go-build go build ./...` succeeds
7. Next action:
   - connect command response flow to resource status transitions (`PROTECT_PENDING` -> `PROTECTED`, etc.)
   - evolve protect path from direct controller-agent send to controller->connector->agent relay

### 2026-02-17 (Resource lifecycle transitions)

1. Added resource-aware command send methods in `controller/server/command_sender.go`:
   - `SendProtectCommandForResource(...)`
   - `SendUnprotectCommandForResource(...)`
   - command payload now includes `resource_id` when available
2. Updated resource APIs in `controller/server/scan_api.go`:
   - protect/unprotect endpoints now use resource-aware send methods
   - API response includes `command` ID for tracking
3. Updated command response handler in `controller/server/handlers.go`:
   - on success:
     - `PROTECT` -> resource status `PROTECTED`
     - `UNPROTECT` -> resource status `DISCOVERED`
     - policy status still updated (`ACTIVE`/`REMOVED`)
   - on failure:
     - resource status set to `ERROR` with error text
4. Verified:
   - `cd controller && GOCACHE=/tmp/go-build go build ./...` succeeds
5. Next action:
   - migrate command transport from direct controller->agent to controller->connector->agent relay

### 2026-02-17 (Relay transport scaffolding)

1. Extended controller<->connector control-plane proto for relay commands:
   - `controller/proto/control.proto`
   - added `ProtectCommand`, `UnprotectCommand`, `CommandResult`, `RelayCommandStatus`
   - regenerated Go bindings in `controller/controlplane/`
2. Extended connector proto similarly:
   - `RDE/rde-connector/proto/control.proto`
3. Added connector session lookup support:
   - `controller/server/connector_registry.go` (`Get(id)`)
4. Added controller relay send methods:
   - `controller/server/command_sender.go`
   - `SendProtectViaConnector(...)`
   - `SendUnprotectViaConnector(...)`
   - commands/policies are still persisted and tracked
5. Added delivery-mode control in resource APIs:
   - `controller/server/scan_api.go`
   - `delivery_mode`: `direct` (default) or `connector`
   - protect/unprotect now return command id + delivery mode
6. Added relay command-result handling in controller:
   - `controller/server/connector_controlplane.go`
   - updates command status and transitions policy/resource status on success/failure
7. Updated connector behavior for new relay commands:
   - `RDE/rde-connector/src/control/client.rs`
   - receives protect/unprotect commands and currently uses placeholder relay execution,
     pending full agent-initiated stream forwarding.
8. Verified:
   - `cd controller && GOCACHE=/tmp/go-build go build ./...` succeeds
   - `cd RDE/rde-connector && cargo check` succeeds
9. Next action:
   - implement actual agent-initiated stream forwarding path so `delivery_mode=connector`
     executes real protect/unprotect end-to-end.

### 2026-02-17 (Connector relay executor)

1. Added connector relay execution abstraction:
   - `RDE/rde-connector/src/relay/mod.rs`
   - relay modes via `CONNECTOR_RELAY_MODE`:
     - `mock-success` (default)
     - `mock-fail`
     - `grpc-agent` (placeholder for upcoming real backend)
2. Wired relay module into connector:
   - `RDE/rde-connector/src/main.rs`
   - `RDE/rde-connector/src/control/client.rs`
3. Connector now handles relay commands by executing via relay executor and returning:
   - success/failure `CommandResult` (not hardcoded failure anymore)
4. Current behavior:
   - `delivery_mode=connector` can now produce SUCCESS or FAILED based on configured relay mode
   - true agent-initiated stream backend remains pending (`grpc-agent` mode placeholder)
5. Verified:
   - `cd controller && GOCACHE=/tmp/go-build go build ./...` succeeds
   - `cd RDE/rde-connector && cargo check` succeeds
6. Next action:
   - replace placeholder with real agent-initiated stream session/auth forwarding.

### 2026-02-17 (Architecture correction)

1. Connector-agent model corrected and locked:
   - agent initiates connection to connector
   - channel is persistent, bidirectional, and mTLS-authenticated
   - connector must never dial agent directly
2. Plan updated to use connector-maintained `agent_id -> stream` session map for command delivery.

### 2026-02-17 (Agent-initiated connector stream implementation)

1. Added shared relay proto with bidirectional stream:
   - `proto/agentrelay.proto`
   - generated Go stubs via `proto/generate.sh` into `proto/relay/*`
2. Added connector-side relay proto copy:
   - `RDE/rde-connector/proto/agentrelay.proto`
3. Connector build updated to compile relay proto and server stubs:
   - `RDE/rde-connector/build.rs` (`build_server(true)`)
4. Implemented connector-side agent stream server/session manager:
   - `RDE/rde-connector/src/relay/agent_stream.rs`
   - maintains `agent_id -> stream` map
   - routes protect/unprotect to agent stream and waits for command result
5. Integrated session-aware relay executor:
   - `RDE/rde-connector/src/relay/mod.rs`
   - `grpc-agent` mode now uses live agent stream sessions
6. Integrated connector control client with async relay executor:
   - `RDE/rde-connector/src/control/client.rs`
7. Implemented agent-initiated persistent stream client:
   - `agent/client/connector_stream.go`
   - mTLS client to connector
   - sends hello/heartbeat
   - receives protect/unprotect commands and applies firewall rules
   - sends command results back on same stream
8. Added agent connector config:
   - `agent/config/config.go`
   - `agent/config.yaml`
9. Wired agent runtime to start connector stream after registration:
   - `agent/main.go`
10. Fixed connector runtime lifecycle:
   - agent stream server now starts once
   - controller reconnect loop no longer respawns stream server
11. Verified:
   - `cd proto && ./generate.sh` succeeds
   - `cd controller && GOCACHE=/tmp/go-build go build ./...` succeeds
   - `cd agent && GOCACHE=/tmp/go-build go build ./...` succeeds
   - `cd RDE/rde-connector && cargo check` succeeds
12. Next action:
   - replace duplicated proto copies with a single canonical source for connector Rust build
   - add connector-side auth checks to bind stream CN <-> declared `agent_id`

### 2026-02-17 (Connector stream auth hardening)

1. Implemented connector-side mTLS identity enforcement on agent stream:
   - `RDE/rde-connector/src/relay/agent_stream.rs`
2. Current enforcement model:
   - requires client certificate presence on stream
   - derives stable certificate fingerprint identity from peer cert bytes
   - binds `agent_id -> cert fingerprint` for process lifetime
   - rejects reconnect/claim attempts where same `agent_id` presents a different cert fingerprint
3. Constraint handled:
   - no new external crate dependency added (offline build environment)
4. Verified:
   - `cd RDE/rde-connector && cargo check --offline` succeeds
   - `cd agent && GOCACHE=/tmp/go-build go build ./...` succeeds
   - `cd controller && GOCACHE=/tmp/go-build go build ./...` succeeds
5. Next action:
   - unify proto source to avoid duplicated `control.proto`/`agentrelay.proto` copies
   - optionally extend identity checks with explicit CN policy once cert field parsing is centralized

### 2026-02-17 (Canonical proto deduplication)

1. Promoted root `proto/` as single source of truth for connector-controller and connector-agent contracts:
   - added `proto/controlplane.proto`
   - retained `proto/agentrelay.proto`
2. Extended proto generation script:
   - `proto/generate.sh` now generates Go stubs for:
     - `ztna.proto`
     - `ztna-unified.proto`
     - `agentrelay.proto`
     - `controlplane.proto`
3. Updated controller imports to canonical proto module:
   - switched from `github.com/ztna-system/controller/controlplane`
   - to `github.com/ztna-system/proto/controlplane`
4. Updated connector build to compile proto directly from root canonical directory:
   - `RDE/rde-connector/build.rs` uses `../../proto/controlplane.proto` and `../../proto/agentrelay.proto`
5. Removed duplicate proto copies/artifacts:
   - deleted `controller/proto/control.proto`
   - deleted `controller/controlplane/*` generated files
   - deleted `RDE/rde-connector/proto/control.proto`
   - deleted `RDE/rde-connector/proto/agentrelay.proto`
6. Verified:
   - `cd proto && ./generate.sh` succeeds
   - `cd controller && GOCACHE=/tmp/go-build go build ./...` succeeds
   - `cd agent && GOCACHE=/tmp/go-build go build ./...` succeeds
   - `cd RDE/rde-connector && cargo check --offline` succeeds
7. Next action:
   - add compatibility endpoint aliases for old scan routes in UI/client code if needed
   - add integration smoke test script for full controller->connector->agent stream workflow

### 2026-02-17 (Phase 5 start - Rust agent scaffold)

1. Created new Rust agent crate:
   - `agent-rs/Cargo.toml`
   - `agent-rs/build.rs`
2. Added Rust agent relay stream implementation (agent-initiated):
   - `agent-rs/src/connector.rs`
   - connects to connector with mTLS
   - opens persistent bidirectional `AgentRelayService.StreamAgent`
   - sends hello + heartbeat
   - receives protect/unprotect commands and returns command results
3. Added Rust firewall enforcement shell:
   - `agent-rs/src/enforcer.rs`
   - applies/removes iptables/ip6tables rules (same intent as Go agent)
4. Added Rust state persistence:
   - `agent-rs/src/state.rs`
   - protected port tracking + JSON save/load
5. Added Rust runtime/config:
   - `agent-rs/src/config.rs` (JSON config loader)
   - `agent-rs/src/main.rs`
   - `agent-rs/config.example.json`
6. Verified full workspace build health:
   - `cd agent-rs && cargo check --offline` succeeds
   - `cd controller && GOCACHE=/tmp/go-build go build ./...` succeeds
   - `cd agent && GOCACHE=/tmp/go-build go build ./...` succeeds
   - `cd RDE/rde-connector && cargo check --offline` succeeds
7. Current phase checkpoint:
   - Phase 5 has started and is now active.
8. Next action:
   - add TUN manager parity and restore/cleanup parity in `agent-rs`
   - run side-by-side behavior validation vs existing Go agent
   - prepare feature-flagged runtime selection for cutover

### 2026-02-17 (Phase 5 continuation - nftables alignment)

1. Updated Rust agent firewall backend to nftables:
   - `agent-rs/src/enforcer.rs`
2. Implementation approach:
   - create/ensure `inet ztna` table and hooked `input` chain
   - maintain in-memory protected set
   - reconcile rules atomically by flushing/rebuilding `ztna` chain state
   - preserve protocol modes (`TCP`, `UDP`, `BOTH`)
3. Reason:
   - align Rust agent with expected nftables direction without changing architectural plan.
4. Verified:
   - `cd agent-rs && cargo check --offline` succeeds
5. Current phase checkpoint:
   - Active phase remains **Phase 5 (In Progress)**.

### 2026-02-17 (Phase 5 continuation - TUN and shutdown parity)

1. Added Rust TUN manager:
   - `agent-rs/src/tun.rs`
   - supports create/destroy with `ip tuntap` and `ip link` operations
2. Added Rust agent config parity for TUN:
   - `agent-rs/src/config.rs` (`agent.tun_name`)
   - `agent-rs/config.example.json` updated
3. Added cleanup parity:
   - `agent-rs/src/enforcer.rs` now has `cleanup_all()` for nft managed table teardown
4. Added graceful shutdown flow:
   - `agent-rs/src/main.rs`
   - starts connector loop as task
   - listens for Ctrl+C
   - signals stream loop stop
   - performs firewall and TUN cleanup
5. Added stoppable connector loop:
   - `agent-rs/src/connector.rs` now accepts stop watch channel
6. Verified:
   - `cd agent-rs && cargo check --offline` succeeds
   - `cd controller && GOCACHE=/tmp/go-build go build ./...` succeeds
   - `cd agent && GOCACHE=/tmp/go-build go build ./...` succeeds
   - `cd RDE/rde-connector && cargo check --offline` succeeds
7. Current phase checkpoint:
   - Active phase remains **Phase 5 (In Progress)**.
8. Next action:
   - add side-by-side parity checklist and execution script for Go agent vs Rust agent
   - add feature-flagged startup selection for controlled cutover

### 2026-02-17 (Phase 5 continuation - parity tooling and runtime switch)

1. Added Phase 5 parity checklist document:
   - `docs/PHASE5_PARITY_CHECKLIST.md`
2. Added runtime selection script for controlled cutover:
   - `scripts/run-agent.sh`
   - uses `AGENT_RUNTIME=go|rust`
   - supports config overrides:
     - `GO_AGENT_CONFIG`
     - `RUST_AGENT_CONFIG`
3. Added parity smoke test script:
   - `scripts/phase5-parity.sh`
   - validates connector-delivery protect/unprotect API sequence
   - uses env:
     - `CONTROLLER_API`
     - `AGENT_ID`
     - `RESOURCE_ID`
4. Verified scripts:
   - shell syntax checks passed (`bash -n`)
   - scripts marked executable
5. Current phase checkpoint:
   - Active phase remains **Phase 5 (In Progress)**.
6. Next action:
   - execute side-by-side parity runs and capture results
   - fix parity gaps and prepare default runtime cutover plan

### 2026-02-17 (Phase 5 continuation - connector/controller alignment and parity execution)

1. Fixed connector runtime/controller alignment:
   - `RDE/rde-connector/src/main.rs`
     - `CONNECTOR_CONTROLLER_ADDR` (default `https://controller.local:50051`)
     - `CONNECTOR_ID`
     - startup logs for controller/listen identity
   - `RDE/rde-connector/src/control/client.rs`
     - `CONNECTOR_CONTROLLER_SERVER_NAME`
2. Made connector cert paths configurable for unified cert source:
   - `RDE/rde-connector/src/control/client.rs`
     - `CONNECTOR_CA_CERT`
     - `CONNECTOR_CLIENT_CERT`
     - `CONNECTOR_CLIENT_KEY`
   - `RDE/rde-connector/src/main.rs` (agent stream server)
     - `CONNECTOR_SERVER_CERT`
     - `CONNECTOR_SERVER_KEY`
     - `CONNECTOR_AGENT_CLIENT_CA`
3. Added connector certificate generation script with SANs:
   - `certs/5-generate-connector.sh`
   - generates `certs/connector/connector.crt` + `.key`
   - SANs include `connector.local`, `localhost`, `127.0.0.1`
4. Fixed controller DB schema startup idempotency:
   - `controller/db/schema.sql`
   - all indexes now use `CREATE INDEX IF NOT EXISTS`
   - resolved startup failure on restart:
     - `index idx_agents_status already exists`
5. Added Rust-agent dev parity mode for non-root environments:
   - `agent-rs/src/enforcer.rs`
   - `agent-rs/src/tun.rs`
   - `agent-rs/src/main.rs`
   - env: `ZTNA_AGENT_RS_SKIP_SYSTEM=1`
   - skips nft/ip system mutation while keeping relay command/state flow active.
6. Fixed Rust agent stream handshake deadlock:
   - `agent-rs/src/connector.rs`
   - queued initial `hello` before `stream_agent(...)` call.
   - reason: connector server requires first inbound message before completing stream setup.
7. Executed live E2E parity path (controller -> connector -> rust agent -> connector -> controller):
   - controller started on `:50051` and `:8080`
   - connector established outbound mTLS stream to controller
   - rust agent established outbound mTLS bidirectional stream to connector
   - scan created:
     - `scan_id=8fd309f3-e981-4478-ae6e-2fb08ecb96eb`
     - discovered resource:
       - `resource_id=fba7c8b646d1c02e86148745b4e0bc76edcec932`
   - protect via connector delivery succeeded:
     - status transitioned to `PROTECTED`
   - unprotect via connector delivery succeeded:
     - status transitioned back to `DISCOVERED`
8. Noted remaining auth-flow gap:
   - rust agent controller registration path is not yet implemented.
   - parity run required temporary local DB seed for `agent-dev-machine` in `agents` table.
9. Current phase checkpoint:
   - Active phase remains **Phase 5 (In Progress)**.
10. Next action:
   - implement Rust agent -> controller registration (or equivalent enrollment handshake) so policy FK and lifecycle are fully automatic.
   - run parity without manual DB seeding and update cutover readiness.

### 2026-02-17 (Phase 5 continuation - Rust agent controller registration)

1. Implemented Rust agent registration to controller (`RegisterAgent`) over mTLS:
   - `agent-rs/src/controller.rs`
   - retry loop until successful registration
   - validates registration status and uses controller-issued `agent_id`
2. Updated Rust proto generation for agent to include `ztna.proto`:
   - `agent-rs/build.rs`
3. Extended Rust agent config with controller connection block:
   - `agent-rs/src/config.rs`
   - `agent-rs/config.example.json`
   - fields:
     - `controller.address`
     - `controller.server_name`
     - `controller.tls.{ca_cert,client_cert,client_key}`
4. Updated connector stream path to use runtime controller-issued `agent_id`:
   - `agent-rs/src/main.rs`
   - `agent-rs/src/connector.rs`
5. Removed in-progress install API draft to keep scope on manual programming flow:
   - deleted `controller/server/install_api.go`
6. Verified:
   - `cd agent-rs && cargo check --offline` succeeds
   - `cd controller && GOCACHE=/tmp/go-build go build ./...` succeeds
   - `cd RDE/rde-connector && cargo check --offline` succeeds
7. Current phase checkpoint:
   - Active phase remains **Phase 5 (In Progress)**.
8. Next action:
   - run full parity cycle with auto registration (no manual DB seed)
   - confirm UI/API can operate using controller-issued runtime `agent_id`

### 2026-02-17 (Phase 5 continuation - parity rerun with auto registration)

1. Removed manual seeded agent row to validate clean registration path:
   - deleted prior `agents` entry for `certificate_cn=agent-dev-machine`
2. Started services with manual local flow:
   - controller (`:50051`, `:8080`)
   - connector (`connector -> controller` outbound mTLS)
   - Rust agent (`agent-rs`) with `ZTNA_AGENT_RS_SKIP_SYSTEM=1`
3. Confirmed Rust agent auto-registration to controller:
   - controller created agent ID:
     - `81a1ba6c-fb1f-443c-814c-61b3dfc37130`
   - `/api/agents` returned agent as `ONLINE`
4. Ran fresh scan and selected discovered resource:
   - `scan_id=797cd70c-dc8f-4e11-a79a-8589929decc4`
   - `resource_id=a4855c1953adb3cacf9832f5b326e6a346122226`
5. Executed connector-delivery protect/unprotect using controller-issued runtime agent ID:
   - protect command succeeded; resource transitioned to `PROTECTED`
   - unprotect command succeeded; resource transitioned back to `DISCOVERED`
6. Result:
   - full E2E parity path now works without manual DB seeding.
7. Current phase checkpoint:
   - Active phase remains **Phase 5 (In Progress)**.
8. Next action:
   - complete remaining parity checklist items (Go vs Rust side-by-side evidence)
   - prepare runtime cutover decision (`AGENT_RUNTIME=rust` default switch plan)

### 2026-02-17 (Phase 5 continuation - side-by-side parity evidence capture)

1. Started controller + connector in manual local mode for parity evidence run.
2. Go runtime baseline attempt executed:
   - command: `AGENT_RUNTIME=go GO_AGENT_CONFIG=/tmp/agent-local.yaml scripts/run-agent.sh`
   - outcome: blocked in local environment due root requirement:
     - `Agent must run as root (required for iptables and TUN)`
3. Rust runtime evidence run executed successfully:
   - auto registration:
     - `agent_id=81a1ba6c-fb1f-443c-814c-61b3dfc37130`
   - scan:
     - `scan_id=d8a4bd9b-19b5-4cdf-9721-f38d1080201d`
     - `resource_id=8a9104ca0a962a8d53c5196327976338b535a32c`
   - protect command:
     - `2af30a3d-9627-42aa-abf0-1cbf8d73808f`
     - status: `PROTECTED`
   - unprotect command:
     - `bcb19e08-196e-4e08-81c6-ae8e3fa94170`
     - status: `DISCOVERED`
4. Updated parity checklist evidence section:
   - `docs/PHASE5_PARITY_CHECKLIST.md`
5. Current phase checkpoint:
   - Active phase remains **Phase 5 (In Progress)**.
6. Next action:
   - run Go parity flow on root-capable environment for strict side-by-side comparison
   - once complete, finalize cutover checklist and decide default runtime switch

### 2026-02-17 (Phase 5 continuation - parity matrix runner for root-capable execution)

1. Added parity matrix helper script:
   - `scripts/phase5-parity-matrix.sh`
   - modes:
     - `go`
     - `rust`
     - `both` (default)
2. Script behavior:
   - starts selected agent runtime via `scripts/run-agent.sh`
   - waits for agent visibility via `/api/agents`
   - creates a fresh scan
   - selects first discovered resource
   - executes protect/unprotect with `delivery_mode=connector`
   - prints evidence block (scan/resource/agent IDs + API responses)
3. Compatibility:
   - no `jq` dependency (parsing uses shell/sed)
   - supports env overrides:
     - `CONTROLLER_API`
     - `GO_AGENT_CONFIG`
     - `RUST_AGENT_CONFIG`
     - `SCAN_CIDR`
     - `SCAN_PORTS`
     - `WAIT_TIMEOUT_SEC`
4. Added usage guidance to parity checklist:
   - `docs/PHASE5_PARITY_CHECKLIST.md`
   - includes root-capable execution example using `sudo`
5. Current phase checkpoint:
   - Active phase remains **Phase 5 (In Progress)**.
6. Next action:
   - execute `scripts/phase5-parity-matrix.sh both` on root-capable host
   - record Go baseline evidence and finalize cutover sign-off

### 2026-02-17 (Phase 5 continuation - side-by-side parity completed and default runtime cutover)

1. Root-capable side-by-side parity executed with both runtimes:
   - command:
     - `sudo AGENT_RUNTIME_MODE=both CONTROLLER_API=http://127.0.0.1:8080 GO_AGENT_CONFIG=/tmp/agent-local.yaml RUST_AGENT_CONFIG=agent-rs/config.example.json scripts/phase5-parity-matrix.sh`
2. Captured GO runtime evidence:
   - `scan_id=e9ea573f-9de7-4ec0-9525-cd6065ab146e`
   - `resource_id=a6be2a25fab79f6ad9248d7ca8a3fbecc6ceec94`
   - transition: `PROTECT_PENDING -> PROTECTED -> UNPROTECT_PENDING -> DISCOVERED`
3. Captured RUST runtime evidence:
   - `scan_id=49ee1c1d-9819-4860-8c74-3d53cb551d65`
   - `resource_id=e83567f867116a3a73bb1c8105f96ec1e9710d5f`
   - transition: `PROTECT_PENDING -> PROTECTED -> UNPROTECT_PENDING -> DISCOVERED`
4. Applied cutover change:
   - default runtime in `scripts/run-agent.sh` changed from `go` to `rust`
   - rollback path retained:
     - `AGENT_RUNTIME=go scripts/run-agent.sh`
5. Updated parity evidence document:
   - `docs/PHASE5_PARITY_CHECKLIST.md`
6. Current phase checkpoint:
   - Active phase remains **Phase 5 (In Progress)** with cutover executed.
7. Next action:
   - proceed to Phase 6 UI consolidation and CLI retirement tasks.

### 2026-02-17 (Phase 6 start - unified controller-ui with RDE + Agents views)

1. Consolidated `RDE/controller-ui` into two in-app views:
   - `RDE` tab for discovery/protect workflow
   - `Agents` tab for direct agent control and status
2. Updated RDE view behavior in `RDE/controller-ui/src/App.jsx`:
   - scan creation and history retained
   - switched results fetch to resource-aware endpoint:
     - `GET /api/scans/{id}/results`
   - added per-resource actions:
     - select agent
     - `protect` via `POST /api/resources/{id}/protect` (`delivery_mode=connector`)
     - `unprotect` via `POST /api/resources/{id}/unprotect`
3. Added Agents view controls in `RDE/controller-ui/src/App.jsx`:
   - list agents from `GET /api/agents`
   - agent details from `GET /api/agents/{id}`
   - actions:
     - ping (`POST /api/ping`)
     - direct protect (`POST /api/protect`)
     - direct unprotect (`POST /api/unprotect`)
4. Added supporting UI styles in `RDE/controller-ui/src/App.css`:
   - tab navigation
   - row action layouts
   - agent command grid
   - additional status badge styles (`online`, `offline`, `protected`, `discovered`, etc.)
5. Verified:
   - `cd RDE/controller-ui && npm run build` succeeds
   - `cd controller && GOCACHE=/tmp/go-build go build ./...` succeeds
6. Current phase checkpoint:
   - Active phase moved to **Phase 6 (In Progress)**.
7. Next action:
   - wire final Agent page UX polish and remove dependency on legacy CLI workflows.

### 2026-02-17 (Phase 6 continuation - UI-first cleanup and operator runbook)

1. Retired CLI-first wording in controller runtime:
   - `controller/main.go`
   - startup now states:
     - `Controller UI/automation can send commands (HTTP :8080)`
2. Retired CLI-first wording in HTTP server module comments:
   - `controller/server/http_api.go`
   - API described as Controller UI + automation surface
3. Replaced template UI README with project-specific operator guide:
   - `RDE/controller-ui/README.md`
   - documents RDE + Agents views, run/build steps, and API dependency
4. Added Phase 6 UI runbook for manual local workflow:
   - `docs/PHASE6_UI_RUNBOOK.md`
   - includes service startup commands, RDE workflow, Agents workflow, and rollback runtime command
5. Validation:
   - `cd controller && GOCACHE=/tmp/go-build go build ./...` succeeds
   - `cd RDE/controller-ui && npm run build` succeeds
6. Current phase checkpoint:
   - Active phase remains **Phase 6 (In Progress)** with UI-first operator path documented.
7. Next action:
   - finalize remaining CLI retirement scope decisions (code removal vs fallback-only retention).

### 2026-02-18 (Phase 7 start - automated enrollment bootstrap for connector and agent-rs)

1. Added controller-side automated enrollment API and signer:
   - `POST /api/enroll` in `controller/server/enrollment_api.go`
   - signs incoming CSRs with controller CA key
   - validates role and identity:
     - connector CN must equal requested connector id
     - agent CN must start with `agent-` and match requested id
   - returns signed cert + CA cert PEM for runtime bootstrap
2. Added CA key configuration support in controller:
   - `controller/config/config.go` and `controller/config.yaml`
   - new field: `server.mtls.ca_key`
   - fallback derivation from `ca_cert` when omitted
3. Wired enrollment service into HTTP API startup:
   - `controller/main.go`
   - `controller/server/http_api.go`
   - optional shared token support via `ZTNA_ENROLL_TOKEN`
4. Added connector auto-enrollment bootstrap on startup:
   - `connector/src/enrollment.rs`
   - `connector/src/main.rs`
   - flow:
     - if cert material missing (or forced), generate key+CSR
     - call controller `/api/enroll`
     - write cert/key/ca files
     - continue with existing mTLS streams
5. Added Rust agent auto-enrollment bootstrap on startup:
   - `agent-rs/src/enrollment.rs`
   - `agent-rs/src/main.rs`
   - flow:
     - if cert material missing (or forced), generate key+CSR
     - call controller `/api/enroll`
     - write cert/key/ca for both controller and connector TLS configs
     - continue with registration + persistent connector stream
6. Repaired connector proto build path after repository restructure:
   - `connector/build.rs` now references `../proto/...`
7. Validation:
   - `cd controller && GOCACHE=/tmp/go-build go build ./...` succeeds
   - `cd connector && cargo check --offline` succeeds
   - `cd agent-rs && cargo check --offline` succeeds
8. Current phase checkpoint:
   - Active phase moved to **Phase 7 (In Progress)**.
9. Next action:
   - enforce enrollment auth policy defaults and add cert rotation/re-enrollment lifecycle.

### 2026-02-18 (Phase 8 continuation - dynamic connector data-path for all protected resources)

1. Added controller API to list discovered resources with filters:
   - `GET /api/resources?status=<STATUS>&connector_id=<ID>`
   - server wiring: `controller/server/http_api.go`, handler in `controller/server/scan_api.go`
   - DB method: `ListDiscoveredResources(status, connectorID)` in `controller/db/scans.go`
2. Extended connector-agent relay proto for data-plane frames:
   - `RelayTcpOpen`, `RelayTcpOpened`, `RelayTcpData`, `RelayTcpClose`
   - wired in `proto/agentrelay.proto` and regenerated build outputs via cargo build
3. Implemented connector-side dynamic proxy manager:
   - new module: `connector/src/relay/dynamic_proxy.rs`
   - polls controller resources API for `PROTECTED` resources assigned to connector
   - auto-creates/removes listener routes per resource
   - per-resource route opens verified connector->agent gRPC relay stream and pipes TCP
4. Refactored/extended connector proxy module:
   - `connector/src/relay/tcp_proxy.rs`
   - reusable `run_single_listener(...)` for static and dynamic listeners
5. Extended connector session manager to carry data-plane relay:
   - `connector/src/relay/agent_stream.rs`
   - tracks open/data/close state per proxied connection
6. Extended agent runtime relay loop for data-plane forwarding:
   - `agent-rs/src/connector.rs`
   - handles open/data/close frames and bridges to local target socket
7. Maintained strict protection model:
   - no LAN-CIDR bypass in agent firewall enforcement path
8. Validation:
   - `controller`: gofmt + `go build ./...` success
   - `connector`: `cargo check --offline` + `cargo build --release --offline` success
   - `agent-rs`: `cargo check --offline` success
9. Current phase checkpoint:
   - Active phase remains **Phase 8 (In Progress)** with dynamic protected-resource proxy routing added.
10. Next action:
   - replace static proxy env usage in operator runbook with dynamic mode and surface dynamic route mapping in controller-ui.

### 2026-02-18 (Phase 8 continuation - controller access endpoint + UI integration)

1. Added controller access-discovery endpoint for protected resources:
   - `GET /api/resources/access?connector_id=<id>&access_host=<host>`
   - computes connector proxy access URL/port per protected resource using same deterministic hash as connector dynamic proxy
2. Extended controller routing:
   - `controller/server/http_api.go` registers `/api/resources/access`
3. Added controller filtered resource listing API support:
   - `controller/db/scans.go` -> `ListDiscoveredResources(status, connectorID)`
   - used by access endpoint and future automation
4. Integrated UI with dynamic access URLs:
   - `controller-ui/src/App.jsx`
   - fetches access routes and displays per-resource “Access via Connector” URL when status is `PROTECTED`
5. Validation:
   - `controller` gofmt + `go build ./...` success
   - `controller-ui` `npm run build` success
   - `connector` `cargo check --offline` success
6. Runtime artifact refresh:
   - rebuilt `bin/ztna-controller`
   - refreshed `bin/connector.dynamic.new`

### 2026-02-18 (Phase 8 continuation - tokenized connector access gateway)

1. Added controller in-memory access token manager:
   - `controller/server/access_tokens.go`
   - short-lived token mint + validate keyed by `(token, resource_id, connector_id)`
2. Extended controller access APIs:
   - `GET /api/resources/access` now returns tokenized gateway URL:
     - `http://<connector-host>:<gateway-port>/access/<resource_id>?token=<token>`
   - `POST /api/resources/access/validate` validates token for connector gateway
3. Added connector token-validated access gateway:
   - `connector/src/relay/access_gateway.rs`
   - validates token via controller API before opening relay stream
   - routes by `resource_id` to dynamic route map `(agent_id, target_host, target_port)`
4. Extended dynamic route manager:
   - `connector/src/relay/dynamic_proxy.rs` now exports and updates shared route map for gateway
5. Wiring updates:
   - `connector/src/main.rs` starts dynamic route manager + access gateway together
6. Validation:
   - `controller` build success
   - `connector` check/release build success
   - `controller-ui` build success
7. Runtime artifact refresh:
   - rebuilt `bin/ztna-controller`
   - produced `bin/connector.token.new`

### 2026-02-18 (Phase 8 continuation - connector<->agent real TUN packet path)

1. Extended relay protobuf for packet-plane transport:
   - `proto/agentrelay.proto`
   - added `RelayTunPacket` and `tun_packet` payload variants in both stream directions
2. Implemented Linux TUN fd I/O in Rust agent:
   - `agent-rs/src/tun.rs`
   - opens `/dev/net/tun` using `TUNSETIFF`, configures interface/IP, reads/writes raw IP packets
3. Wired agent stream to forward packet-plane traffic:
   - `agent-rs/src/connector.rs`
   - TUN read -> gRPC stream (`AgentToConnector.tun_packet`)
   - gRPC packet from connector -> TUN write
4. Added connector-side TUN bridge:
   - `connector/src/relay/tun_bridge.rs`
   - creates `ztna-c0` (configurable), configures IP, packet reader/writer, route helpers
5. Wired connector session manager for packet-plane forwarding:
   - `connector/src/relay/agent_stream.rs`
   - optional binding with `CONNECTOR_TUN_AGENT_ID`
   - gRPC packet from agent -> connector TUN write
   - connector TUN read -> gRPC packet to selected agent
6. Wired connector startup for TUN mode:
   - `connector/src/main.rs`
   - starts TUN reader task when `CONNECTOR_TUN_MODE=1`
7. Added dynamic route programming for protected resource IPs:
   - `connector/src/relay/dynamic_proxy.rs`
   - on `PROTECTED`: `ip route replace <resource_ip>/32 dev <connector-tun>`
   - on stale removal: route delete
8. Constraints preserved as requested:
   - no client/session ACL gate added for this phase
   - localhost (`lo`) allowance remains unchanged in agent protection path
9. Validation:
   - `connector`: `cargo check --offline` and `cargo build --release --offline` passed
   - `agent-rs`: `cargo check --offline` and `cargo build --release --offline` passed
10. Runtime artifacts refreshed:
   - `bin/connector` updated from new release build
   - `bin/agent-rs` updated from new release build
11. TUN routing update (production simplification):
   - removed mandatory static single-agent binding for connector TUN path
   - connector now auto-selects target agent by parsing destination IP from each TUN packet and resolving it from dynamic protected-resource route map
   - `CONNECTOR_TUN_AGENT_ID` remains optional override only

### 2026-02-18 (stability fix - agent path resolution)

1. Fixed runtime path brittleness in `agent-rs` config loader:
   - `agent-rs/src/config.rs`
   - relative TLS and state file paths now resolve relative to the config file directory (not process cwd)
2. This resolves `os error 2` failures when launching `bin/agent-rs` from different directories/sudo contexts.
3. Rebuilt and refreshed runtime binaries:
   - `bin/agent-rs`
   - `bin/connector`
   - `bin/ztna-controller`

### 2026-02-18 (runtime stability - stale tun route self-heal)

1. Fixed connector TUN forwarding failure loop when a route points to a disconnected/stale agent ID.
2. `connector/src/relay/agent_stream.rs` now removes the stale destination-ip route mapping when target agent stream is not connected.
3. Result: stops repeated `tun agent stream not connected` spam and allows dynamic route poller to repopulate with active agent mapping.

### 2026-02-18 (live runtime validation + pending command reliability)

1. Ran live runtime checks against active local stack (`controller` on `:8080/:50051`, `connector`, `agent`):
   - API health and online state confirmed for connector and one agent.
2. Reproduced protect-path failure in live run:
   - resource moved to `PROTECT_PENDING` and command stayed `SENT`.
   - command eventually failed with `timeout waiting for agent command result`.
3. Added connector reliability fix for this failure mode:
   - `connector/src/relay/agent_stream.rs`
   - track pending command ownership (`command_id -> agent_id`)
   - on agent stream disconnect, fail pending command waiters immediately instead of waiting timeout
4. Added targeted connector tests for TUN route behavior:
   - stale route cleanup test
   - multicast ignore test
   - both pass with `cargo test --offline`
5. Rebuilt and refreshed runtime binary:
   - `bin/connector`

### 2026-02-19 (operator automation - one-command launchers)

1. Added launcher scripts to remove manual export-heavy startup:
   - `scripts/run-controller.sh`
   - `scripts/run-connector.sh`
   - `scripts/run-agent-rs.sh`
2. Added editable env defaults for each launcher:
   - `scripts/env/controller.env`
   - `scripts/env/connector.env`
   - `scripts/env/agent-rs.env`
3. Added runbook for new flow:
   - `docs/AUTOMATED_RUN.md`
4. Script verification:
   - `bash -n` syntax check passed for all 3 launcher scripts.
5. Outcome:
   - controller, connector, and rust-agent can now be started with one command each after a one-time env file edit.

### 2026-02-19 (agent distribution bundle)

1. Created portable Rust agent bundle for LAN sharing:
   - `dist/ztna-agent-rs-bundle-linux-amd64.zip`
2. Bundle contents:
   - `agent-rs` binary
   - `start.sh` (auto-generates config + supports sudo escalation for real mode)
   - `run-dry.sh` (skip-system test mode)
   - `env/agent.env` (editable host/token/agent identity)
   - `README.md`
3. Verification:
   - launcher scripts pass `bash -n`
   - zip contents verified with `unzip -l`
