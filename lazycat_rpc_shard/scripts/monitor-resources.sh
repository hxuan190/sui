#!/usr/bin/env bash

echo "==> System Resource Monitor"
echo "==> Press Ctrl+C to stop"
echo ""

while true; do
    clear
    echo "╔════════════════════════════════════════════════════════════════╗"
    echo "║           Sui RPC Shard - Resource Monitor                    ║"
    echo "╚════════════════════════════════════════════════════════════════╝"
    echo ""
    
    # CPU Usage
    CPU_USAGE=$(top -bn1 | grep "Cpu(s)" | sed "s/.*, *\([0-9.]*\)%* id.*/\1/" | awk '{print 100 - $1}')
    echo "📊 CPU Usage: ${CPU_USAGE}%"
    
    # Memory Usage
    MEM_INFO=$(free -h | grep "Mem:" | awk '{print $3 " / " $2 " (" int($3/$2 * 100) "%)"}')
    echo "💾 Memory: ${MEM_INFO}"
    
    # Disk I/O
    echo ""
    echo "💿 Disk I/O:"
    iostat -d -h 1 1 | tail -n +4 | head -3 || echo "  (iostat not available)"
    
    echo ""
    echo "─────────────────────────────────────────────────────────────────"
    echo "🔧 Process Status:"
    echo ""
    
    # NATS Status
    NATS_NATIVE=$(ps aux | grep -E 'nats-server' | grep -v grep | wc -l)
    NATS_DOCKER=$(docker ps --filter "name=nats" --format "{{.Names}}" 2>/dev/null | wc -l)
    echo "  NATS (Native):  ${NATS_NATIVE} processes"
    echo "  NATS (Docker):  ${NATS_DOCKER} containers"
    
    # RPC Server
    RPC_COUNT=$(ps aux | grep -E 'rpc_server' | grep -v grep | wc -l)
    if [ "$RPC_COUNT" -gt 0 ]; then
        RPC_PID=$(ps aux | grep -E 'rpc_server' | grep -v grep | awk '{print $2}' | head -1)
        RPC_CPU=$(ps -p $RPC_PID -o %cpu= 2>/dev/null || echo "0")
        RPC_MEM=$(ps -p $RPC_PID -o %mem= 2>/dev/null || echo "0")
        echo "  RPC Server:     ✅ Running (PID: $RPC_PID, CPU: ${RPC_CPU}%, MEM: ${RPC_MEM}%)"
    else
        echo "  RPC Server:     ❌ Not running"
    fi
    
    # Node Server
    NODE_COUNT=$(ps aux | grep -E 'runtime/node.go|bin/node' | grep -v grep | wc -l)
    if [ "$NODE_COUNT" -gt 0 ]; then
        NODE_PID=$(ps aux | grep -E 'runtime/node.go|bin/node' | grep -v grep | awk '{print $2}' | head -1)
        NODE_CPU=$(ps -p $NODE_PID -o %cpu= 2>/dev/null || echo "0")
        NODE_MEM=$(ps -p $NODE_PID -o %mem= 2>/dev/null || echo "0")
        echo "  Node Server:    ✅ Running (PID: $NODE_PID, CPU: ${NODE_CPU}%, MEM: ${NODE_MEM}%)"
    else
        echo "  Node Server:    ❌ Not running"
    fi
    
    echo ""
    echo "─────────────────────────────────────────────────────────────────"
    echo "⚠️  Alerts:"
    
    # CPU Alert
    if (( $(echo "$CPU_USAGE > 80" | bc -l) )); then
        echo "  🚨 HIGH CPU USAGE: ${CPU_USAGE}%"
    fi
    
    # Memory Alert
    MEM_PERCENT=$(free | grep Mem | awk '{print int($3/$2 * 100)}')
    if [ "$MEM_PERCENT" -gt 80 ]; then
        echo "  🚨 HIGH MEMORY USAGE: ${MEM_PERCENT}%"
    fi
    
    # Duplicate NATS Alert
    if [ "$NATS_NATIVE" -gt 0 ] && [ "$NATS_DOCKER" -gt 0 ]; then
        echo "  🚨 DUPLICATE NATS: Both native ($NATS_NATIVE) and Docker ($NATS_DOCKER) running!"
    fi
    
    echo ""
    echo "Updated: $(date '+%Y-%m-%d %H:%M:%S')"
    
    sleep 3
done

