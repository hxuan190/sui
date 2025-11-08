#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

cd "$PROJECT_ROOT"

BENCH_TIME="${BENCH_TIME:-3s}"
BENCH_MEM="${BENCH_MEM:-true}"
COUNT="${COUNT:-5}"

echo "==> Running benchmarks..."
echo "    Duration: $BENCH_TIME"
echo "    Runs:     $COUNT"
echo "    Memory:   $BENCH_MEM"
echo ""

BENCH_FLAGS="-bench=. -benchtime=$BENCH_TIME -count=$COUNT"

if [ "$BENCH_MEM" = "true" ]; then
    BENCH_FLAGS="$BENCH_FLAGS -benchmem"
fi

OUTPUT_FILE="benchmark_$(date -u '+%Y%m%d_%H%M%S').txt"

echo "==> Benchmarking routing package..."
go test $BENCH_FLAGS ./routing/... | tee -a "$OUTPUT_FILE"

echo ""
echo "==> Benchmarking utils package..."
go test $BENCH_FLAGS ./utils/... | tee -a "$OUTPUT_FILE"

echo ""
echo "==> Benchmarking dto package..."
go test $BENCH_FLAGS ./dto/... | tee -a "$OUTPUT_FILE"

echo ""
echo "==> Benchmarking services package..."
go test $BENCH_FLAGS ./services/... | tee -a "$OUTPUT_FILE"

echo ""
echo "==> Benchmarking node_services package..."
go test $BENCH_FLAGS ./node_services/... | tee -a "$OUTPUT_FILE"

echo ""
echo "==> Benchmark results saved to: $OUTPUT_FILE"
echo ""
echo "To compare with previous results:"
echo "  go install golang.org/x/perf/cmd/benchstat@latest"
echo "  benchstat old.txt new.txt"

