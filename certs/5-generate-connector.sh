#!/bin/bash
set -e

echo "=========================================="
echo "ZTNA System - Connector Certificate"
echo "=========================================="
echo ""

# Configuration
COUNTRY="US"
STATE="California"
CITY="San Francisco"
ORG="ZTNA System"
OU="Connector"
CN="${CONNECTOR_CN:-connector.local}"
VALIDITY_DAYS=365 # 1 year

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
CONNECTOR_DIR="$SCRIPT_DIR/connector"
mkdir -p "$CONNECTOR_DIR"

# Check if CA exists
if [ ! -f "$SCRIPT_DIR/ca/ca.key" ] || [ ! -f "$SCRIPT_DIR/ca/ca.crt" ]; then
  echo "Error: CA not found. Run 1-generate-ca.sh first."
  exit 1
fi

cd "$CONNECTOR_DIR"

echo "1. Generating Connector private key..."
openssl genrsa -out connector.key 4096
chmod 600 connector.key
echo "   OK: connector.key (4096 bits)"

echo ""
echo "2. Generating Certificate Signing Request (CSR)..."
openssl req -new -key connector.key -out connector.csr \
  -subj "/C=$COUNTRY/ST=$STATE/L=$CITY/O=$ORG/OU=$OU/CN=$CN"
echo "   OK: connector.csr"

cat > connector.ext <<EOF
basicConstraints=CA:FALSE
keyUsage = digitalSignature, keyEncipherment
extendedKeyUsage = serverAuth, clientAuth
subjectAltName = @alt_names

[alt_names]
DNS.1 = connector.local
DNS.2 = localhost
IP.1 = 127.0.0.1
EOF

echo ""
echo "3. Signing certificate with CA..."
openssl x509 -req -in connector.csr \
  -CA ../ca/ca.crt \
  -CAkey ../ca/ca.key \
  -CAserial ../ca/ca.srl \
  -out connector.crt \
  -days $VALIDITY_DAYS \
  -sha256 \
  -extfile connector.ext
echo "   OK: connector.crt (valid for $VALIDITY_DAYS days)"

echo ""
echo "4. Verifying certificate..."
openssl verify -CAfile ../ca/ca.crt connector.crt

echo ""
echo "5. Certificate Information:"
echo "=========================================="
openssl x509 -in connector.crt -noout -subject
openssl x509 -in connector.crt -noout -ext subjectAltName
echo "=========================================="

rm -f connector.csr connector.ext

echo ""
echo "Connector certificate created:"
echo "  - $CONNECTOR_DIR/connector.crt"
echo "  - $CONNECTOR_DIR/connector.key"
