# Phase 1 Proto Mapping (Legacy -> Unified)

This maps current protocol contracts to `proto/ztna-unified.proto`.

## 1) Controller <-> Agent (legacy `proto/ztna.proto`)

- `ZTNAService.RegisterAgent` -> `EnrollmentService.IssueCertificate` + `ConnectorAgentService.StreamAgent(AgentHello)`
- `ZTNAService.StreamCommands` -> split into:
  - `ControllerConnectorService.StreamConnector` (controller to connector)
  - `ConnectorAgentService.StreamAgent` (connector to agent)
- `Command` (`PROTECT`, `UNPROTECT`, `PING`) ->
  - `ProtectCommand`
  - `UnprotectCommand`
  - `CommandType` + `CommandResult`
- `CommandResponse` -> `AgentCommandResult` then relayed as `CommandResult`
- `AgentStatus` -> `AgentHeartbeat`

## 2) Controller <-> Connector (legacy `RDE/.../control.proto`)

- `ControlPlane.Stream` -> `ControllerConnectorService.StreamConnector`
- `ConnectorHello` -> `ConnectorHello` (extended with capabilities/labels)
- `Heartbeat` -> `ConnectorHeartbeat` (adds health)
- `ScanCommand` -> `ScanCommand` (adds explicit `scan_id`)
- `ScanReport` -> `ScanReport` (adds `status`, `error_message`, typed protocol enum)
- `DiscoveredResource` -> `ScanResultItem`

## 3) New in Unified Proto

- `EnrollmentService` for certificate issuance/renewal.
- `ConnectorAgentService` to formalize connector-agent command path.
- Shared state enums for scan/resource/command lifecycle.
- Strongly typed protocol/status values across all components.

## 4) Implementation Order

1. Generate Go/Rust stubs from unified proto.
2. Add adapter layer in root controller:
   - old API -> unified internal model.
3. Update connector to consume `ControllerConnectorService`.
4. Add connector-agent stream using `ConnectorAgentService`.
5. Remove legacy proto dependencies after parity.
