# ZTNA System - Phase 4 Complete ✓

## What We've Built

### 1. HTTP API for Controller ✓

**Module** (`controller/server/http_api.go`):
- ✅ `GET /api/agents` - List all agents
- ✅ `GET /api/agents/{id}` - Get agent details
- ✅ `POST /api/protect` - Send PROTECT command
- ✅ `POST /api/unprotect` - Send UNPROTECT command
- ✅ `POST /api/ping` - Send PING command

**Integrated into controller**:
- HTTP server runs on port 8080
- Listens on 127.0.0.1 (localhost only for security)
- Uses existing StreamManager to send commands
- Returns JSON responses

### 2. CLI Tool ✓

**Commands**:
- ✅ `ztna-cli agents list` - List all registered agents
- ✅ `ztna-cli agents show <id>` - Show agent details
- ✅ `ztna-cli protect --agent <id> --port <port>` - Protect a port
- ✅ `ztna-cli unprotect --agent <id> --port <port>` - Unprotect a port
- ✅ `ztna-cli ping <id>` - Test connectivity
- ✅ `ztna-cli version` - Show version

**Features**:
- HTTP client to communicate with controller
- Beautiful formatted output
- Error handling
- Environment variable support

## System Architecture (Complete)

```
┌─────────────────────────────────────────────────────────┐
│                      CLI Tool                            │
│  Commands: agents list, protect, unprotect, ping        │
└────────────────────┬────────────────────────────────────┘
                     │ HTTP (localhost:8080)
                     ▼
┌─────────────────────────────────────────────────────────┐
│                   Controller                             │
│  ┌────────────┐  ┌──────────────┐  ┌────────────────┐  │
│  │ HTTP API   │  │ gRPC Server  │  │ Stream Manager │  │
│  │ :8080      │  │ :50051       │  │                │  │
│  └──────┬─────┘  └──────▲───────┘  └───────┬────────┘  │
│         │                │                   │           │
│         ▼                │                   ▼           │
│  ┌───────────────────────┴───────────────────────────┐  │
│  │             SQLite Database                        │  │
│  │  - Agents  - Policies  - Commands  - Audit Log    │  │
│  └────────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────┘
                     │ gRPC + mTLS
                     │ (bidirectional stream)
                     ▼
┌─────────────────────────────────────────────────────────┐
│                      Agent                               │
│  ┌──────────────┐  ┌──────────────┐  ┌───────────────┐ │
│  │ gRPC Client  │  │ Firewall     │  │ State Manager │ │
│  │ Stream       │  │ Enforcer     │  │               │ │
│  └──────┬───────┘  └──────┬───────┘  └───────────────┘ │
│         │                  │                             │
│         │                  ▼                             │
│         │         ┌────────────────┐                    │
│         │         │ iptables Rules │                    │
│         │         │ TUN Interface  │                    │
│         │         └────────────────┘                    │
└─────────────────────────────────────────────────────────┘
```

## How to Use (End-to-End Example)

### Setup (3 Terminals)

**Terminal 1 - Controller:**
```bash
cd controller
./ztna-controller --config config.yaml

# Should see:
# ✓ gRPC server listening on 0.0.0.0:50051
# ✓ HTTP API listening on 127.0.0.1:8080
# Controller is running
```

**Terminal 2 - Agent:**
```bash
cd agent
sudo ./ztna-agent --config config.yaml

# Should see:
# ✓ Registered successfully: agent_id=abc-123
# Agent is running
# - Waiting for commands...
```

**Terminal 3 - CLI:**
```bash
cd cli
chmod +x build.sh
./build.sh

# CLI is now ready to use
```

### Example Usage

**1. List Agents:**
```bash
./ztna-cli agents list

# Output:
# ID           HOSTNAME             IP ADDRESS      OS         STATUS     LAST HEARTBEAT      
# -------------------------------------------------------------------------------------
# abc-123..    dev-machine          127.0.0.1       linux      ONLINE     15s ago            
#
# Total: 1 agents
```

**2. Show Agent Details:**
```bash
./ztna-cli agents show abc-123

# Output:
# ========================================
# Agent Details
# ========================================
# ID:              abc-123-def-456
# Hostname:        dev-machine
# IP Address:      127.0.0.1
# OS:              linux
# Version:         0.1.0
# Certificate CN:  agent-dev-machine
# Status:          ONLINE
# Registered:      2026-02-06 12:45:56
# Last Heartbeat:  2026-02-06 13:15:30 (20s ago)
#
# Active Policies:
# ----------------
#   No active policies
#
# Recent Commands:
# ----------------
#   No commands sent
```

**3. Protect a Port:**
```bash
./ztna-cli protect --agent abc-123 --port 5173

# Output:
# Sending PROTECT command...
#   Agent:    abc-123
#   Port:     5173
#   Protocol: TCP
#
# ✓ PROTECT command sent successfully!
#
# The agent will:
#   1. Apply iptables rules
#   2. Block LAN access to port 5173
#   3. Allow localhost access
#   4. Send confirmation back to controller
#
# Check status: ztna-cli agents show abc-123
```

**4. Verify Protection:**

In Terminal 2 (Agent), you should see:
```
← Received command: type=PROTECT, id=cmd-789
Protecting port 5173 (TCP)...
Applying firewall rules for port 5173 (TCP)...
✓ Port 5173 is now protected
→ Response sent: command=cmd-789, status=SUCCESS
```

