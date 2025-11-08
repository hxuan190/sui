.PHONY: proto build build-rpc build-node run run-rpc run-node clean test test-coverage \
        lint benchmark health-check backup restore dev-rpc dev-node setup \
        grpc-client graphql-client install-tools help

proto:
	protoc --go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		proto/rpc.proto

setup:
	@./scripts/setup.sh

build:
	@./scripts/build.sh

build-rpc:
	@echo "==> Building RPC Server..."
	@mkdir -p bin
	@CGO_ENABLED=0 go build -o bin/guppy_rpc ./runtime/rpc_server.go

build-node:
	@echo "==> Building Node Server..."
	@mkdir -p bin
	@CGO_ENABLED=1 go build -o bin/node ./runtime/node.go

run: run-rpc

run-rpc:
	@go run ./runtime/rpc_server.go

run-node:
	@cd runtime && go run node.go

dev-rpc:
	@./scripts/dev.sh rpc

dev-node:
	@./scripts/dev.sh node

test:
	@./scripts/test.sh

test-coverage:
	@COVERAGE=true ./scripts/test.sh

test-verbose:
	@VERBOSE=true ./scripts/test.sh

benchmark:
	@./scripts/benchmark.sh

lint:
	@./scripts/lint.sh

health-check:
	@./scripts/health-check.sh

backup:
	@./scripts/db-backup.sh

restore:
	@./scripts/db-restore.sh

clean:
	@./scripts/clean.sh

clean-data:
	@CLEAN_DATA=true ./scripts/clean.sh

clean-all:
	@CLEAN_ALL=true ./scripts/clean.sh

grpc-client:
	@go run ./examples/grpc_client.go

graphql-client:
	@go run ./examples/graphql_client.go

dealer-client:
	@go run ./examples/dealer_client.go

install-tools:
	@go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	@go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
	@go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	@go install golang.org/x/perf/cmd/benchstat@latest

help:
	@echo "Lazycat RPC Shard - Makefile"
	@echo ""
	@echo "Setup & Development:"
	@echo "  setup          - Initial project setup (run first)"
	@echo "  dev-rpc        - Start RPC server in dev mode"
	@echo "  dev-node       - Start node server in dev mode"
	@echo ""
	@echo "Building:"
	@echo "  build          - Build all binaries"
	@echo "  build-rpc      - Build RPC server only"
	@echo "  build-node     - Build node server only"
	@echo ""
	@echo "Running:"
	@echo "  run            - Run RPC server (alias for run-rpc)"
	@echo "  run-rpc        - Run RPC server from source"
	@echo "  run-node       - Run node server from source"
	@echo ""
	@echo "Testing:"
	@echo "  test           - Run all tests"
	@echo "  test-coverage  - Run tests with coverage report"
	@echo "  test-verbose   - Run tests with verbose output"
	@echo "  benchmark      - Run performance benchmarks"
	@echo "  lint           - Run linters and code quality checks"
	@echo ""
	@echo "Operations:"
	@echo "  health-check   - Check service health"
	@echo "  backup         - Backup databases"
	@echo "  restore        - Restore databases from backup"
	@echo ""
	@echo "Cleaning:"
	@echo "  clean          - Clean build artifacts"
	@echo "  clean-data     - Clean build artifacts and data"
	@echo "  clean-all      - Deep clean (includes caches)"
	@echo ""
	@echo "Examples:"
	@echo "  grpc-client    - Run example gRPC client"
	@echo "  graphql-client - Run example GraphQL client"
	@echo "  dealer-client  - Run example dealer client"
	@echo ""
	@echo "Tools:"
	@echo "  proto          - Generate gRPC code from proto files"
	@echo "  install-tools  - Install development tools"
	@echo ""
	@echo "Environment Variables:"
	@echo "  VERSION        - Set build version (default: dev)"
	@echo "  COVERAGE       - Enable coverage (default: false)"
	@echo "  VERBOSE        - Verbose output (default: false)"
	@echo "  RACE           - Enable race detector (default: true)"
	@echo ""
	@echo "Examples:"
	@echo "  make setup"
	@echo "  make dev-rpc"
	@echo "  VERSION=v1.0.0 make build"
	@echo "  COVERAGE=true make test"

