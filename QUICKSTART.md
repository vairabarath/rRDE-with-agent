# ZTNA System - Phase 1 Quick Start

## What You Have

✅ **Complete certificate infrastructure**
✅ **gRPC protocol definition**
✅ **Automated certificate generation scripts**
✅ **Certificate verification tools**

Download: `ztna-system-phase1.tar.gz`

## Quick Setup (5 minutes)

```bash
# 1. Extract
tar -xzf ztna-system-phase1.tar.gz
cd ztna-system

# 2. Verify certificates (already generated)
cd certs
./4-test-certificates.sh

# Expected output:
# ✓ All certificate tests passed!
# Certificate Summary:
#   CA: Valid for 10 years
#   Controller: controller.local (valid for 1 year)
#   Agent: agent-dev-machine (valid for 90 days)
```

## What's Inside

```
ztna-system/
├── certs/                          # Certificate infrastructure
│   ├── 1-generate-ca.sh            # ✓ Already run
│   ├── 2-generate-controller.sh    # ✓ Already run
│   ├── 3-generate-agent.sh         # Run for more agents
│   ├── 4-test-certificates.sh      # Verify certs
│   ├── ca/
│   │   ├── ca.key                  # ✓ Root CA private key
│   │   ├── ca.crt                  # ✓ Root CA certificate
│   │   └── ca.srl                  # Serial tracker
│   ├── controller/
│   │   ├── controller.key          # ✓ Controller private key
│   │   └── controller.crt          # ✓ Controller certificate
│   └── agents/
│       ├── dev-machine.key         # ✓ Agent private key
│       └── dev-machine.crt         # ✓ Agent certificate
│
├── proto/
│   ├── ztna.proto                  # ✓ gRPC protocol definition
│   └── generate.sh                 # Generate Go code (run next)
│
├── controller/                     # (empty - Phase 2)
├── agent/                          # (empty - Phase 2)
├── cli/                            # (empty - Phase 3)
├── scripts/                        # (empty - utility scripts)
└── docs/
    └── PHASE1_COMPLETE.md          # This phase documentation
```

## Certificate Details

### Root CA
- **File**: `certs/ca/ca.crt`
- **Valid**: 10 years
- **Purpose**: Signs all controller and agent certificates
- **⚠️ CRITICAL**: `ca.key` must be kept secret!

### Controller Certificate
- **File**: `certs/controller/controller.crt`
- **CN**: controller.local
- **Valid**: 1 year
- **Purpose**: Server authentication (TLS serverAuth)
- **SANs**: controller.local, localhost, 127.0.0.1

### Agent Certificate
- **File**: `certs/agents/dev-machine.crt`
- **CN**: agent-dev-machine
- **Valid**: 90 days (agents rotate more frequently)
- **Purpose**: Client authentication (TLS clientAuth)

## Create More Agent Certificates

For each machine you want to protect:

```bash
cd certs
./3-generate-agent.sh laptop
./3-generate-agent.sh production-server
./3-generate-agent.sh web-01
```

Each agent gets unique credentials.

## gRPC Protocol Overview

### Service Definition
```
service ZTNAService {
  rpc RegisterAgent(AgentInfo) → AgentRegistration
  rpc StreamCommands(stream) ↔ (stream)  // Bidirectional
  rpc ReportStatus(AgentStatus) → Acknowledgement
}
```

### Message Flow
```
Agent                     Controller
  │                          │
  │─── RegisterAgent() ──────▶│  (initial handshake)
  │◀── AgentRegistration ────│  (agent_id assigned)
  │                          │
  │─── StreamCommands() ─────▶│  (open stream)
  │                          │
  │◀─── Command(PROTECT) ────│  (protect port 5173)
  │                          │
  │─── CommandResponse(OK) ──▶│  (success)
```

## Next Steps

### Phase 2: Build Controller (Week 2)

**Before starting Phase 2, install prerequisites**:

```bash
# Install protoc (Protocol Buffer compiler)
sudo apt install -y protobuf-compiler

# Install Go plugins for gRPC
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

# Add to PATH
export PATH="$PATH:$(go env GOPATH)/bin"
echo 'export PATH="$PATH:$(go env GOPATH)/bin"' >> ~/.bashrc
```

**Generate Go code from proto file**:

```bash
cd proto
chmod +x generate.sh
./generate.sh

# This creates:
# - proto/ztna.pb.go (message structs)
# - proto/ztna_grpc.pb.go (gRPC interfaces)
```

**Then we'll build**:
1. Controller gRPC server with mTLS
2. SQLite database integration
3. Stream manager (track connected agents)
4. Command routing logic

## Testing mTLS (Manual)

Want to test the certificates manually? Use OpenSSL:

**Start a test TLS server**:
```bash
# Controller-side test
openssl s_server \
  -accept 50051 \
  -cert certs/controller/controller.crt \
  -key certs/controller/controller.key \
  -CAfile certs/ca/ca.crt \
  -verify_return_error \
  -Verify 1
```

**Connect as agent**:
```bash
# Agent-side test
openssl s_client \
  -connect localhost:50051 \
  -cert certs/agents/dev-machine.crt \
  -key certs/agents/dev-machine.key \
  -CAfile certs/ca/ca.crt
```

If both commands succeed with "Verify return code: 0 (ok)", mTLS is working!

## Security Notes

### Private Key Protection

**⚠️ CRITICAL FILES** (never share, never commit to git):
- `certs/ca/ca.key` - Anyone with this can create valid certificates
- `certs/controller/controller.key` - Protects controller
- `certs/agents/*.key` - Protects each agent

**Permissions**:
```bash
chmod 600 certs/ca/ca.key
chmod 600 certs/controller/controller.key
chmod 600 certs/agents/*.key
```

### Certificate Distribution

**What to copy to agent machines**:
```
/etc/ztna/
├── ca.crt           (Root CA - public, OK to share)
├── agent.crt        (This agent's cert - public)
└── agent.key        (This agent's key - KEEP SECRET)
```

**What to keep on controller machine**:
```
/etc/ztna/
├── ca.crt           (Root CA)
├── controller.crt   (Controller cert)
└── controller.key   (Controller key - KEEP SECRET)
```

## Troubleshooting

### "Certificate verify failed"
- Check that CA cert is the same on both sides
- Verify cert was signed by this CA: `openssl verify -CAfile ca.crt agent.crt`

### "Certificate expired"
- Agent certs are valid 90 days, regenerate with `./3-generate-agent.sh`
- Controller cert valid 1 year, regenerate with `./2-generate-controller.sh`

### "Wrong certificate type"
- Controller must have serverAuth
- Agent must have clientAuth
- Run `./4-test-certificates.sh` to verify

## Project Status

✅ **Phase 1 Complete**: Certificates + Protocol  
⏳ **Phase 2 Next**: Controller Implementation  
⏳ **Phase 3**: Agent Implementation  
⏳ **Phase 4**: CLI Tool  
⏳ **Phase 5**: Testing & Hardening

**Estimated completion**: 4-6 weeks total (2 days done)

---

**Ready to continue?** Let me know and we'll start Phase 2: Building the controller server!
