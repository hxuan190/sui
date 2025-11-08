#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

cd "$PROJECT_ROOT"

echo "==> Running linters..."
echo ""

if ! command -v golangci-lint &> /dev/null; then
    echo "golangci-lint not found. Installing..."
    go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
fi

echo "==> Running golangci-lint..."
golangci-lint run ./...

echo ""
echo "==> Running go vet..."
go vet ./...

echo ""
echo "==> Running go fmt check..."
UNFORMATTED=$(gofmt -l . | grep -v vendor || true)
if [ -n "$UNFORMATTED" ]; then
    echo "The following files are not formatted:"
    echo "$UNFORMATTED"
    echo ""
    echo "Run: gofmt -w ."
    exit 1
fi

echo ""
echo "==> Running go mod tidy check..."
go mod tidy
if ! git diff --exit-code go.mod go.sum > /dev/null 2>&1; then
    echo "go.mod or go.sum needs tidying"
    echo "Run: go mod tidy"
    exit 1
fi

echo ""
echo "==> All linters passed!"

