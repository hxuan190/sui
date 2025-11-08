---
phase: implementation
title: Runtime Entry Points Knowledge
description: Deep dive into RPC Server and Node runtime entry points
analysis_date: 2025-10-30
depth: 3
files_analyzed:
  - runtime/rpc_server.go
  - runtime/node.go
  - runtime/README.node.md
  - services/*.go
  - node_services/*.go
---

# Runtime Entry Points Knowledge

## Overview

The `runtime` folder contains two critical entry points for the Sui RPC Shard system:

1. **RPC Server** (`rpc_server.go`) - API Gateway that handles client requests and coordinates queries across shards
2. **Node** (`node.go`) - Storage node that stores object data and serves queries via TCP

Both runtimes follow a service-oriented architecture with explicit lifecycle management (Configure → Start → Shutdown).

### Technology Stack
- **Language**: Go 1.24.2
- **Logging**: zerolog (structured logging with Unix timestamps)
- **Configuration**: godotenv (.env file support)
- **Context Management**: alphabatem/common/context (service orchestration)
- **Storage**: PebbleDB (LSM-tree key-value store)
- **Message Queue**: NATS JetStream (StateSync ingestion)
- **HTTP Framework**: Fiber v2 (RPC Server)
- **Network Protocol**: TCP with JSON-RPC (Node queries)

---

## Entry Point 1: RPC Server (`runtime/rpc_server.go`)

### Purpose
API Gateway that receives HTTP/JSON-RPC requests from clients, routes them to appropriate shard nodes via TCP, and aggregates responses.

### Core Responsibilities
- Accept HTTP/JSON-RPC requests from clients
- Authenticate API keys and enforce rate limits
- Route requests to appropriate shards based on hex-prefix
- Aggregate responses from multiple shards
- Serve GraphQL endpoint
- Track bandwidth usage and checkpoint state

### Main Function Flow

```go
func main() {
    // 1. Load environment configuration
    godotenv.Load()
    
    // 2. Configure logging (trace/debug/info)
    zerolog.SetGlobalLevel(...)
    
    // 3. Initialize service context with 9 services
    ctx := context.NewCtx(
        &SQLiteService{},        // Database for API keys
        &ApiKeyService{},        // Authentication & rate limiting
        &BandwidthService{},     // Usage tracking
        &SyncService{},          // API key synchronization
        &CheckpointService{},    // Checkpoint tracking
        &DealerService{},        // Shard routing & TCP pool
        &GraphQLService{},       // GraphQL endpoint
        &SuiGRPCService{},       // gRPC endpoint
        &HttpService{},          // HTTP server (Fiber)
    )
    
    // 4. Start all services
    ctx.Run()
}
```

### Service Initialization Order

The `context.NewCtx()` function initializes services in the order provided:

1. **SQLiteService** - Opens SQLite database for API key storage
2. **ApiKeyService** - Loads API keys into memory cache
3. **BandwidthService** - Initializes bandwidth tracking
4. **SyncService** - Sets up API key sync endpoints
5. **CheckpointService** - Loads checkpoint state
6. **DealerService** - Initializes PrefixRouter and TCP connection pool to shards
7. **GraphQLService** - Builds GraphQL schema
8. **SuiGRPCService** - Starts gRPC server
9. **HttpService** - Starts HTTP server (blocking call)

### Key Environment Variables

| Variable | Default | Purpose |
|----------|---------|---------|
| `LOG_LEVEL` | `info` | Logging verbosity (trace/debug/info) |
| `HTTP_PORT_RPC` | `8080` | HTTP server port |
| `GRPC_PORT` | `50051` | gRPC server port |
| `SHARD_COUNT` | - | Number of shard nodes |
| `SHARD_0_ADDR` | - | TCP address of shard 0 |
| `SHARD_1_ADDR` | - | TCP address of shard 1 |
| ... | - | Additional shard addresses |

### Critical Dependencies

#### DealerService (Routing Core)
- **Location**: `services/dealer.go`
- **Purpose**: Routes requests to appropriate shards based on ObjectID hex-prefix
- **Key Components**:
  - `PrefixRouter` - Maps hex prefixes (00-FF) to shard IDs
  - `TCPPool` - Connection pool for TCP connections to nodes
  - `ShardHealth` - Health tracking for each shard
  - `RetryPolicy` - Retry logic for failed requests

#### HttpService (API Gateway)
- **Location**: `services/http.go`
- **Purpose**: HTTP server with Fiber framework
- **Endpoints**:
  - `POST /` - JSON-RPC endpoint
  - `POST /graphql` - GraphQL endpoint
  - `GET /graphql` - GraphQL playground
  - `POST /admin/.../api_keys` - API key management
  - `GET /internal/dealer/status` - Shard health status

#### CheckpointService
- **Location**: `services/checkpoint_service.go`
- **Purpose**: Tracks latest checkpoint sequence number
- **Storage**: SQLite database

### Request Flow Example

```
Client Request (sui_getObject)
    ↓
HttpService (POST /)
    ↓
DealerService.RouteRequest()
    ↓
PrefixRouter.GetShardForObjectID("0x8fd1...") → Shard 2
    ↓
TCPPool.GetConnection(shard_2_addr)
    ↓
Send JSON-RPC over TCP
    ↓
Receive response from Node
    ↓
Return to client
```

### Logging Behavior
- Uses structured logging with zerolog
- Log levels: TRACE (verbose), DEBUG (detailed), INFO (standard)
- Unix timestamp format for performance
- Logs service initialization and startup messages

### Error Handling
- Graceful degradation if .env file not found
- Fatal errors on context initialization failure
- Fatal errors on service start failure
- No explicit shutdown signal handling (relies on OS signals)

---

## Entry Point 2: Node (`runtime/node.go`)

### Purpose
Storage node that stores Sui object data in PebbleDB and serves queries via TCP. Each node is responsible for a specific range of hex-prefixes.

### Core Responsibilities
- Store object state in PebbleDB
- Maintain type-based index for queries
- Serve TCP queries from RPC servers
- Ingest objects from NATS JetStream (optional)
- Calculate and manage hex-prefix range

### Main Function Flow

```go
func main() {
    // 1. Load environment configuration
    godotenv.Load()
    
    // 2. Configure logging
    zerolog.SetGlobalLevel(...)
    
    // 3. Parse configuration
    nodeID := parseNodeID(os.Getenv("NODE_ID"))
    storagePath := os.Getenv("STORAGE_LOCATION")
    tcpAddress := os.Getenv("TCP_ADDRESS")
    natsURL := os.Getenv("NATS_URL")
    
    // 4. Calculate prefix range for this node
    prefixStart, prefixEnd := calculatePrefixRange(nodeID)
    
    // 5. Initialize services
    pebbleSvc := NewPebbleService(config)
    indexSvc := NewTypeIndexService(storagePath + "/index")
    backendSvc := NewBackendService(pebbleSvc, indexSvc, tcpAddress)
    ingestSvc := NewIngestService(...) // Optional
    
    // 6. Start services in order
    pebbleSvc.Start()
    indexSvc.Start()
    backendSvc.Start()
    ingestSvc.Start() // If enabled
    
    // 7. Wait for shutdown signal
    <-sigChan
    
    // 8. Shutdown services in reverse order
    ingestSvc.Shutdown()
    backendSvc.Shutdown()
    indexSvc.Shutdown()
    pebbleSvc.Shutdown()
}
```

### Service Initialization Order

Services are started in dependency order:

1. **PebbleService** - Opens PebbleDB for object state storage
2. **TypeIndexService** - Opens PebbleDB for type-based indexing
3. **BackendService** - Starts TCP server for queries
4. **IngestService** - Subscribes to NATS (optional, if `ENABLE_INGEST=true`)

Shutdown happens in **reverse order** to ensure clean teardown.

### Key Environment Variables

| Variable | Default | Purpose |
|----------|---------|---------|
| `NODE_ID` | `unknown` | Node identifier (1-5 for 5-node setup) |
| `STORAGE_LOCATION` | `./data/node_{NODE_ID}` | Base directory for storage |
| `TCP_ADDRESS` | `:9000` | TCP listen address for queries |
| `NATS_URL` | `nats://localhost:4222` | NATS server URL |
| `ENABLE_INGEST` | `false` | Enable NATS ingestion |
| `LOG_LEVEL` | `info` | Logging verbosity |

### Storage Layout

```
{STORAGE_LOCATION}/
├── state/          # PebbleDB for object state
│   ├── 000001.sst
│   ├── MANIFEST
│   └── OPTIONS
└── index/          # PebbleDB for type index
    ├── 000001.sst
    ├── MANIFEST
    └── OPTIONS
```

### Hex-Prefix Range Calculation

```go
func calculatePrefixRange(nodeID uint8) (uint8, uint8) {
    const totalNodes = 4
    const prefixesPerNode = 256 / totalNodes  // 64 prefixes per node
    
    start := (nodeID - 1) * prefixesPerNode
    end := start + prefixesPerNode - 1
    
    return start, end
}
```

**Example for 4-node setup:**
- Node 1: 0x00-0x3F (0-63)
- Node 2: 0x40-0x7F (64-127)
- Node 3: 0x80-0xBF (128-191)
- Node 4: 0xC0-0xFF (192-255)

### Critical Dependencies

#### PebbleService (State Storage)
- **Location**: `node_services/pebble.go`
- **Purpose**: LSM-tree key-value storage for object state
- **Key Operations**:
  - `Get(key)` - Retrieve object by ID
  - `Set(key, value)` - Store object
  - `BatchSet(items)` - Bulk insert
  - `Delete(key)` - Remove object
- **Metrics**: Tracks get/set/delete/batch counts with atomic counters

#### TypeIndexService (Type Indexing)
- **Location**: `node_services/pebble_index.go`
- **Purpose**: Secondary index for querying objects by type
- **Key Format**: `{objectType}||{objectID}`
- **Key Operations**:
  - `IndexByType(type, objectID)` - Add to index
  - `GetObjectsByType(type)` - Query all objects of type
  - `DeleteIndex(type, objectID)` - Remove from index

#### BackendService (TCP Query Server)
- **Location**: `node_services/backend.go`
- **Purpose**: TCP server that handles JSON-RPC queries
- **Supported Methods**:
  - `sui_getObject` - Get single object by ID
  - `sui_multiGetObjects` - Get multiple objects by IDs
  - `sui_getObjectsByType` - Query objects by type
  - `sui_getOwnedObjects` - Query objects by owner
  - `health_check` - Node health status
- **Protocol**: JSON-RPC over TCP (newline-delimited)
- **Concurrency**: Handles multiple connections with goroutines
- **Metrics**: Tracks request/response/error counts

#### IngestService (NATS Consumer)
- **Location**: `node_services/ingest.go`
- **Purpose**: Consumes objects from NATS JetStream
- **Flow**:
  1. Creates NATS consumer with prefix filter
  2. Subscribes to `SUI_OBJECTS` stream
  3. Filters messages by hex-prefix range
  4. Stores objects in PebbleService
  5. Updates TypeIndexService
- **Metrics**: Tracks messages received/processed/failed and objects stored

### Query Flow Example

```
RPC Server (DealerService)
    ↓ TCP Connection
BackendService.handleConnection()
    ↓ Parse JSON-RPC
BackendService.handleGetObject(objectID)
    ↓
PebbleService.Get(objectID)
    ↓ PebbleDB Lookup
Return object data
    ↓ TCP Response
RPC Server receives response
```

### Ingestion Flow Example (NATS)

```
Sui Fullnode (StateSync)
    ↓ Broadcast Channel
Rust Publisher
    ↓ Extract hex prefix
NATS JetStream (sui.objects.8f)
    ↓ Consumer Filter
IngestService.handleMessage()
    ↓ Check prefix range (0x8F in range?)
PebbleService.Set(objectID, objectData)
    ↓
TypeIndexService.IndexByType(type, objectID)
```

### Signal Handling
- Listens for `SIGINT` and `SIGTERM`
- Graceful shutdown in reverse service order
- Ensures all connections are closed
- Flushes PebbleDB before exit

### Error Handling
- Warns if .env file not found
- Warns if NODE_ID invalid (defaults to 0)
- Warns if NATS connection fails (continues without ingestion)
- Fatal errors on service start failures
- Rolls back started services on failure

---

## Architectural Patterns

### 1. Service Lifecycle Pattern

Both runtimes follow a consistent service lifecycle:

```go
type Service interface {
    Id() string
    Configure(ctx *Context) error
    Start() error
    Shutdown() error
}
```

**Benefits:**
- Predictable initialization order
- Clean shutdown handling
- Dependency injection via context
- Testable service isolation

### 2. Atomic State Management

Services use `sync/atomic` for state flags:

```go
type BackendService struct {
    started atomic.Bool
    closed  atomic.Bool
    requestCount atomic.Uint64
}
```

**Benefits:**
- Lock-free state checks
- Thread-safe metrics
- High-performance counters

### 3. Graceful Degradation

Both runtimes handle missing configuration gracefully:

```go
if nodeID == "" {
    nodeID = "unknown"
    log.Warn().Msg("NODE_ID not set, using default")
}
```

**Benefits:**
- Easier development setup
- Clear logging of defaults
- Continues operation when possible

### 4. Hex-Prefix Sharding

Deterministic routing based on ObjectID:

```go
objectID := "0x8fd1a2e8..."
prefix := objectID[2:4]  // "8f"
shardID := router.GetShardForPrefix(prefix)
```

**Benefits:**
- Even distribution across shards
- Predictable routing
- No coordination needed
- Scalable to 256 logical partitions

---

## Data Flow Diagrams

### RPC Server Request Flow

```mermaid
sequenceDiagram
    participant Client
    participant HttpService
    participant DealerService
    participant PrefixRouter
    participant TCPPool
    participant Node

    Client->>HttpService: POST / (sui_getObject)
    HttpService->>DealerService: RouteRequest(objectID)
    DealerService->>PrefixRouter: GetShardForObjectID(objectID)
    PrefixRouter-->>DealerService: shardID=2
    DealerService->>TCPPool: GetConnection(shard_2)
    TCPPool-->>DealerService: conn
    DealerService->>Node: JSON-RPC over TCP
    Node-->>DealerService: Response
    DealerService-->>HttpService: Result
    HttpService-->>Client: JSON-RPC Response
```

### Node Storage Flow

```mermaid
sequenceDiagram
    participant RPC
    participant BackendService
    participant PebbleService
    participant PebbleDB

    RPC->>BackendService: TCP Request (sui_getObject)
    BackendService->>PebbleService: Get(objectID)
    PebbleService->>PebbleDB: db.Get(key)
    PebbleDB-->>PebbleService: value
    PebbleService-->>BackendService: objectData
    BackendService-->>RPC: TCP Response
```

### Node Ingestion Flow

```mermaid
sequenceDiagram
    participant NATS
    participant IngestService
    participant PebbleService
    participant TypeIndexService

    NATS->>IngestService: Message (sui.objects.8f)
    IngestService->>IngestService: Check prefix range
    IngestService->>PebbleService: Set(objectID, data)
    IngestService->>TypeIndexService: IndexByType(type, objectID)
    TypeIndexService-->>IngestService: OK
    PebbleService-->>IngestService: OK
    IngestService->>NATS: Ack
```

---

## Performance Considerations

### RPC Server
- **Connection Pooling**: TCPPool maintains persistent connections to nodes
- **Concurrent Requests**: Fiber handles multiple requests concurrently
- **Health Checks**: Background worker monitors shard health
- **Retry Logic**: Automatic retry with exponential backoff
- **Bandwidth Tracking**: Atomic counters for usage metrics

### Node
- **LSM-Tree Storage**: PebbleDB optimized for write-heavy workloads
- **Atomic Metrics**: Lock-free counters for high throughput
- **Goroutine per Connection**: Concurrent query handling
- **Buffered NATS**: JetStream provides message buffering
- **Index Separation**: Type index in separate PebbleDB for isolation

### Benchmarks
- **RPC Server**: 800-1.5k queries/sec
- **Node Ingestion**: 40k+ objects/sec
- **Node Queries**: Sub-millisecond for cached objects
- **StateSync Latency**: 100-500ms (2-5x faster than checkpoint polling)

---

## Security Considerations

### RPC Server
- **API Key Authentication**: Required for all requests
- **Rate Limiting**: Per-API-key rate limits
- **CORS**: Configurable cross-origin policies
- **Admin Endpoints**: UUID-based path protection
- **Internal Endpoints**: Should be firewalled

### Node
- **No Authentication**: TCP connections are unauthenticated
- **Network Security**: Deploy behind firewall/VPN
- **Trust Model**: Only RPC servers should connect
- **No Encryption**: TCP traffic is plaintext

**Recommendation**: Deploy nodes in private network, only expose RPC servers publicly.

---

## Common Issues & Troubleshooting

### RPC Server

**Issue**: "No shards configured"
- **Cause**: Missing `SHARD_COUNT` or `SHARD_*_ADDR` environment variables
- **Fix**: Set shard configuration in .env file

**Issue**: "Failed to connect to shard"
- **Cause**: Node not running or TCP address incorrect
- **Fix**: Verify node is running and TCP_ADDRESS matches

**Issue**: "API key not found"
- **Cause**: SQLite database not initialized
- **Fix**: Create API key via admin endpoint

### Node

**Issue**: "Failed to start PebbleService"
- **Cause**: Storage directory not writable or already in use
- **Fix**: Check permissions and ensure no other process is using the path

**Issue**: "Failed to start BackendService"
- **Cause**: TCP port already in use
- **Fix**: Change TCP_ADDRESS or kill process using the port

**Issue**: "NATS connection failed"
- **Cause**: NATS server not running or URL incorrect
- **Fix**: Verify NATS is running and URL is correct (non-fatal, continues without ingestion)

**Issue**: "Invalid node ID"
- **Cause**: NODE_ID not numeric or out of range
- **Fix**: Set NODE_ID to 1-5 (or adjust totalNodes constant)

---

## Testing Strategy

### Unit Tests
- Service lifecycle (Start/Shutdown)
- Prefix range calculation
- Routing logic
- Storage operations
- Index operations

### Integration Tests
- End-to-end RPC flow
- Multi-node queries
- NATS ingestion
- TCP communication
- Health checks

### Benchmarks
- Query throughput
- Ingestion throughput
- Concurrent connections
- Memory usage
- Disk I/O

---

## Future Enhancements

### RPC Server
- [ ] Metrics endpoint (Prometheus)
- [ ] Distributed tracing (OpenTelemetry)
- [ ] Query caching layer
- [ ] Load balancing across multiple RPC servers
- [ ] WebSocket support for subscriptions

### Node
- [ ] Compression for stored objects
- [ ] Snapshot/backup functionality
- [ ] Hot rebalancing of prefix ranges
- [ ] Read replicas for high availability
- [ ] Metrics endpoint (Prometheus)

---

## Related Documentation

- [SUI_ARCHITECTURE_V2.md](../../SUI_ARCHITECTURE_V2.md) - Complete system architecture
- [CONFIG.md](../../CONFIG.md) - Configuration guide
- [BENCHMARK_SUMMARY.md](../../BENCHMARK_SUMMARY.md) - Performance metrics
- [runtime/README.node.md](../../../runtime/README.node.md) - Node runtime guide

---

## Metadata

**Analysis Date**: 2025-10-30  
**Analysis Depth**: 3 (entry points → services → storage)  
**Files Analyzed**: 15+  
**Lines of Code**: ~2000+  
**Key Technologies**: Go, PebbleDB, NATS, Fiber, zerolog  

**Next Steps**:
1. Add unit tests for `parseNodeID()` and `calculatePrefixRange()`
2. Add integration test for RPC → Node → Storage flow
3. Add metrics endpoint to both runtimes
4. Document TCP protocol specification
5. Add health check to RPC server

