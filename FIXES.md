# Fixes for Agent Heartbeat and CLI Panic

## Issues Fixed

### Issue 1: Agent Shows OFFLINE Despite Heartbeat Logs
**Problem**: Agent was logging heartbeats but not actually updating the database.

**Root Cause**: The heartbeat function was only logging locally, not calling the `ReportStatus` RPC to update the controller's database.

**Fix**: Modified `agent/client/stream_handler.go` to actually call `ReportStatus` RPC every 30 seconds.

**Changed in**: `agent/client/stream_handler.go` - `sendHeartbeats()` function

**What it does now**:
```go
// Every 30 seconds:
1. Get current protected ports
2. Create AgentStatus message
3. Call client.ReportStatus(ctx, status)
4. Controller updates last_heartbeat in database
5. Agent stays ONLINE
```

### Issue 2: CLI Panic on `agents show`
**Problem**: `panic: interface conversion: interface {} is nil, not []interface {}`

**Root Cause**: When an agent has no policies or commands, the HTTP API returned `nil` instead of empty arrays `[]`. The CLI tried to cast `nil` to `[]interface{}` which panicked.

**Fix**: Two changes:
1. **HTTP API** (`controller/server/http_api.go`): Always return empty arrays instead of nil
2. **CLI** (`cli/commands/agents.go`): Check for nil before type assertion

**Changed in**:
- `controller/server/http_api.go` - `handleGetAgent()` function
- `cli/commands/agents.go` - `runAgentsShow()` function

## How to Apply Fixes

### Option 1: Replace Files

Replace these 3 files with the fixed versions from the archive:
```
agent/client/stream_handler.go
controller/server/http_api.go
cli/commands/agents.go
```

### Option 2: Rebuild Everything

```bash
# Rebuild agent
cd agent
go build -o ztna-agent

# Rebuild controller
cd ../controller
go build -o ztna-controller

# Rebuild CLI
cd ../cli
go build -o ztna-cli
```

### Option 3: Manual Patch

Apply the changes shown in this document manually.

## Testing After Fix

### Test 1: Heartbeat Working
```bash
# Terminal 1: Controller
./ztna-controller --config config.yaml

# Terminal 2: Agent
sudo ./ztna-agent --config config.yaml
# Wait 30 seconds for heartbeat

# Terminal 3: CLI
./ztna-cli agents list
# Should show STATUS: ONLINE (not OFFLINE)
```

### Test 2: CLI Show Command
```bash
./ztna-cli agents show <agent-id>
# Should display without panic:
# - Agent details
# - Active Policies: No active policies
# - Recent Commands: No commands sent
```

### Test 3: Full Workflow
```bash
# 1. Check agent is online
./ztna-cli agents list
# STATUS should be ONLINE

# 2. View details (should not panic)
./ztna-cli agents show <agent-id>

# 3. Protect a port
./ztna-cli protect --agent <agent-id> --port 5173

# 4. Check agent shows policy
./ztna-cli agents show <agent-id>
# Should show port 5173 in Active Policies
```

## Expected Behavior After Fix

**Agent logs (every 30s)**:
```
💓 Heartbeat sent (protected ports: [])
```

**Controller logs (every 30s)**:
```
Status report from agent <id>: status=ONLINE, protected_ports=[]
```

**CLI output**:
```bash
$ ./ztna-cli agents list
ID           HOSTNAME        IP ADDRESS    OS      STATUS    LAST HEARTBEAT
-------------------------------------------------------------------------------
7c86f919..   dev-machine     127.0.0.1     linux   ONLINE    5s ago

$ ./ztna-cli agents show 7c86f919-5c38-4b03-81c5-3a373b25cf3e
========================================
Agent Details
========================================
ID:              7c86f919-5c38-4b03-81c5-3a373b25cf3e
Hostname:        dev-machine
Status:          ONLINE
Last Heartbeat:  2026-02-07 12:45:30 (10s ago)

Active Policies:
----------------
  No active policies

Recent Commands:
----------------
  No commands sent
```

## Root Cause Analysis

### Why Was This Happening?

**Heartbeat Issue**:
- gRPC keepalive maintains the **stream connection**
- But it doesn't update the **database**
- The controller's background task marks agents OFFLINE after 2 minutes without database heartbeat
- Solution: Actually call `ReportStatus` RPC to update the database

**CLI Panic Issue**:
- Go's `json.Unmarshal` converts empty SQL result sets to `nil` (not `[]`)
- The CLI expected arrays and didn't check for `nil`
- Type assertion on `nil` causes panic
- Solution: Return empty slices from API and check for `nil` in CLI

## Prevention

To prevent similar issues in the future:

1. **Always check for nil** before type assertions in Go
2. **Return empty slices** instead of nil from APIs
3. **Test with empty data** (no policies, no commands)
4. **Log RPC calls** to verify they're actually happening
5. **Monitor database updates** not just logs

## Files Changed

```
agent/client/stream_handler.go       - Fix heartbeat to call RPC
controller/server/http_api.go        - Return empty arrays not nil
cli/commands/agents.go               - Check for nil before type assertion
```

Total lines changed: ~30 lines across 3 files
