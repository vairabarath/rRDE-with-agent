#!/bin/bash
set -e

echo "=========================================="
echo "ZTNA System - Root CA Generation"
echo "=========================================="
echo ""

# Configuration
COUNTRY="US"
STATE="California"
CITY="San Francisco"
ORG="ZTNA System"
OU="Security"
CN="ZTNA Root CA"
VALIDITY_DAYS=3650  # 10 years

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$SCRIPT_DIR/ca"

# Generate private key for CA
echo "1. Generating Root CA private key..."
openssl genrsa -out ca.key 4096
chmod 600 ca.key
echo "   ✓ Private key generated: ca.key (4096 bits)"

# Generate self-signed certificate for CA
echo ""
echo "2. Generating Root CA certificate..."
openssl req -new -x509 -days $VALIDITY_DAYS -key ca.key -out ca.crt \
  -subj "/C=$COUNTRY/ST=$STATE/L=$CITY/O=$ORG/OU=$OU/CN=$CN"

echo "   ✓ Certificate generated: ca.crt (valid for $VALIDITY_DAYS days)"

# Create serial number file
echo "1000" > ca.srl

# Display certificate info
echo ""
echo "3. Certificate Information:"
echo "=========================================="
openssl x509 -in ca.crt -noout -text | grep -A 2 "Subject:"
openssl x509 -in ca.crt -noout -text | grep -A 2 "Validity"
echo "=========================================="

echo ""
echo "✓ Root CA setup complete!"
echo ""
echo "Files created:"
echo "  - ca.key (KEEP THIS SECRET!)"
echo "  - ca.crt (distribute to all agents and controller)"
echo "  - ca.srl (serial number tracker)"
echo ""
echo "⚠️  WARNING: Keep ca.key secure! Anyone with this can create valid certificates."
