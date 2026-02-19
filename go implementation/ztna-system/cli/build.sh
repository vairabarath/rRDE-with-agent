#!/bin/bash
set -e

echo "=========================================="
echo "Building ZTNA CLI"
echo "=========================================="
echo ""

# Check if we're in the right directory
if [ ! -f "main.go" ]; then
  echo "❌ Error: main.go not found. Run this script from the cli directory."
  exit 1
fi

echo "Step 1: Checking Go installation..."
if ! command -v go &>/dev/null; then
  echo "❌ Error: Go is not installed."
  exit 1
fi

GO_VERSION=$(go version | awk '{print $3}')
echo "   ✓ Go found: $GO_VERSION"
echo ""

echo "Step 2: Running go mod tidy..."
go mod tidy
echo "   ✓ Dependencies resolved"
echo ""

echo "Step 3: Downloading dependencies..."
go mod download
echo "   ✓ Dependencies downloaded"
echo ""

echo "Step 4: Building CLI..."
go build -v -o ztna-cli

if [ -f "ztna-cli" ]; then
  echo "   ✓ Build successful!"
  echo ""
  echo "=========================================="
  echo "✓ CLI built successfully"
  echo "=========================================="
  echo ""
  echo "Binary location: ./ztna-cli"
  echo "Binary size: $(du -h ztna-cli | cut -f1)"
  echo ""
  echo "Usage:"
  echo "  ./ztna-cli --help"
  echo "  ./ztna-cli agents list"
  echo "  ./ztna-cli protect --agent <id> --port 5173"
  echo ""
else
  echo "❌ Build failed - binary not created"
  exit 1
fi
