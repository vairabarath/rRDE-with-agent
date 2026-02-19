#!/bin/bash
set -e

echo "=========================================="
echo "Building ZTNA Controller"
echo "=========================================="
echo ""

# Check if we're in the right directory
if [ ! -f "main.go" ]; then
    echo "❌ Error: main.go not found. Run this script from the controller directory."
    exit 1
fi

echo "Step 1: Checking Go installation..."
if ! command -v go &> /dev/null; then
    echo "❌ Error: Go is not installed."
    echo "   Install from: https://go.dev/dl/"
    exit 1
fi

GO_VERSION=$(go version | awk '{print $3}')
echo "   ✓ Go found: $GO_VERSION"
echo ""

echo "Step 2: Checking build dependencies..."
# Check if sqlite3 dev libraries are available (needed for mattn/go-sqlite3)
if ! pkg-config --exists sqlite3 2>/dev/null; then
    echo "⚠️  Warning: sqlite3 development libraries not found."
    echo "   If build fails, install with:"
    echo "   Ubuntu/Debian: sudo apt-get install -y build-essential libsqlite3-dev"
    echo "   macOS: brew install sqlite3"
    echo ""
fi

echo "Step 3: Cleaning cache..."
go clean -cache -modcache -testcache 2>/dev/null || true
echo "   ✓ Cache cleaned"
echo ""

echo "Step 4: Setting up proto module..."
cd ../proto
if [ ! -f "go.mod" ]; then
    echo "❌ Error: proto/go.mod not found"
    exit 1
fi

echo "   - Running go mod tidy for proto..."
go mod tidy
echo "   ✓ Proto module ready"
echo ""

echo "Step 5: Setting up controller module..."
cd ../controller

echo "   - Running go mod tidy..."
go mod tidy
echo "   ✓ Dependencies resolved"
echo ""

echo "Step 6: Downloading dependencies..."
go mod download
echo "   ✓ Dependencies downloaded"
echo ""

echo "Step 7: Verifying dependencies..."
go mod verify
echo "   ✓ All dependencies verified"
echo ""

echo "Step 8: Building controller..."
go build -v -o ztna-controller

if [ -f "ztna-controller" ]; then
    echo "   ✓ Build successful!"
    echo ""
    echo "=========================================="
    echo "✓ Controller built successfully"
    echo "=========================================="
    echo ""
    echo "Binary location: ./ztna-controller"
    echo "Binary size: $(du -h ztna-controller | cut -f1)"
    echo ""
    echo "To run:"
    echo "  ./ztna-controller --config config.yaml"
    echo ""
else
    echo "❌ Build failed - binary not created"
    exit 1
fi
