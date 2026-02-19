#!/bin/bash
set -e

# Usage: ./3-generate-agent.sh <agent-name>
# Example: ./3-generate-agent.sh dev-machine

if [ -z "$1" ]; then
    echo "Usage: $0 <agent-name>"
    echo "Example: $0 dev-machine"
    exit 1
fi

AGENT_NAME=$1

echo "=========================================="
echo "ZTNA System - Agent Certificate"
echo "Agent: $AGENT_NAME"
echo "=========================================="
echo ""

# Configuration
COUNTRY="US"
STATE="California"
CITY="San Francisco"
ORG="ZTNA System"
OU="Agent"
CN="agent-$AGENT_NAME"
VALIDITY_DAYS=90  # 90 days (shorter for agents)

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

# Check if CA exists
if [ ! -f "$SCRIPT_DIR/ca/ca.key" ] || [ ! -f "$SCRIPT_DIR/ca/ca.crt" ]; then
    echo "❌ Error: CA not found. Run 1-generate-ca.sh first."
    exit 1
fi

cd "$SCRIPT_DIR/agents"

# Check if agent cert already exists
if [ -f "$AGENT_NAME.crt" ]; then
    echo "⚠️  Certificate for $AGENT_NAME already exists!"
    read -p "Overwrite? (y/N): " -n 1 -r
    echo
    if [[ ! $REPLY =~ ^[Yy]$ ]]; then
        echo "Cancelled."
        exit 1
    fi
fi

# Generate private key for agent
echo "1. Generating Agent private key..."
openssl genrsa -out $AGENT_NAME.key 4096
chmod 600 $AGENT_NAME.key
echo "   ✓ Private key generated: $AGENT_NAME.key (4096 bits)"

# Generate certificate signing request (CSR)
echo ""
echo "2. Generating Certificate Signing Request (CSR)..."
openssl req -new -key $AGENT_NAME.key -out $AGENT_NAME.csr \
  -subj "/C=$COUNTRY/ST=$STATE/L=$CITY/O=$ORG/OU=$OU/CN=$CN"
echo "   ✓ CSR generated: $AGENT_NAME.csr"

# Create extension file for client authentication
cat > $AGENT_NAME.ext << EOF
basicConstraints=CA:FALSE
keyUsage = digitalSignature, keyEncipherment
extendedKeyUsage = clientAuth
EOF

# Sign the CSR with CA
echo ""
echo "3. Signing certificate with CA..."
openssl x509 -req -in $AGENT_NAME.csr \
  -CA ../ca/ca.crt \
  -CAkey ../ca/ca.key \
  -CAserial ../ca/ca.srl \
  -out $AGENT_NAME.crt \
  -days $VALIDITY_DAYS \
  -sha256 \
  -extfile $AGENT_NAME.ext

echo "   ✓ Certificate signed: $AGENT_NAME.crt (valid for $VALIDITY_DAYS days)"

# Verify the certificate
echo ""
echo "4. Verifying certificate..."
openssl verify -CAfile ../ca/ca.crt $AGENT_NAME.crt
echo ""

# Display certificate info
echo "5. Certificate Information:"
echo "=========================================="
openssl x509 -in $AGENT_NAME.crt -noout -text | grep -A 2 "Subject:"
openssl x509 -in $AGENT_NAME.crt -noout -text | grep -A 2 "Validity"
echo "=========================================="

# Clean up
rm $AGENT_NAME.csr $AGENT_NAME.ext

echo ""
echo "✓ Agent certificate for '$AGENT_NAME' created!"
echo ""
echo "Files created:"
echo "  - $AGENT_NAME.key (agent private key)"
echo "  - $AGENT_NAME.crt (agent certificate)"
echo ""
echo "Distribution instructions:"
echo "  1. Copy these files to the agent machine:"
echo "     - $AGENT_NAME.key → /etc/ztna/agent.key"
echo "     - $AGENT_NAME.crt → /etc/ztna/agent.crt"
echo "     - ../ca/ca.crt → /etc/ztna/ca.crt"
echo ""
echo "  2. Set proper permissions:"
echo "     chmod 600 /etc/ztna/agent.key"
echo "     chmod 644 /etc/ztna/agent.crt"
echo "     chmod 644 /etc/ztna/ca.crt"
echo ""
echo "To create more agents, run:"
echo "  $0 <another-agent-name>"
