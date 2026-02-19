#!/bin/bash
set -e

echo "=========================================="
echo "ZTNA LAN Deployment - Quick Setup"
echo "=========================================="
echo ""

# Check if running as root (needed for firewall)
if [ "$EUID" -ne 0 ]; then
  echo "⚠️  Note: You may need sudo for firewall configuration"
fi

# Step 1: Detect LAN IP
echo "Step 1: Detecting your LAN IP address..."
LAN_IP=$(hostname -I | awk '{print $1}')
echo "  Detected IP: $LAN_IP"
echo ""

read -p "Is this the correct IP for your controller? (y/n): " -n 1 -r
echo
if [[ ! $REPLY =~ ^[Yy]$ ]]; then
  read -p "Enter your controller's LAN IP: " LAN_IP
fi

echo "  Using IP: $LAN_IP"
echo ""

# Step 2: Check if certificates need regeneration
echo "Step 2: Checking controller certificate..."
if [ -f "certs/controller/controller.crt" ]; then
  if openssl x509 -in certs/controller/controller.crt -noout -text | grep -q "$LAN_IP"; then
    echo "  ✓ Certificate already includes $LAN_IP"
  else
    echo "  ⚠️  Certificate does NOT include $LAN_IP"
    read -p "Regenerate controller certificate? (y/n): " -n 1 -r
    echo
    if [[ $REPLY =~ ^[Yy]$ ]]; then
      echo "  Regenerating certificate..."

      # Update certificate generation script
      sed -i "s/IP.2 = .*/IP.2 = $LAN_IP/" certs/2-generate-controller.sh

      # Backup old cert
      if [ -f "certs/controller/controller.crt" ]; then
        mv certs/controller/controller.crt certs/controller/controller.crt.backup
        mv certs/controller/controller.key certs/controller/controller.key.backup
        echo "  Old certificate backed up"
      fi

      # Generate new cert
      cd certs
      ./2-generate-controller.sh
      cd ..

      echo "  ✓ New certificate generated with IP: $LAN_IP"
    fi
  fi
else
  echo "  ⚠️  No controller certificate found. Please run:"
  echo "     cd certs && ./1-generate-ca.sh && ./2-generate-controller.sh"
  exit 1
fi
echo ""

# Step 3: Configure firewall
echo "Step 3: Configuring firewall..."
read -p "Configure firewall to allow ports 50051 and 8080? (y/n): " -n 1 -r
echo
if [[ $REPLY =~ ^[Yy]$ ]]; then
  # Check which firewall is in use
  if command -v ufw &>/dev/null; then
    echo "  Using UFW..."
    sudo ufw allow 50051/tcp comment 'ZTNA gRPC'
    sudo ufw allow 8080/tcp comment 'ZTNA HTTP API'
    echo "  ✓ UFW rules added"
  elif command -v iptables &>/dev/null; then
    echo "  Using iptables..."
    sudo iptables -A INPUT -p tcp --dport 50051 -j ACCEPT
    sudo iptables -A INPUT -p tcp --dport 8080 -j ACCEPT
    echo "  ✓ iptables rules added"
    echo "  ⚠️  Remember to save: sudo iptables-save > /etc/iptables/rules.v4"
  else
    echo "  ⚠️  No firewall detected. You may need to manually configure."
  fi
else
  echo "  Skipped. You'll need to manually allow ports 50051 and 8080"
fi
echo ""

# Step 4: Rebuild controller
echo "Step 4: Rebuilding controller with LAN support..."
cd controller
if go build -o ztna-controller; then
  echo "  ✓ Controller rebuilt successfully"
else
  echo "  ✗ Build failed. Check Go installation."
  exit 1
fi
cd ..
echo ""

# Step 5: Summary
echo "=========================================="
echo "✓ LAN Setup Complete!"
echo "=========================================="
echo ""
echo "Controller Configuration:"
echo "  - LAN IP: $LAN_IP"
echo "  - gRPC Port: 50051"
echo "  - HTTP API Port: 8080"
echo ""
echo "Next Steps:"
echo ""
echo "1. Start Controller:"
echo "   cd controller"
echo "   ./ztna-controller --config config.yaml"
echo ""
echo "2. On Remote Agent Machines:"
echo "   - Generate agent certificate:"
echo "     cd certs && ./3-generate-agent.sh <agent-name>"
echo ""
echo "   - Copy to agent machine:"
echo "     - ca/ca.crt"
echo "     - agents/<agent-name>.crt"
echo "     - agents/<agent-name>.key"
echo ""
echo "   - Update agent config.yaml:"
echo "     controller:"
echo "       address: \"$LAN_IP:50051\""
echo ""
echo "3. Test from CLI:"
echo "   ./ztna-cli --controller http://$LAN_IP:8080 agents list"
echo ""
echo "4. Verify ports are open:"
echo "   nc -zv $LAN_IP 50051"
echo "   curl http://$LAN_IP:8080/api/agents"
echo ""
echo "See docs/LAN_DEPLOYMENT.md for detailed instructions."
echo ""
