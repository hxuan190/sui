#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Configuration
NUM_NODES=5
RPC_PORT=8080
NODE_BASE_PORT=9000
LOG_DIR="$PROJECT_ROOT/logs"
DATA_DIR="$PROJECT_ROOT/data"
PIDS_FILE="$PROJECT_ROOT/.cluster.pids"

# Function to print colored messages
print_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

print_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

print_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

print_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Function to cleanup on exit
cleanup() {
    print_info "Cleaning up..."
    if [ -f "$PIDS_FILE" ]; then
        while IFS=: read -r name pid; do
            if kill -0 "$pid" 2>/dev/null; then
                print_info "Stopping $name (PID: $pid)..."
                kill "$pid" 2>/dev/null || true
            fi
        done < "$PIDS_FILE"
        rm -f "$PIDS_FILE"
    fi
    print_success "Cleanup complete"
}

# Function to stop the cluster
stop_cluster() {
    print_info "Stopping cluster..."
    if [ ! -f "$PIDS_FILE" ]; then
        print_warning "No running cluster found"
        return
    fi
    
    while IFS=: read -r name pid; do
        if kill -0 "$pid" 2>/dev/null; then
            print_info "Stopping $name (PID: $pid)..."
            kill "$pid" 2>/dev/null || true
            # Wait for process to stop
            for i in {1..10}; do
                if ! kill -0 "$pid" 2>/dev/null; then
                    break
                fi
                sleep 0.5
            done
            # Force kill if still running
            if kill -0 "$pid" 2>/dev/null; then
                print_warning "Force stopping $name..."
                kill -9 "$pid" 2>/dev/null || true
            fi
            print_success "$name stopped"
        else
            print_warning "$name (PID: $pid) not running"
        fi
    done < "$PIDS_FILE"
    
    rm -f "$PIDS_FILE"
    print_success "Cluster stopped"
}

# Function to show cluster status
status_cluster() {
    print_info "Cluster status:"
    if [ ! -f "$PIDS_FILE" ]; then
        print_warning "No running cluster found"
        return
    fi
    
    echo ""
    printf "%-20s %-10s %-10s\n" "SERVICE" "PID" "STATUS"
    printf "%-20s %-10s %-10s\n" "-------" "---" "------"
    
    while IFS=: read -r name pid; do
        if kill -0 "$pid" 2>/dev/null; then
            printf "%-20s %-10s ${GREEN}%-10s${NC}\n" "$name" "$pid" "RUNNING"
        else
            printf "%-20s %-10s ${RED}%-10s${NC}\n" "$name" "$pid" "STOPPED"
        fi
    done < "$PIDS_FILE"
    
    echo ""
}

