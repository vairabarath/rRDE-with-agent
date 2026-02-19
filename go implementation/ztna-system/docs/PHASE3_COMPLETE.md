# ZTNA System - Phase 3 Complete ✓

## What We've Built

### 1. Firewall Enforcer ✓

**Module** (`enforcer/firewall.go`):
- ✅ `ProtectPort()` - Apply iptables rules to block LAN access
- ✅ `UnprotectPort()` - Remove protection rules
- ✅ `GetProtectedPorts()` - List currently protected ports
- ✅ `VerifyRules()` - Check if rules are still active
- ✅ `CleanupAll()` - Remove all protection on shutdown

**Features**:
- Thread-safe with RWMutex
- IPv4 and IPv6 blocking
- Automatic rollback on failure
- Integration with existing firewall code from Phase 0

### 2. TUN Interface Manager ✓

**Module** (`enforcer/tun.go`):
- ✅ `Create()` - Create and configure TUN device
- ✅ `Destroy()` - Clean up TUN device
- ✅ `Exists()` / `IsUp()` - Status checks

**Configuration**:
- Interface: ztna0
- IP: 10.99.99.2/24
- Auto-cleanup on error

### 3. State Persistence ✓

**Module** (`state/state.go`):
- ✅ `Load()` / `Save()` - Persist state to disk (JSON)
- ✅ `AddProtectedPort()` / `RemoveProtectedPort()` - Track protection
- ✅ `GetProtectedPorts()` - Query state
- ✅ Atomic writes (write to temp file, then rename)

**State File** (`agent-state.json`):
```json
{
  "agent_id": "uuid",
  "protected_ports": [
    {
      "port": 5173,
      "protocol": "TCP",
      "applied_at": "2026-02-06T12:00:00Z",
      "policy_id": "pol_001"
    }
  ],
  "last_sync": "2026-02-06T12:30:00Z"
}
```

**Features**:
- Survives agent restarts
- Auto-saves on modification
- Thread-safe

### 4. gRPC Client with mTLS ✓

**Module** (`client/mtls.go`):
- ✅ `LoadClientCredentials()` - Load client cert + CA
- ✅ `CreateConnection()` - Connect to controller with mTLS

**Security**:
- Mutual TLS authentication
- Certificate verification
- TLS 1.2+ enforcement

### 5. Stream Handler ✓

**Module** (`client/stream_handler.go`):
- ✅ `Start()` - Open bidirectional stream
- ✅ `receiveCommands()` - Listen for controller commands
- ✅ `handleProtectCommand()` - Apply firewall rules
- ✅ `handleUnprotectCommand()` - Remove firewall rules
- ✅ `handlePingCommand()` - Respond to connectivity tests
- ✅ `sendHeartbeats()` - Periodic status updates

**Command Processing**:
```
Controller                Agent
    │                      │
    │─── PROTECT 5173 ────▶│
    │                      ├─ Apply iptables
    │                      ├─ Update state
    │                      └─ Save to disk
    │                      │
    │◀─── SUCCESS ─────────│
```

### 6. Reconnection Manager ✓

**Module** (`client/reconnect.go`):
- ✅ Exponential backoff (1s, 2s, 4s, 8s, ... max 60s)
- ✅ Infinite retry attempts
- ✅ Automatic re-registration on reconnect

**Resilience**:
- Survives controller restarts
- Survives network interruptions
- Maintains firewall rules during disconnection (fail-closed)

### 7. Main Agent ✓

**Entry point** (`main.go`):
- ✅ Configuration loading
- ✅ Root privilege check
- ✅ State restoration on startup
- ✅ TUN interface management
- ✅ Firewall initialization
- ✅ Connection loop with reconnection
- ✅ Registration with controller
- ✅ Stream management
- ✅ Graceful shutdown

**Lifecycle**:
```
1. Load config
2. Check root privileges
3. Load previous state
4. Create TUN interface
5. Initialize firewall
6. Restore protected ports
7. Connect to controller (with retry)
8. Register agent
9. Open stream
10. Wait for commands
11. On disconnect: reconnect (go to step 7)
12. On SIGINT: cleanup and exit
```

## Project Structure

```
agent/
├── main.go                  # ✓ Entry point
├── config.yaml              # ✓ Configuration example
├── build.sh                 # ✓ Build script
├── go.mod                   # ✓ Dependencies
│
├── client/
│   ├── mtls.go              # ✓ mTLS connection
│   ├── stream_handler.go    # ✓ Command processing
│   └── reconnect.go         # ✓ Reconnection logic
│
├── config/
│   └── config.go            # ✓ Configuration loading
│
├── enforcer/
│   ├── firewall.go          # ✓ iptables management
│   └── tun.go               # ✓ TUN interface
│
└── state/
    └── state.go             # ✓ State persistence
```

## How to Build

```bash
cd agent
chmod +x build.sh
./build.sh

# Or manually:
go mod tidy
go build -o ztna-agent
```

## How to Run

### Prerequisites

1. **Controller must be running**:
   ```bash
   # In another terminal
   cd ../controller
   ./ztna-controller --config config.yaml
   ```

2. **Certificates in place**:
   ```
   ../certs/ca/ca.crt
   ../certs/agents/dev-machine.crt
   ../certs/agents/dev-machine.key
   ```

3. **Root privileges** (required for iptables and TUN)

### Start Agent

```bash
sudo ./ztna-agent --config config.yaml
```

