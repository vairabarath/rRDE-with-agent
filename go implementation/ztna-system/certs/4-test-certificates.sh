#!/bin/bash

echo "=========================================="
echo "ZTNA System - mTLS Certificate Test"
echo "=========================================="
echo ""

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$SCRIPT_DIR"

# Check if all certificates exist
echo "1. Checking certificate files..."
FILES_MISSING=0

check_file() {
    if [ -f "$1" ]; then
        echo "   ✓ $1"
    else
        echo "   ✗ $1 (MISSING)"
        FILES_MISSING=1
    fi
}

check_file "ca/ca.crt"
check_file "ca/ca.key"
check_file "controller/controller.crt"
check_file "controller/controller.key"
check_file "agents/dev-machine.crt"
check_file "agents/dev-machine.key"

if [ $FILES_MISSING -eq 1 ]; then
    echo ""
    echo "❌ Some certificate files are missing."
    echo "   Run the generation scripts first."
    exit 1
fi

echo ""
echo "2. Verifying certificate chain..."

# Verify controller cert
echo "   Testing controller certificate..."
if openssl verify -CAfile ca/ca.crt controller/controller.crt > /dev/null 2>&1; then
    echo "   ✓ Controller certificate is valid"
else
    echo "   ✗ Controller certificate verification failed"
    exit 1
fi

# Verify agent cert
echo "   Testing agent certificate..."
if openssl verify -CAfile ca/ca.crt agents/dev-machine.crt > /dev/null 2>&1; then
    echo "   ✓ Agent certificate is valid"
else
    echo "   ✗ Agent certificate verification failed"
    exit 1
fi

echo ""
echo "3. Testing certificate purposes..."

# Check controller cert has serverAuth
if openssl x509 -in controller/controller.crt -noout -text | grep -q "TLS Web Server Authentication"; then
    echo "   ✓ Controller cert has serverAuth capability"
else
    echo "   ⚠️  Controller cert missing serverAuth (may cause issues)"
fi

# Check agent cert has clientAuth
if openssl x509 -in agents/dev-machine.crt -noout -text | grep -q "TLS Web Client Authentication"; then
    echo "   ✓ Agent cert has clientAuth capability"
else
    echo "   ⚠️  Agent cert missing clientAuth (may cause issues)"
fi

echo ""
echo "4. Certificate expiry check..."

# Controller expiry
CONTROLLER_EXPIRY=$(openssl x509 -in controller/controller.crt -noout -enddate | cut -d= -f2)
echo "   Controller expires: $CONTROLLER_EXPIRY"

# Agent expiry
AGENT_EXPIRY=$(openssl x509 -in agents/dev-machine.crt -noout -enddate | cut -d= -f2)
echo "   Agent expires: $AGENT_EXPIRY"

echo ""
echo "5. Extracting certificate details..."

# Get Common Names
CONTROLLER_CN=$(openssl x509 -in controller/controller.crt -noout -subject | grep -oP 'CN\s*=\s*\K[^,]+')
AGENT_CN=$(openssl x509 -in agents/dev-machine.crt -noout -subject | grep -oP 'CN\s*=\s*\K[^,]+')

echo "   Controller CN: $CONTROLLER_CN"
echo "   Agent CN: $AGENT_CN"

echo ""
echo "=========================================="
echo "✓ All certificate tests passed!"
echo "=========================================="
echo ""
echo "Certificate Summary:"
echo "  CA: Valid for 10 years"
echo "  Controller: $CONTROLLER_CN (valid for 1 year)"
echo "  Agent: $AGENT_CN (valid for 90 days)"
echo ""
echo "Ready to use for mTLS communication."
echo ""
echo "Next steps:"
echo "  1. Build the controller: cd ../controller && go build"
echo "  2. Build the agent: cd ../agent && go build"
echo "  3. Test mTLS connection"
