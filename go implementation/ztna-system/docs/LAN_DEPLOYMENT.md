# ZTNA System - LAN Deployment Guide

## Overview

This guide configures your ZTNA controller to accept connections from multiple agents across your LAN.

## Prerequisites

- Controller machine with a static LAN IP (e.g., 192.168.1.100)
- Multiple agent machines on the same network
- All machines can reach each other on the network

---

## Step 1: Find Your Controller's LAN IP

```bash
# On controller machine
ip addr show | grep inet

# Or simpler:
hostname -I

# Example output: 192.168.1.100
```

Note this IP address - you'll need it for configuration.

---

## Step 2: Regenerate Controller Certificate with LAN IP

The controller certificate needs to include your LAN IP in the Subject Alternative Name (SAN).

### Edit Certificate Generation Script

```bash
cd ztna-system/certs
nano 2-generate-controller.sh
```

Find this section and **add your LAN IP**:

```bash
[alt_names]
DNS.1 = controller.local
DNS.2 = localhost
IP.1 = 127.0.0.1
IP.2 = 192.168.1.100    # ← Change this to YOUR controller's LAN IP
# Add more IPs if controller has multiple network interfaces:
# IP.3 = 10.0.0.100
```

### Regenerate Controller Certificate

```bash
cd ztna-system/certs

# Backup old certificate (optional)
mv controller/controller.crt controller/controller.crt.old
mv controller/controller.key controller/controller.key.old

# Regenerate with new IP
./2-generate-controller.sh

# Verify new certificate includes your IP
openssl x509 -in controller/controller.crt -noout -text | grep -A 5 "Subject Alternative Name"

# Should show:
#   DNS:controller.local, DNS:localhost, IP Address:127.0.0.1, IP Address:192.168.1.100
```

---

## Step 3: Configure Firewall on Controller Machine

Allow incoming connections on the required ports:

```bash
# Allow gRPC (agents connect here)
sudo ufw allow 50051/tcp comment 'ZTNA gRPC'

# Allow HTTP API (CLI connects here)
sudo ufw allow 8080/tcp comment 'ZTNA HTTP API'

# Check firewall status
sudo ufw status

# If using iptables instead of ufw:
sudo iptables -A INPUT -p tcp --dport 50051 -j ACCEPT
sudo iptables -A INPUT -p tcp --dport 8080 -j ACCEPT
sudo iptables-save > /etc/iptables/rules.v4
```

---

## Step 4: Update Agent Configuration

On each agent machine, update the controller address.

### Edit Agent Config

```bash
cd ztna-system/agent
nano config.yaml
```

Change the controller address:

```yaml
controller:
  # Change from localhost to controller's LAN IP
  address: "192.168.1.100:50051"  # ← Your controller's IP
  
  mtls:
    ca_cert: "../certs/ca/ca.crt"
    client_cert: "../certs/agents/dev-machine.crt"
    client_key: "../certs/agents/dev-machine.key"
```

---

## Step 5: Distribute Certificates to Agent Machines

Each agent needs:
1. CA certificate (same for all)
2. Its own unique agent certificate
3. Its own private key

### On Controller Machine

```bash
cd ztna-system/certs

# Generate certificate for each agent
./3-generate-agent.sh laptop
./3-generate-agent.sh desktop
./3-generate-agent.sh server-01
./3-generate-agent.sh raspberry-pi

# Package certificates for distribution
tar -czf laptop-certs.tar.gz ca/ca.crt agents/laptop.crt agents/laptop.key
tar -czf desktop-certs.tar.gz ca/ca.crt agents/desktop.crt agents/desktop.key
tar -czf server-01-certs.tar.gz ca/ca.crt agents/server-01.crt agents/server-01.key
```

### On Each Agent Machine

```bash
# Copy the certificate package to the agent machine
# (use scp, USB drive, or your preferred method)
scp controller:/path/to/laptop-certs.tar.gz .

# Extract certificates
tar -xzf laptop-certs.tar.gz

# Create directory structure
mkdir -p ztna-system/certs/ca
mkdir -p ztna-system/certs/agents

# Move certificates to correct locations
mv ca.crt ztna-system/certs/ca/
mv laptop.crt ztna-system/certs/agents/
mv laptop.key ztna-system/certs/agents/

# Set proper permissions
chmod 600 ztna-system/certs/agents/laptop.key
chmod 644 ztna-system/certs/ca/ca.crt
chmod 644 ztna-system/certs/agents/laptop.crt
```

### Update Agent Config

```bash
cd ztna-system/agent
nano config.yaml
```

Update paths and controller address:

