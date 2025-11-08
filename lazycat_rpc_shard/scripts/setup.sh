#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

echo "==> Lazycat RPC Shard - Setup"
echo ""

cd "$PROJECT_ROOT"

echo "==> Checking Go installation..."
if ! command -v go &> /dev/null; then
    echo "    ERROR: Go is not installed"
    echo "    Please install Go 1.21 or later from https://golang.org/dl/"
    exit 1
fi

GO_VERSION=$(go version | awk '{print $3}' | sed 's/go//')
echo "    ✓ Go $GO_VERSION installed"

echo ""
echo "==> Checking dependencies..."
if [ ! -f go.mod ]; then
    echo "    ERROR: go.mod not found"
    exit 1
fi

echo "    Downloading dependencies..."
go mod download
go mod verify
echo "    ✓ Dependencies verified"

echo ""
echo "==> Setting up configuration..."
if [ ! -f .env ]; then
    if [ -f .env.example ]; then
        cp .env.example .env
        echo "    ✓ Created .env from .env.example"
        echo "    ⚠ Please review and update .env with your settings"
    else
        echo "    ⚠ .env.example not found, skipping .env creation"
    fi
else
    echo "    ✓ .env already exists"
fi

if [ ! -f runtime/.env ]; then
    if [ -f runtime/.env.node.example ]; then
        cp runtime/.env.node.example runtime/.env
        echo "    ✓ Created runtime/.env from runtime/.env.node.example"
    fi
else
    echo "    ✓ runtime/.env already exists"
fi

echo ""
echo "==> Creating directories..."
mkdir -p bin
mkdir -p data
mkdir -p backups
echo "    ✓ Directories created"

echo ""
echo "==> Installing development tools..."
if command -v protoc &> /dev/null; then
    echo "    ✓ protoc already installed"
else
    echo "    ⚠ protoc not found (required for gRPC development)"
    echo "      Install from: https://grpc.io/docs/protoc-installation/"
fi

echo "    Installing Go tools..."
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
echo "    ✓ Go tools installed"

echo ""
echo "==> Running tests..."
if go test -timeout 30s ./... > /dev/null 2>&1; then
    echo "    ✓ All tests passed"
else
    echo "    ⚠ Some tests failed (this may be expected if external dependencies are not available)"
fi

echo ""
echo "==> Building binaries..."
"$SCRIPT_DIR/build.sh"

echo ""
echo "==> Setup complete!"
echo ""
echo "Next steps:"
echo "  1. Review and update .env with your configuration"
echo "  2. Review and update runtime/.env for node configuration"
echo "  3. Start RPC server: ./scripts/dev.sh rpc"
echo "  4. Start node server:  ./scripts/dev.sh node"
echo ""
echo "For production deployment:"
echo "  1. Build: ./scripts/build.sh"
echo "  2. Run:   ./bin/guppy_rpc (RPC server)"
echo "  3. Run:   ./bin/node (Node server)"
echo ""
echo "Useful commands:"
echo "  ./scripts/test.sh              - Run tests"
echo "  ./scripts/health-check.sh      - Check service health"
echo "  ./scripts/db-backup.sh         - Backup databases"
echo "  ./scripts/clean.sh             - Clean build artifacts"

