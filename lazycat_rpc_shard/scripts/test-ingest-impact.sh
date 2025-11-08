#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

echo "╔════════════════════════════════════════════════════════════════╗"
echo "║     Testing NATS Ingestion Impact (ENABLE_INGEST=true)        ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""

# Find node process
NODE_PID=$(ps aux | grep -E 'e46dc7d7c79b99d145567f4f4587ddad1efaeace1ead52e5e9c0f0d8049dc7a1-d/node' | grep -v grep | awk '{print $2}' | head -1)

if [ -z "$NODE_PID" ]; then
    echo "❌ Node process not found!"
    echo ""
    echo "Please start the node first:"
    echo "  ./scripts/dev.sh node"
    exit 1
fi

echo "✅ Found node process: PID $NODE_PID"
echo ""
echo "Monitoring for 30 seconds..."
echo "Press Ctrl+C to stop early"
echo ""

# Monitor for 30 seconds
for i in {1..10}; do
    echo "─────────────────────────────────────────────────────────────────"
    echo "Sample $i/10 ($(date '+%H:%M:%S'))"
    echo ""
    
    # CPU and Memory for node process
    NODE_STATS=$(ps -p $NODE_PID -o %cpu,%mem,rss 2>/dev/null || echo "0.0 0.0 0")
    NODE_CPU=$(echo $NODE_STATS | awk '{print $1}')
    NODE_MEM=$(echo $NODE_STATS | awk '{print $2}')
    NODE_RSS=$(echo $NODE_STATS | awk '{print $3}')
    
    if [ "$NODE_CPU" = "0.0" ] && [ "$NODE_MEM" = "0.0" ]; then
        echo "❌ Node process died! (PID $NODE_PID no longer exists)"
        exit 1
    fi
    
    # Overall system
    TOTAL_CPU=$(top -bn1 | grep "Cpu(s)" | sed "s/.*, *\([0-9.]*\)%* id.*/\1/" | awk '{print 100 - $1}')
    TOTAL_MEM=$(free -h | grep "Mem:" | awk '{print $3 " / " $2}')
    
    echo "  Node Process:"
    echo "    CPU:    ${NODE_CPU}%"
    echo "    Memory: ${NODE_MEM}% ($(echo "scale=0; $NODE_RSS/1024" | bc) MB)"
    echo ""
    echo "  System Total:"
    echo "    CPU:    ${TOTAL_CPU}%"
    echo "    Memory: ${TOTAL_MEM}"
    echo ""
    
    # Alert if high CPU
    if (( $(echo "$NODE_CPU > 50" | bc -l) )); then
        echo "  🚨 HIGH CPU DETECTED: ${NODE_CPU}%"
    fi
    
    sleep 3
done

echo ""
echo "╔════════════════════════════════════════════════════════════════╗"
echo "║                    Monitoring Complete                         ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""
echo "Summary:"
echo "  - Node is still running (PID: $NODE_PID)"
echo "  - Final CPU: ${NODE_CPU}%"
echo "  - Final Memory: $(echo "scale=0; $NODE_RSS/1024" | bc) MB"
echo ""

if (( $(echo "$NODE_CPU > 50" | bc -l) )); then
    echo "⚠️  High CPU usage detected!"
    echo ""
    echo "This is expected when ENABLE_INGEST=true without a publisher."
    echo "The IngestService is polling NATS waiting for messages."
    echo ""
    echo "To fix:"
    echo "  1. Stop node (Ctrl+C in node terminal)"
    echo "  2. Disable ingestion: sed -i 's/ENABLE_INGEST=true/ENABLE_INGEST=false/' runtime/.env"
    echo "  3. Restart node: ./scripts/dev.sh node"
else
    echo "✅ CPU usage is normal!"
fi

