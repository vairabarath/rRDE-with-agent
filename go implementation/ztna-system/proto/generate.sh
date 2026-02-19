#!/bin/bash
set -e

echo "=========================================="
echo "Generating Go code from Protocol Buffers"
echo "=========================================="
echo ""

# Check if protoc is installed
if ! command -v protoc &>/dev/null; then
  echo "❌ Error: protoc (Protocol Buffer compiler) is not installed."
  echo ""
  echo "Install instructions:"
  echo "  Ubuntu/Debian: sudo apt install -y protobuf-compiler"
  echo "  macOS: brew install protobuf"
  echo "  Or download from: https://github.com/protocolbuffers/protobuf/releases"
  exit 1
fi

# Check if protoc-gen-go is installed
if ! command -v protoc-gen-go &>/dev/null; then
  echo "❌ Error: protoc-gen-go is not installed."
  echo ""
  echo "Install with:"
  echo "  go install google.golang.org/protobuf/cmd/protoc-gen-go@latest"
  exit 1
fi

# Check if protoc-gen-go-grpc is installed
if ! command -v protoc-gen-go-grpc &>/dev/null; then
  echo "❌ Error: protoc-gen-go-grpc is not installed."
  echo ""
  echo "Install with:"
  echo "  go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest"
  exit 1
fi

echo "1. Checking tools..."
echo "   ✓ protoc version: $(protoc --version)"
echo "   ✓ protoc-gen-go found"
echo "   ✓ protoc-gen-go-grpc found"
echo ""

echo "2. Generating Go code..."
protoc --go_out=. --go_opt=paths=source_relative \
  --go-grpc_out=. --go-grpc_opt=paths=source_relative \
  ztna.proto

echo "   ✓ Generated: proto/ztna.pb.go (message definitions)"
echo "   ✓ Generated: proto/ztna_grpc.pb.go (gRPC service)"
echo ""

echo "=========================================="
echo "✓ Code generation complete!"
echo "=========================================="
echo ""
echo "Generated files:"
ls -lh *.pb.go
echo ""
echo "You can now:"
echo "  - Build the controller: cd controller && go build"
echo "  - Build the agent: cd agent && go build"
