#!/usr/bin/env bash
set -euo pipefail

RPC_HOST="${RPC_HOST:-localhost}"
RPC_PORT="${RPC_PORT:-8080}"
NODE_HOST="${NODE_HOST:-localhost}"
NODE_PORT="${NODE_PORT:-9000}"

check_rpc() {
    echo "==> Checking RPC Server ($RPC_HOST:$RPC_PORT)..."
    
    if ! command -v curl &> /dev/null; then
        echo "    ERROR: curl not found"
        return 1
    fi
    
    RESPONSE=$(curl -s -w "\n%{http_code}" "http://$RPC_HOST:$RPC_PORT/health" || echo "000")
    HTTP_CODE=$(echo "$RESPONSE" | tail -n 1)
    BODY=$(echo "$RESPONSE" | head -n -1)
    
    if [ "$HTTP_CODE" = "200" ]; then
        echo "    ✓ RPC Server is healthy"
        echo "    Response: $BODY"
        return 0
    else
        echo "    ✗ RPC Server is unhealthy (HTTP $HTTP_CODE)"
        return 1
    fi
}

check_node() {
    echo "==> Checking Node Server ($NODE_HOST:$NODE_PORT)..."
    
    if ! command -v nc &> /dev/null; then
        echo "    WARNING: nc (netcat) not found, skipping node check"
        return 0
    fi
    
    if nc -z -w5 "$NODE_HOST" "$NODE_PORT" 2>/dev/null; then
        echo "    ✓ Node Server is listening on port $NODE_PORT"
        return 0
    else
        echo "    ✗ Node Server is not reachable"
        return 1
    fi
}

check_checkpoint() {
    echo "==> Checking Checkpoint Service..."
    
    RESPONSE=$(curl -s -w "\n%{http_code}" "http://$RPC_HOST:$RPC_PORT/checkpoint/latest" || echo "000")
    HTTP_CODE=$(echo "$RESPONSE" | tail -n 1)
    BODY=$(echo "$RESPONSE" | head -n -1)
    
    if [ "$HTTP_CODE" = "200" ]; then
        echo "    ✓ Checkpoint Service is healthy"
        echo "    Response: $BODY"
        return 0
    else
        echo "    ✗ Checkpoint Service is unhealthy (HTTP $HTTP_CODE)"
        return 1
    fi
}

main() {
    echo "==> Health Check Report"
    echo "    Time: $(date -u '+%Y-%m-%d %H:%M:%S UTC')"
    echo ""
    
    EXIT_CODE=0
    
    if ! check_rpc; then
        EXIT_CODE=1
    fi
    echo ""
    
    if ! check_node; then
        EXIT_CODE=1
    fi
    echo ""
    
    if ! check_checkpoint; then
        EXIT_CODE=1
    fi
    echo ""
    
    if [ $EXIT_CODE -eq 0 ]; then
        echo "==> All services are healthy ✓"
    else
        echo "==> Some services are unhealthy ✗"
    fi
    
    exit $EXIT_CODE
}

main "$@"

