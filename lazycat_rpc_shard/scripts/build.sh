#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
BIN_DIR="$PROJECT_ROOT/bin"

VERSION="${VERSION:-dev}"
COMMIT="${COMMIT:-$(git rev-parse --short HEAD 2>/dev/null || echo 'unknown')}"
BUILD_TIME="$(date -u '+%Y-%m-%d_%H:%M:%S')"

echo "==> Building Lazycat RPC Shard"
echo "    Version:    $VERSION"
echo "    Commit:     $COMMIT"
echo "    Build Time: $BUILD_TIME"
echo ""

mkdir -p "$BIN_DIR"

LDFLAGS="-s -w"
LDFLAGS="$LDFLAGS -X main.Version=$VERSION"
LDFLAGS="$LDFLAGS -X main.Commit=$COMMIT"
LDFLAGS="$LDFLAGS -X main.BuildTime=$BUILD_TIME"

echo "==> Building RPC Server..."
CGO_ENABLED=0 go build \
    -ldflags "$LDFLAGS" \
    -o "$BIN_DIR/guppy_rpc" \
    "$PROJECT_ROOT/runtime/rpc_server.go"

echo "==> Building Node Server..."
CGO_ENABLED=1 go build \
    -ldflags "$LDFLAGS" \
    -o "$BIN_DIR/node" \
    "$PROJECT_ROOT/runtime/node.go"

echo ""
echo "==> Build complete!"
echo "    RPC Server: $BIN_DIR/guppy_rpc ($(du -h "$BIN_DIR/guppy_rpc" | cut -f1))"
echo "    Node:       $BIN_DIR/node ($(du -h "$BIN_DIR/node" | cut -f1))"

