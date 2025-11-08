#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

cd "$PROJECT_ROOT"

COVERAGE="${COVERAGE:-false}"
VERBOSE="${VERBOSE:-false}"
RACE="${RACE:-true}"
BENCH="${BENCH:-false}"

TEST_FLAGS="-timeout 30s"

if [ "$VERBOSE" = "true" ]; then
    TEST_FLAGS="$TEST_FLAGS -v"
fi

if [ "$RACE" = "true" ]; then
    TEST_FLAGS="$TEST_FLAGS -race"
fi

if [ "$COVERAGE" = "true" ]; then
    TEST_FLAGS="$TEST_FLAGS -coverprofile=coverage.out -covermode=atomic"
fi

echo "==> Running tests..."
echo "    Coverage: $COVERAGE"
echo "    Verbose:  $VERBOSE"
echo "    Race:     $RACE"
echo "    Bench:    $BENCH"
echo ""

PACKAGES=$(go list ./... | grep -v -e '/examples$' -e '/runtime$')

if [ "$BENCH" = "true" ]; then
    echo "==> Running benchmarks..."
    go test -bench=. -benchmem $PACKAGES
    echo ""
fi

go test $TEST_FLAGS $PACKAGES

if [ "$COVERAGE" = "true" ]; then
    echo ""
    echo "==> Coverage report:"
    go tool cover -func=coverage.out | tail -n 1
    echo ""
    echo "To view detailed coverage:"
    echo "  go tool cover -html=coverage.out"
fi

echo ""
echo "==> All tests passed!"

