#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

MODE="${1:-rpc}"

cd "$PROJECT_ROOT"

if [ ! -f .env ]; then
    echo "==> Creating .env from .env.example..."
    if [ -f .env.example ]; then
        cp .env.example .env
        echo "    Created .env file. Please review and update as needed."
    else
        echo "    ERROR: .env.example not found"
        exit 1
    fi
fi

case "$MODE" in
    rpc)
        echo "==> Starting RPC Server in development mode..."
        echo "    Press Ctrl+C to stop"
        echo ""
        go run "$PROJECT_ROOT/runtime/rpc_server.go"
        ;;
    node)
        echo "==> Starting Node in development mode..."
        echo "    Press Ctrl+C to stop"
        echo ""
        
        if [ ! -f runtime/.env ]; then
            echo "==> Creating runtime/.env from runtime/.env.node.example..."
            if [ -f runtime/.env.node.example ]; then
                cp runtime/.env.node.example runtime/.env
                echo "    Created runtime/.env file. Please review and update as needed."
            fi
        fi
        
        cd runtime
        go run node.go
        ;;
    *)
        echo "Usage: $0 {rpc|node}"
        echo ""
        echo "Examples:"
        echo "  $0 rpc   - Start RPC server"
        echo "  $0 node  - Start node server"
        exit 1
        ;;
esac

