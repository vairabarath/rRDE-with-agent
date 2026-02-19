#!/bin/bash
set -e

echo "=========================================="
echo "ZTNA System - Controller Certificate"
echo "=========================================="
echo ""

# Configuration
COUNTRY="US"
STATE="California"
CITY="San Francisco"
ORG="ZTNA System"
OU="Controller"
CN="controller.local"
VALIDITY_DAYS=365 # 1 year

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

# Check if CA exists
if [ ! -f "$SCRIPT_DIR/ca/ca.key" ] || [ ! -f "$SCRIPT_DIR/ca/ca.crt" ]; then
  echo "❌ Error: CA not found. Run 1-generate-ca.sh first."
  exit 1
fi

cd "$SCRIPT_DIR/controller"

# Generate private key for controller
echo "1. Generating Controller private key..."
openssl genrsa -out controller.key 4096
chmod 600 controller.key
echo "   ✓ Private key generated: controller.key (4096 bits)"

# Generate certificate signing request (CSR)
echo ""
echo "2. Generating Certificate Signing Request (CSR)..."
openssl req -new -key controller.key -out controller.csr \
  -subj "/C=$COUNTRY/ST=$STATE/L=$CITY/O=$ORG/OU=$OU/CN=$CN"
echo "   ✓ CSR generated: controller.csr"

# Create extension file for server authentication
cat >controller.ext <<EOF
basicConstraints=CA:FALSE
keyUsage = digitalSignature, keyEncipherment
extendedKeyUsage = serverAuth
subjectAltName = @alt_names

[alt_names]
DNS.1 = controller.local
DNS.2 = localhost
IP.1 = 127.0.0.1
IP.2 = 192.168.1.213
# Add more IPs as needed:
# IP.3 = 10.0.0.100
# Or use your actual LAN IP
EOF

# Sign the CSR with CA
echo ""
echo "3. Signing certificate with CA..."
openssl x509 -req -in controller.csr \
  -CA ../ca/ca.crt \
  -CAkey ../ca/ca.key \
  -CAserial ../ca/ca.srl \
  -out controller.crt \
  -days $VALIDITY_DAYS \
  -sha256 \
  -extfile controller.ext

echo "   ✓ Certificate signed: controller.crt (valid for $VALIDITY_DAYS days)"

# Verify the certificate
echo ""
echo "4. Verifying certificate..."
openssl verify -CAfile ../ca/ca.crt controller.crt
echo ""

# Display certificate info
echo "5. Certificate Information:"
echo "=========================================="
openssl x509 -in controller.crt -noout -text | grep -A 2 "Subject:"
openssl x509 -in controller.crt -noout -text | grep -A 2 "Validity"
openssl x509 -in controller.crt -noout -text | grep -A 5 "X509v3 Subject Alternative Name"
echo "=========================================="

# Clean up
rm controller.csr controller.ext

echo ""
echo "✓ Controller certificate setup complete!"
echo ""
echo "Files created:"
echo "  - controller.key (server private key)"
echo "  - controller.crt (server certificate)"
echo ""
echo "Next: Run 3-generate-agent.sh to create agent certificates"
