#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

echo "╔════════════════════════════════════════════════════════════════╗"
echo "║     Sui RPC Shard - Development Cluster Startup               ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""

# Step 1: Cleanup existing processes
echo "==> Step 1: Cleaning up existing processes..."
"$SCRIPT_DIR/cleanup-nats.sh"

echo ""
echo "==> Step 2: Starting Docker NATS cluster..."
cd "$PROJECT_ROOT/deployment"
docker compose -f docker-compose.nats.yml up -d

echo ""
echo "==> Step 3: Waiting for NATS to be healthy (15 seconds)..."
sleep 15

echo ""
echo "==> Step 4: Verifying NATS status..."
docker ps --filter "name=nats" --format "table {{.Names}}\t{{.Status}}"

echo ""
echo "==> Step 5: Checking baseline resource usage..."
CPU_USAGE=$(top -bn1 | grep "Cpu(s)" | sed "s/.*, *\([0-9.]*\)%* id.*/\1/" | awk '{print 100 - $1}')
MEM_INFO=$(free -h | grep "Mem:" | awk '{print $3 " / " $2}')
echo "  CPU: ${CPU_USAGE}%"
echo "  Memory: ${MEM_INFO}"

echo ""
echo "╔════════════════════════════════════════════════════════════════╗"
echo "║                    ✅ NATS Ready!                              ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""
echo "Next steps:"
echo "  1. Open a new terminal and run: ./scripts/dev.sh rpc"
echo "  2. Open another terminal and run: ./scripts/dev.sh node"
echo "  3. Monitor resources: ./scripts/monitor-resources.sh"
echo ""
echo "To stop everything:"
echo "  ./scripts/cleanup-nats.sh"
echo ""