```yaml
controller:
  address: "192.168.1.100:50051"  # Controller's LAN IP
  mtls:
    ca_cert: "../certs/ca/ca.crt"
    client_cert: "../certs/agents/laptop.crt"    # This agent's cert
    client_key: "../certs/agents/laptop.key"     # This agent's key

agent:
  hostname: "laptop"           # Unique name for this agent
  tun_name: "ztna0"
  state_file: "./agent-state.json"
```

---

## Step 6: Start Controller (LAN Mode)

On the controller machine:

```bash
cd ztna-system/controller

# Rebuild with latest changes (HTTP API on 0.0.0.0)
go build -o ztna-controller

# Start controller
./ztna-controller --config config.yaml
```

**Expected output:**
```
========================================
ZTNA Controller v0.1.0
========================================

Configuration loaded:
  - Server address: 0.0.0.0:50051
  - Database path: ./controller.db

Step 1: Initializing database...
✓ Database initialized

Step 2: Loading mTLS credentials...
✓ mTLS credentials loaded successfully

Step 3: Starting gRPC server...
✓ gRPC server listening on 0.0.0.0:50051

Step 4: Starting HTTP API for CLI...
✓ HTTP API listening on 0.0.0.0:8080
  Access from LAN: http://<controller-ip>:8080

========================================
Controller is running
========================================
  - Agents can now connect (gRPC :50051)
  - CLI can send commands (HTTP :8080)
```

---

## Step 7: Start Agents on Remote Machines

On each agent machine:

```bash
cd ztna-system/agent

# Build agent (if not already built)
go build -o ztna-agent

# Start agent
sudo ./ztna-agent --config config.yaml
```

**Expected output:**
```
========================================
ZTNA Agent v0.1.0
========================================

Configuration loaded:
  - Controller: 192.168.1.100:50051
  - Hostname: laptop

Step 1: Loading agent state...
Step 2: Creating TUN interface...
✓ TUN interface ztna0 created (10.99.99.2/24)

Step 3: Initializing firewall enforcer...
✓ Firewall enforcer initialized

Step 4: Connecting to controller...
✓ mTLS client credentials loaded
✓ Connected to controller: 192.168.1.100:50051

Step 5: Registering with controller...
✓ Registered successfully: agent_id=abc-123

========================================
Agent is running
========================================
  - Connected to controller
  - Waiting for commands...
```

---

## Step 8: Use CLI from Any Machine

The CLI can run from any machine on the network.

### From Controller Machine

```bash
cd ztna-system/cli
./ztna-cli agents list
```

### From Another Machine

```bash
# Set controller URL
export ZTNA_CONTROLLER_URL=http://192.168.1.100:8080

# Or use flag
./ztna-cli --controller http://192.168.1.100:8080 agents list
```

---

## Network Diagram

```
┌─────────────────────────────────────────────────────────┐
│                    LAN (192.168.1.0/24)                  │
│                                                           │
│  ┌──────────────────┐      ┌──────────────────┐         │
│  │  Controller      │      │  Agent 1         │         │
│  │  192.168.1.100   │◀─────│  (laptop)        │         │
│  │                  │ mTLS │  192.168.1.101   │         │
│  │  :50051 (gRPC)   │      │                  │         │
│  │  :8080 (HTTP)    │      │  Protected:      │         │
│  └────────▲─────────┘      │  - Port 5173     │         │
│           │                └──────────────────┘         │
│           │                                              │
│           │ mTLS           ┌──────────────────┐         │
│           └────────────────│  Agent 2         │         │
│                            │  (desktop)       │         │
│                            │  192.168.1.102   │         │
│                            │                  │         │
│                            │  Protected:      │         │
│                            │  - Port 3000     │         │
│  ┌──────────────────┐     │  - Port 8080     │         │
│  │  Admin Laptop    │     └──────────────────┘         │
│  │  192.168.1.50    │                                   │
│  │                  │     ┌──────────────────┐         │
│  │  CLI Tool        │     │  Agent 3         │         │
│  │  ztna-cli        │─────│  (server-01)     │         │
│  └──────────────────┘ HTTP│  192.168.1.103   │         │
│                      8080 │                  │         │
│                            │  Protected:      │         │
│                            │  - Port 5432     │         │
│                            └──────────────────┘         │
└─────────────────────────────────────────────────────────┘
```

---

## Verification Checklist

### On Controller

- [ ] Controller listens on 0.0.0.0:50051 (not 127.0.0.1)
- [ ] HTTP API listens on 0.0.0.0:8080
- [ ] Firewall allows ports 50051 and 8080
- [ ] Certificate includes LAN IP in SAN

### On Each Agent

- [ ] Can ping controller IP: `ping 192.168.1.100`
- [ ] Can reach gRPC port: `nc -zv 192.168.1.100 50051`
- [ ] Agent config has correct controller IP
- [ ] Has unique agent certificate and key
- [ ] Agent connects and registers successfully

