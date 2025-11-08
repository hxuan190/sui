#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

CLEAN_ALL="${CLEAN_ALL:-false}"
CLEAN_DATA="${CLEAN_DATA:-false}"

cd "$PROJECT_ROOT"

echo "==> Cleaning build artifacts..."

if [ -d bin ]; then
    echo "    Removing bin/"
    rm -rf bin/
fi

if [ -f coverage.out ]; then
    echo "    Removing coverage.out"
    rm -f coverage.out
fi

if [ -f main ]; then
    echo "    Removing main binary"
    rm -f main
fi

echo "    Removing test cache..."
go clean -testcache

if [ "$CLEAN_DATA" = "true" ] || [ "$CLEAN_ALL" = "true" ]; then
    echo ""
    echo "==> Cleaning data directories..."
    
    if [ -d data ]; then
        echo "    Removing data/"
        rm -rf data/
    fi
    
    if [ -f api_key.db ]; then
        echo "    Removing api_key.db"
        rm -f api_key.db
    fi
fi

if [ "$CLEAN_ALL" = "true" ]; then
    echo ""
    echo "==> Deep clean..."
    
    echo "    Removing go build cache..."
    go clean -cache
    
    echo "    Removing go mod cache..."
    go clean -modcache
    
    if [ -d vendor ]; then
        echo "    Removing vendor/"
        rm -rf vendor/
    fi
fi

echo ""
echo "==> Clean complete!"
echo ""
echo "To clean data: CLEAN_DATA=true $0"
echo "To clean all:  CLEAN_ALL=true $0"