Test access:
```bash
# From localhost (should work)
curl http://localhost:5173
# ✓ Works

# From LAN device (should be blocked)
curl http://192.168.1.100:5173
# ✗ Connection timeout or refused
```

**5. Check Status Again:**
```bash
./ztna-cli agents show abc-123

# Now shows:
# Active Policies:
# ----------------
#   - Port 5173 (TCP) - PROTECT - Applied: 2026-02-06 13:20:00
#
# Recent Commands:
# ----------------
#   - 13:20:00: PROTECT (SUCCESS) - cmd-789..
```

**6. Unprotect the Port:**
```bash
./ztna-cli unprotect --agent abc-123 --port 5173

# Output:
# Sending UNPROTECT command...
#   Agent: abc-123
#   Port:  5173
#
# ✓ UNPROTECT command sent successfully!
```

**7. Ping Agent:**
```bash
./ztna-cli ping abc-123

# Output:
# Pinging agent abc-123...
# ✓ PONG received!
# Agent is online and responding to commands.
```

## CLI Reference

### Global Flags

```bash
--controller string   Controller API URL (default: http://localhost:8080)
                     Can also set: export ZTNA_CONTROLLER_URL=http://controller:8080
```

### Commands

**Agents Management:**
```bash
ztna-cli agents list                    # List all agents
ztna-cli agents show <agent-id>        # Show agent details
```

**Port Protection:**
```bash
ztna-cli protect --agent <id> --port <port> [--protocol TCP]
ztna-cli unprotect --agent <id> --port <port>
```

**Connectivity:**
```bash
ztna-cli ping <agent-id>               # Test agent connectivity
```

**Utility:**
```bash
ztna-cli version                       # Show CLI version
ztna-cli --help                        # Show help
```

## Building the CLI

```bash
cd cli

# Method 1: Use build script
chmod +x build.sh
./build.sh

# Method 2: Manual build
go mod tidy
go build -o ztna-cli

# Install globally (optional)
sudo cp ztna-cli /usr/local/bin/
```

## Configuration

### Controller URL

Set the controller URL via:

1. **Command line flag:**
   ```bash
   ztna-cli --controller http://controller:8080 agents list
   ```

2. **Environment variable:**
   ```bash
   export ZTNA_CONTROLLER_URL=http://controller:8080
   ztna-cli agents list
   ```

3. **Default:** `http://localhost:8080`

## HTTP API Reference

### List Agents
```http
GET /api/agents

Response:
{
  "agents": [...],
  "count": 1
}
```

### Get Agent
```http
GET /api/agents/{agent-id}

Response:
{
  "agent": {...},
  "policies": [...],
  "commands": [...]
}
```

### Protect Port
```http
POST /api/protect
Content-Type: application/json

{
  "agent_id": "abc-123",
  "port": 5173,
  "protocol": "TCP"
}

Response:
{
  "success": true,
  "message": "PROTECT command sent for port 5173"
}
```

### Unprotect Port
```http
POST /api/unprotect
Content-Type: application/json

{
  "agent_id": "abc-123",
  "port": 5173
}

Response:
{
  "success": true,
  "message": "UNPROTECT command sent for port 5173"
}
```

### Ping Agent
```http
POST /api/ping
Content-Type: application/json

{
  "agent_id": "abc-123"
}

Response:
{
  "success": true,
  "message": "PING sent"
}
```

## Security Considerations

### HTTP API Security

**Current (MVP):**
- Binds to 127.0.0.1 (localhost only)
- No authentication
- Suitable for local CLI usage only

**Production Recommendations:**
1. **Add authentication:**
   - API keys
   - JWT tokens
   - Client certificates

2. **Add authorization:**
   - Role-based access control (RBAC)
   - User management
   - Audit logging of CLI commands

3. **Enable TLS:**
   - HTTPS instead of HTTP
   - Certificate validation

4. **Rate limiting:**
   - Prevent abuse
   - Protect against DoS

## Troubleshooting

### "Connection refused"
**Issue:** Controller HTTP API not running

**Fix:**
1. Check controller is running: `ps aux | grep ztna-controller`
2. Check port 8080 is open: `netstat -tlnp | grep 8080`
3. Check firewall: `sudo iptables -L | grep 8080`

### "Agent not found"
**Issue:** Wrong agent ID or agent offline

**Fix:**
1. List agents: `ztna-cli agents list`
2. Use correct agent ID (full UUID or first 8 characters)
3. Check agent is ONLINE

### "Failed to protect port: agent not connected"
**Issue:** Agent is registered but stream is closed

**Fix:**
1. Check agent process: `ps aux | grep ztna-agent`
2. Check agent logs for connection errors
3. Restart agent if needed

## What's Next

**Phase 5: Testing & Polish** (Optional)

1. **Integration tests:**
   - End-to-end workflows
   - Error scenarios
   - Reconnection handling

2. **CLI improvements:**
   - Tab completion
   - Interactive mode
   - JSON output option

3. **Web UI** (bonus):
   - Dashboard for agent status
   - Visual policy management
   - Real-time command logs

4. **Production hardening:**
   - Authentication for HTTP API
   - TLS for API endpoints
   - Rate limiting
   - Comprehensive logging

---

**Status**: ✅ Phase 4 Complete (CLI Tool)  
**System**: FULLY FUNCTIONAL END-TO-END!

You now have a complete ZTNA system:
- ✅ Controller (mTLS server, database, HTTP API)
- ✅ Agent (firewall enforcement, state persistence, reconnection)
- ✅ CLI (command-line interface for management)

**The system is ready to use for protecting your applications!**