### From CLI

- [ ] Can reach HTTP API: `curl http://192.168.1.100:8080/api/agents`
- [ ] CLI lists all agents: `./ztna-cli --controller http://192.168.1.100:8080 agents list`
- [ ] Can send commands to any agent

---

## Troubleshooting

### Agent Can't Connect

**Error**: `Failed to connect to controller`

**Check**:
```bash
# 1. Can reach controller?
ping 192.168.1.100

# 2. Is gRPC port open?
nc -zv 192.168.1.100 50051
# Or: telnet 192.168.1.100 50051

# 3. Check firewall on controller
sudo ufw status | grep 50051
sudo iptables -L -n | grep 50051

# 4. Verify controller is listening on all interfaces
sudo ss -tlnp | grep 50051
# Should show: 0.0.0.0:50051 (not 127.0.0.1:50051)
```

### Certificate Errors

**Error**: `certificate is valid for localhost, not for 192.168.1.100`

**Fix**: Regenerate controller certificate with LAN IP in SAN (see Step 2)

### CLI Can't Connect

**Error**: `Connection refused` when using CLI

**Check**:
```bash
# 1. Can reach HTTP API?
curl http://192.168.1.100:8080/api/agents

# 2. Firewall allows port 8080?
sudo ufw status | grep 8080

# 3. Controller listening on all interfaces?
sudo ss -tlnp | grep 8080
# Should show: 0.0.0.0:8080
```

### Firewall Rules Not Applying on Agent

**Error**: Agent connects but can't apply iptables rules

**Fix**: Agent must run as root
```bash
sudo ./ztna-agent --config config.yaml
```

---

## Security Considerations

### 1. Network Segmentation

Place controller on a management VLAN if possible:
```
Management VLAN: 192.168.100.0/24 (Controller)
Application VLAN: 192.168.1.0/24 (Agents)
```

### 2. Firewall Rules

Only allow specific IPs to access controller:
```bash
# Only allow agent subnet
sudo ufw allow from 192.168.1.0/24 to any port 50051

# Only allow admin subnet  
sudo ufw allow from 192.168.1.0/24 to any port 8080
```

### 3. Certificate Rotation

Set up automatic certificate renewal before expiry:
- Agent certs: 90 days (set reminder at 60 days)
- Controller cert: 365 days (set reminder at 300 days)

### 4. Monitoring

Monitor controller and agent connections:
```bash
# On controller - watch connections
watch -n 5 './ztna-cli agents list'

# Check logs
tail -f /var/log/ztna/controller.log
```

---

## Production Recommendations

### 1. Static IP for Controller

Assign a static IP to controller in router/DHCP:
```
MAC: xx:xx:xx:xx:xx:xx
IP: 192.168.1.100 (reserved)
Hostname: ztna-controller
```

### 2. DNS Entry (Optional)

Add DNS entry for easier access:
```
ztna-controller.local → 192.168.1.100
```

Then agents can use:
```yaml
controller:
  address: "ztna-controller.local:50051"
```

### 3. Run as Systemd Service

**Controller service** (`/etc/systemd/system/ztna-controller.service`):
```ini
[Unit]
Description=ZTNA Controller
After=network.target

[Service]
Type=simple
User=ztna
WorkingDirectory=/opt/ztna/controller
ExecStart=/opt/ztna/controller/ztna-controller --config config.yaml
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
```

**Agent service** (`/etc/systemd/system/ztna-agent.service`):
```ini
[Unit]
Description=ZTNA Agent
After=network.target

[Service]
Type=simple
User=root
WorkingDirectory=/opt/ztna/agent
ExecStart=/opt/ztna/agent/ztna-agent --config config.yaml
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
```

Enable and start:
```bash
sudo systemctl enable ztna-controller
sudo systemctl start ztna-controller
sudo systemctl status ztna-controller

sudo systemctl enable ztna-agent
sudo systemctl start ztna-agent
sudo systemctl status ztna-agent
```

### 4. Backup

Regular backups of:
- Controller database: `controller.db`
- Certificates: entire `certs/` directory
- Agent state files: `agent-state.json`

---

## Summary

**What changed for LAN deployment:**

1. ✅ HTTP API now listens on `0.0.0.0:8080` (was `127.0.0.1:8080`)
2. ✅ Controller certificate includes LAN IP
3. ✅ Firewall allows incoming connections
4. ✅ Agent configs point to controller's LAN IP
5. ✅ Each agent has unique certificate

**Your ZTNA system now works across your entire LAN!**

All machines on your network can run agents and connect to the central controller for policy management.
