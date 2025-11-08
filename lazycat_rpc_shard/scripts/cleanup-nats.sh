#!/usr/bin/env bash
set -euo pipefail

echo "==> Cleaning up all NATS instances..."
echo ""

# Stop native NATS (requires sudo)
echo "==> Stopping native NATS servers (requires sudo password)..."
sudo pkill -9 nats-server 2>/dev/null && echo "✅ Native NATS stopped" || echo "⚠️  No native NATS running"

# Stop Docker NATS
echo ""
echo "==> Stopping Docker NATS containers..."
docker stop nats-1 nats-2 nats-3 2>/dev/null && echo "✅ Docker NATS stopped" || echo "⚠️  No Docker NATS running"
docker rm nats-1 nats-2 nats-3 2>/dev/null || true

echo ""
echo "==> Verification:"
echo "Native NATS processes: $(ps aux | grep -E 'nats-server' | grep -v grep | wc -l)"
echo "Docker NATS containers: $(docker ps -a | grep nats | wc -l)"

echo ""
echo "✅ Cleanup complete!"