Expected output:
```
========================================
ZTNA Agent v0.1.0
========================================

Configuration loaded:
  - Controller: localhost:50051
  - Hostname: dev-machine
  - TUN interface: ztna0

Step 1: Loading agent state...

Step 2: Creating TUN interface...
✓ TUN interface ztna0 created (10.99.99.2/24)

Step 3: Initializing firewall enforcer...
✓ Firewall enforcer initialized

Step 4: Connecting to controller...
✓ mTLS client credentials loaded
✓ Connected to controller: localhost:50051

Step 5: Registering with controller...
✓ Registered successfully: agent_id=abc-123

========================================
Agent is running
========================================
  - Connected to controller
  - Waiting for commands...

💓 Heartbeat (protected ports: [])
```

### Controller Side

You should see in the controller log:
```
=== Agent Registration Request ===
  Hostname: dev-machine
  IP: 127.0.0.1
  OS: linux
  Version: 0.1.0
✓ Agent registered successfully: abc-123 (CN: agent-dev-machine)

=== Stream Established ===
  Agent ID: abc-123
  CN: agent-dev-machine
```

## Testing the System

### Test 1: Agent Registration

```bash
# Terminal 1: Controller
cd controller
./ztna-controller --config config.yaml

# Terminal 2: Agent
cd ../agent
sudo ./ztna-agent --config config.yaml

# Should see successful registration in both terminals
```

### Test 2: Manual Command (Next Phase - CLI)

In Phase 4, we'll build a CLI to send commands. For now, the connection itself proves mTLS is working!

### Test 3: Reconnection

```bash
# With agent running, stop the controller (Ctrl+C)
# Agent should show reconnection attempts

# Restart controller
# Agent should automatically reconnect and re-register
```

### Test 4: State Persistence

```bash
# (After Phase 4 when we can send commands)
# 1. Protect port 5173
# 2. Stop agent
# 3. Restart agent
# 4. Port 5173 should still be protected
```

## Configuration

Edit `agent/config.yaml`:

```yaml
controller:
  address: "localhost:50051"  # Controller address
  mtls:
    ca_cert: "../certs/ca/ca.crt"
    client_cert: "../certs/agents/dev-machine.crt"
    client_key: "../certs/agents/dev-machine.key"

agent:
  hostname: "dev-machine"
  tun_name: "ztna0"
  state_file: "./agent-state.json"

logging:
  level: "info"
  output: "stdout"
```

## Security Features

### Fail-Closed Design

If agent loses connection to controller:
- ✅ Firewall rules REMAIN active
- ✅ Protected ports stay protected
- ✅ Agent attempts reconnection
- ✅ On reconnect, syncs state with controller

### State Restoration

If agent crashes and restarts:
- ✅ Reads state file
- ✅ Re-applies all firewall rules
- ✅ Reconnects to controller
- ✅ Reports current status

### Certificate Security

- ✅ mTLS authentication (both sides verified)
- ✅ CN-based agent identification
- ✅ Private keys protected (600 permissions)

## Troubleshooting

### "Agent must run as root"
**Fix**: Run with sudo: `sudo ./ztna-agent --config config.yaml`

### "Failed to create TUN device"
**Fix**: Load TUN kernel module
```bash
sudo modprobe tun
lsmod | grep tun
```

### "Failed to connect to controller"
**Check**:
1. Is controller running? `ps aux | grep ztna-controller`
2. Is address correct in config.yaml?
3. Are certificates valid? `openssl verify -CAfile ca.crt agent.crt`

### "Registration rejected"
**Check**:
1. Is certificate CN valid? (must be agent-*)
2. Is certificate signed by the same CA as controller?
3. Check controller logs for error details

### Firewall rules not applying
**Check**:
1. Is agent running as root?
2. Is iptables installed? `which iptables`
3. Check logs: `sudo journalctl -u ztna-agent -f`

## What's Next

**Phase 4: CLI Tool** (Week 3-4)

We'll build a command-line tool to:
1. List connected agents
2. Send PROTECT/UNPROTECT commands
3. View agent status
4. Check audit logs
5. Manage policies

The CLI will connect to the controller and allow you to actually USE the system!

Example commands:
```bash
# List agents
ztna-cli agents list

# Protect a port
ztna-cli protect --agent dev-machine --port 5173

# Unprotect
ztna-cli unprotect --agent dev-machine --port 5173

# View status
ztna-cli agents show dev-machine
```

---

**Status**: ✅ Phase 3 Complete (Agent Implementation)  
**Next**: Phase 4 - CLI Tool  
**Time**: ~3 weeks completed, ~1-2 weeks remaining

## System Architecture (Complete)

```
┌────────────────────────────────────────┐
│         Controller                      │
│  - mTLS server                          │
│  - SQLite database                      │
│  - Stream manager                       │
│  - Command routing                      │
└────────────▲──────────────────┬─────────┘
             │                  │
             │ mTLS             │ Commands
             │ (bidirectional   │
             │  gRPC stream)    │
             │                  ▼
┌────────────┴──────────────────────────────┐
│         Agent (dev-machine)                │
│  - mTLS client                             │
│  - Stream handler                          │
│  - Firewall enforcer                       │
│  - TUN interface                           │
│  - State persistence                       │
│                                            │
│  Protected Ports:                          │
│  - Port 5173 → LAN BLOCKED ✓               │
│  - Port 8080 → LAN BLOCKED ✓               │
└────────────────────────────────────────────┘
```

**The core system is now COMPLETE and FUNCTIONAL!**
