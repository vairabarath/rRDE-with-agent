# Fix for UNPROTECT Command Error

## Issue

```
Error: failed to unprotect port: server error (500): Failed to send command: port 5173 is not protected
```

Even though the agent shows the port is protected in heartbeat logs.

## Root Cause

When a PROTECT command succeeds:
1. ✅ Policy created with status "PENDING"
2. ✅ Command sent to agent
3. ✅ Agent applies firewall rules
4. ✅ Agent sends SUCCESS response
5. ✅ Controller updates command status to SUCCESS
6. ❌ **Controller NEVER updates policy status to ACTIVE**

Result: Policy stays "PENDING" forever

When UNPROTECT is called:
1. ❌ `GetActivePolicyByPort()` looks for policies with status "ACTIVE"
2. ❌ Finds nothing (policy is still "PENDING")
3. ❌ Returns error: "port is not protected"

## The Fix

Modified `controller/server/handlers.go` - `handleCommandResponse()` function to:

**When agent responds with SUCCESS:**
1. Update command status ✓
2. **NEW**: Get the command from database
3. **NEW**: Parse payload to get policy_id
4. **NEW**: If PROTECT command → Update policy to "ACTIVE"
5. **NEW**: If UNPROTECT command → Update policy to "REMOVED"

## What Changed

**File**: `controller/server/handlers.go`

**Function**: `handleCommandResponse()`

**Added Logic**:
```go
// After updating command status, also update policy status
cmd, err := s.db.GetCommand(response.CommandId)
if err == nil && response.Status == pb.CommandStatus_SUCCESS {
    var payload map[string]interface{}
    json.Unmarshal([]byte(*cmd.Payload), &payload)
    
    policyID := payload["policy_id"].(string)
    
    if cmd.Type == "PROTECT" {
        s.db.UpdatePolicyStatus(policyID, "ACTIVE", nil)
    } else if cmd.Type == "UNPROTECT" {
        s.db.UpdatePolicyStatus(policyID, "REMOVED", nil)
    }
}
```

## How to Apply

### Rebuild Controller

```bash
cd controller
go build -o ztna-controller

# Restart controller
./ztna-controller --config config.yaml
```

### Test the Fix

```bash
# 1. Protect a port
./ztna-cli protect --agent <agent-id> --port 5173

# Controller should now log:
# ← Response from agent <id>: command=<cmd>, status=SUCCESS
# ✓ Policy <id> marked as ACTIVE    ← NEW!

# 2. Check database (optional)
sqlite3 controller.db "SELECT * FROM policies WHERE port=5173;"
# Should show: status = ACTIVE

# 3. Unprotect the port (this should now work)
./ztna-cli unprotect --agent <agent-id> --port 5173

# Controller should log:
# ← Response from agent <id>: command=<cmd>, status=SUCCESS
# ✓ Policy <id> marked as REMOVED    ← NEW!
```

## Expected Behavior After Fix

### PROTECT Flow

```
CLI → Controller → Agent → Firewall Rules Applied
                    ↓
                Response: SUCCESS
                    ↓
Controller Updates:
  1. Command: SENT → SUCCESS ✓
  2. Policy: PENDING → ACTIVE ✓ (NEW!)
```

### UNPROTECT Flow

```
CLI → Controller checks policy → Finds ACTIVE policy ✓
      ↓
   Sends UNPROTECT to Agent
      ↓
   Agent removes firewall rules
      ↓
   Response: SUCCESS
      ↓
Controller Updates:
  1. Command: SENT → SUCCESS ✓
  2. Policy: ACTIVE → REMOVED ✓ (NEW!)
```

## Verification

After applying the fix, you should see these new log messages:

**On PROTECT success**:
```
← Response from agent <id>: command=<cmd>, status=SUCCESS
✓ Policy abc12345 marked as ACTIVE
```

**On UNPROTECT success**:
```
← Response from agent <id>: command=<cmd>, status=SUCCESS  
✓ Policy abc12345 marked as REMOVED
```

## Database States

**Policy Status Lifecycle**:
1. Created: `PENDING` (waiting for agent response)
2. Success: `ACTIVE` (protection is live)
3. Removed: `REMOVED` (protection removed)
4. Failed: `FAILED` (agent couldn't apply)

**Before Fix**:
- Policies stuck in `PENDING` forever
- UNPROTECT couldn't find policies

**After Fix**:
- Policies properly transition: PENDING → ACTIVE → REMOVED
- UNPROTECT works correctly

## Files Modified

```
controller/server/handlers.go  - handleCommandResponse() function
```

**Lines added**: ~25 lines
**Impact**: Critical - fixes UNPROTECT and enables proper policy tracking

---

**Apply this fix along with the previous heartbeat fixes for a fully working system!**