# Function to start the cluster
start_cluster() {
    print_info "Starting cluster with 1 RPC server and $NUM_NODES nodes..."
    
    # Check if cluster is already running
    if [ -f "$PIDS_FILE" ]; then
        print_warning "Cluster appears to be running. Stopping first..."
        stop_cluster
    fi
    
    # Create directories
    mkdir -p "$LOG_DIR"
    mkdir -p "$DATA_DIR"
    
    # Check if .env exists
    if [ ! -f "$PROJECT_ROOT/.env" ]; then
        print_warning ".env file not found"
        if [ -f "$PROJECT_ROOT/.env.example" ]; then
            print_info "Creating .env from .env.example..."
            cp "$PROJECT_ROOT/.env.example" "$PROJECT_ROOT/.env"
        else
            print_error ".env.example not found. Please create .env file."
            exit 1
        fi
    fi
    
    # Build the binaries
    print_info "Building binaries..."
    cd "$PROJECT_ROOT"
    
    if ! go build -o "$PROJECT_ROOT/bin/rpc_server" "$PROJECT_ROOT/runtime/rpc_server.go"; then
        print_error "Failed to build RPC server"
        exit 1
    fi
    
    if ! go build -o "$PROJECT_ROOT/bin/node" "$PROJECT_ROOT/runtime/node.go"; then
        print_error "Failed to build node"
        exit 1
    fi
    
    print_success "Binaries built successfully"
    
    # Start RPC Server
    print_info "Starting RPC Server on port $RPC_PORT..."
    LOG_LEVEL=info \
    PORT="$RPC_PORT" \
    NATS_URL="nats://localhost:4222" \
    "$PROJECT_ROOT/bin/rpc_server" > "$LOG_DIR/rpc_server.log" 2>&1 &
    
    RPC_PID=$!
    echo "rpc_server:$RPC_PID" > "$PIDS_FILE"
    
    # Wait a bit for RPC to start
    sleep 2
    
    if kill -0 "$RPC_PID" 2>/dev/null; then
        print_success "RPC Server started (PID: $RPC_PID)"
    else
        print_error "RPC Server failed to start. Check $LOG_DIR/rpc_server.log"
        exit 1
    fi
    
    # Start nodes
    for i in $(seq 0 $((NUM_NODES - 1))); do
        NODE_PORT=$((NODE_BASE_PORT + i))
        print_info "Starting Node $i on port $NODE_PORT..."
        
        # Create node-specific data directory
        NODE_DATA_DIR="$DATA_DIR/node_$i"
        mkdir -p "$NODE_DATA_DIR"
        
        # Start node with specific configuration
        LOG_LEVEL=info \
        NODE_ID="$i" \
        STORAGE_LOCATION="$NODE_DATA_DIR" \
        TCP_ADDRESS=":$NODE_PORT" \
        NATS_URL="nats://localhost:4222" \
        ENABLE_INGEST="true" \
        "$PROJECT_ROOT/bin/node" > "$LOG_DIR/node_$i.log" 2>&1 &
        
        NODE_PID=$!
        echo "node_$i:$NODE_PID" >> "$PIDS_FILE"
        
        # Wait a bit between node starts
        sleep 1
        
        if kill -0 "$NODE_PID" 2>/dev/null; then
            print_success "Node $i started (PID: $NODE_PID, Port: $NODE_PORT)"
        else
            print_error "Node $i failed to start. Check $LOG_DIR/node_$i.log"
            cleanup
            exit 1
        fi
    done
    
    echo ""
    print_success "Cluster started successfully!"
    echo ""
    print_info "Services:"
    echo "  - RPC Server: http://localhost:$RPC_PORT"
    for i in $(seq 0 $((NUM_NODES - 1))); do
        NODE_PORT=$((NODE_BASE_PORT + i))
        echo "  - Node $i: tcp://localhost:$NODE_PORT"
    done
    echo ""
    print_info "Logs directory: $LOG_DIR"
    print_info "Data directory: $DATA_DIR"
    echo ""
    print_info "Commands:"
    echo "  - View RPC logs:    tail -f $LOG_DIR/rpc_server.log"
    echo "  - View Node 0 logs: tail -f $LOG_DIR/node_0.log"
    echo "  - Stop cluster:     $0 stop"
    echo "  - Check status:     $0 status"
    echo ""
}

# Function to show logs
show_logs() {
    local service="${1:-all}"
    
    if [ "$service" = "all" ]; then
        print_info "Showing all logs (Ctrl+C to exit)..."
        tail -f "$LOG_DIR"/*.log
    elif [ "$service" = "rpc" ]; then
        print_info "Showing RPC server logs (Ctrl+C to exit)..."
        tail -f "$LOG_DIR/rpc_server.log"
    elif [[ "$service" =~ ^node[0-9]+$ ]]; then
        NODE_NUM="${service#node}"
        print_info "Showing Node $NODE_NUM logs (Ctrl+C to exit)..."
        tail -f "$LOG_DIR/node_$NODE_NUM.log"
    else
        print_error "Unknown service: $service"
        print_info "Usage: $0 logs [all|rpc|node0|node1|...]"
        exit 1
    fi
}

# Main script
case "${1:-start}" in
    start)
        start_cluster
        ;;
    stop)
        stop_cluster
        ;;
    restart)
        stop_cluster
        sleep 2
        start_cluster
        ;;
    status)
        status_cluster
        ;;
    logs)
        show_logs "${2:-all}"
        ;;
    clean)
        stop_cluster
        print_info "Cleaning data and logs..."
        rm -rf "$DATA_DIR"
        rm -rf "$LOG_DIR"
        print_success "Cleaned data and logs"
        ;;
    *)
        echo "Usage: $0 {start|stop|restart|status|logs|clean}"
        echo ""
        echo "Commands:"
        echo "  start     - Start the cluster (1 RPC server + 5 nodes)"
        echo "  stop      - Stop the cluster"
        echo "  restart   - Restart the cluster"
        echo "  status    - Show cluster status"
        echo "  logs      - Show logs (usage: logs [all|rpc|node0|node1|...])"
        echo "  clean     - Stop cluster and clean all data/logs"
        echo ""
        echo "Examples:"
        echo "  $0 start"
        echo "  $0 status"
        echo "  $0 logs rpc"
        echo "  $0 logs node0"
        echo "  $0 stop"
        exit 1
        ;;
esac
