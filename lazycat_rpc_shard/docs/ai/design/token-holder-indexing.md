---
phase: design
title: Token Holder Indexing System Design
description: Technical architecture for high-performance token holder queries
---

# Token Holder Indexing System - Design

## Architecture Overview

```mermaid
graph TD
    Client[Client Apps] -->|HTTP/gRPC| RPC[RPC Server]
    RPC -->|gRPC Query| Dealer[DealerService]
    Dealer -->|Route by Prefix| Shard1[Shard Node 1<br/>00-33]
    Dealer -->|Route by Prefix| Shard2[Shard Node 2<br/>34-66]
    Dealer -->|Route by Prefix| Shard3[Shard Node 3<br/>67-ff]
    
    Shard1 -->|Read| PDB1[(PebbleDB 1)]
    Shard2 -->|Read| PDB2[(PebbleDB 2)]
    Shard3 -->|Read| PDB3[(PebbleDB 3)]
    
    Shard1 -->|Cache| Redis1[Redis L2 Cache]
    Shard2 -->|Cache| Redis1
    Shard3 -->|Cache| Redis1
    
    NATS[NATS JetStream] -->|Ingest| Shard1
    NATS -->|Ingest| Shard2
    NATS -->|Ingest| Shard3
    
    Publisher[Checkpoint Publisher<br/>Rust] -->|BCS Objects| NATS
    SuiNode[Sui Fullnode] -->|StateSync| Publisher
    
    style RPC fill:#e1f5ff
    style Dealer fill:#fff4e1
    style Shard1 fill:#e8f5e9
    style Shard2 fill:#e8f5e9
    style Shard3 fill:#e8f5e9
    style PDB1 fill:#f3e5f5
    style PDB2 fill:#f3e5f5
    style PDB3 fill:#f3e5f5
```

### Key Components

1. **RPC Server** - Client-facing API gateway
2. **DealerService** - Request router and aggregator
3. **Shard Nodes** - Storage and query execution
4. **PebbleDB** - LSM-tree storage with specialized indexes
5. **Redis** - Shared L2 cache for hot data
6. **NATS** - Message queue for ingestion

---

## Data Models

### Core Entities

#### 1. Coin Object (Sui Native)

```go
// Sui Coin<T> structure
type Coin struct {
    ID      ObjectID  // 32 bytes, first field in BCS
    Balance uint64    // Token balance
}

// Full object wrapper
type Object struct {
    Data                Data      // Move object or Package
    Owner               Owner     // Ownership info
    PreviousTransaction [32]byte
    StorageRebate       uint64
}

// Owner types
type Owner struct {
    Type    uint8  // 0=Address, 1=Object, 2=Shared, 3=Immutable
    Address *[32]byte
    // ... other fields
}
```

#### 2. Holder Balance (Aggregated)

```go
// Aggregated balance per owner per coin type
type HolderBalance struct {
    Owner        string  // Sui address (0x...)
    CoinType     string  // Full type (0x2::coin::Coin<0x2::sui::SUI>)
    TotalBalance uint64  // Sum of all Coin objects
    NumCoins     uint64  // Count of Coin objects
    LastUpdated  uint64  // Checkpoint number
}
```

#### 3. Coin Type Stats (Materialized)

```go
// Pre-computed statistics per coin type
type CoinTypeStats struct {
    CoinType      string
    UniqueHolders uint64
    TotalCoins    uint64
    TotalSupply   uint64
    Top10Supply   uint64  // Supply held by top 10
    Top100Supply  uint64  // Supply held by top 100
    LastUpdated   uint64  // Checkpoint number
}
```

---

## Storage Schema

### PebbleDB Key-Value Layout

#### Index 1: Object Storage (Primary)

```
Key:   "obj:{object_id}"
Value: BCS-encoded Object

Example:
  Key:   "obj:0x8fd1a2e8cf7d4b3d0b4e1a5b7a2e4fdd..."
  Value: <BCS bytes>
```

#### Index 2: Type Index (Existing)

```
Key:   "type:{coin_type}:{object_id}"
Value: object_id (32 bytes)

Example:
  Key:   "type:0x2::coin::Coin<0x2::sui::SUI>:0x8fd1a2..."
  Value: 0x8fd1a2e8cf7d4b3d0b4e1a5b7a2e4fdd...
```

#### Index 3: Owner Index (Existing)

```
Key:   "owner:{owner_address}:{object_id}"
Value: object_id (32 bytes)

Example:
  Key:   "owner:0x1234...abcd:0x8fd1a2..."
  Value: 0x8fd1a2e8cf7d4b3d0b4e1a5b7a2e4fdd...
```

#### Index 4: Holder Balance (NEW - Aggregated)

```
Key:   "holder:{coin_type}:{owner}"
Value: BCS-encoded HolderBalance

Example:
  Key:   "holder:0x2::coin::Coin<0x2::sui::SUI>:0x1234...abcd"
  Value: {TotalBalance: 1000000, NumCoins: 5, LastUpdated: 12345}

Purpose: Fast lookup of aggregated balance per owner
```

#### Index 5: Top Holders (NEW - Sorted)

```
Key:   "top:{coin_type}:{balance_padded}:{owner}"
Value: owner (32 bytes)

Example:
  Key:   "top:0x2::coin::Coin<0x2::sui::SUI>:00000000001000000000:0x1234...abcd"
  Value: 0x1234...abcd

Purpose: Sorted index for top-N queries
Balance padded to 20 digits for lexicographic sorting
```

#### Index 6: Coin Stats (NEW - Materialized)

```
Key:   "stats:coin:{coin_type}"
Value: BCS-encoded CoinTypeStats

Example:
  Key:   "stats:coin:0x2::coin::Coin<0x2::sui::SUI>"
  Value: {UniqueHolders: 15234, TotalSupply: 1000000000, ...}

Purpose: Instant stats queries without scanning
```

#### Index 7: Owner Bloom Filter (NEW - Existence Check)

```
In-memory bloom filter per shard:
  Key: "{coin_type}:{owner}"
  
Purpose: Fast negative lookups (owner doesn't have this token)
Reduces cross-shard queries by 60-80%
```

---

## Data Flow

### Ingestion Flow (Write Path)

```mermaid
sequenceDiagram
    participant SN as Sui Node
    participant CP as Checkpoint Publisher
    participant NATS as NATS JetStream
    participant IS as IngestService
    participant PS as PebbleService
    participant TI as TypeIndexService
    participant HI as HolderIndexService

    SN->>CP: StateSync Broadcast
    CP->>CP: Extract Objects
    CP->>CP: BCS Encode
    CP->>NATS: Publish to sui.objects.{prefix}
    
    NATS->>IS: Pull Message
    IS->>IS: BCS Decode
    IS->>PS: Store Object
    IS->>TI: Index by Type
    IS->>HI: Update Holder Balance
    IS->>HI: Update Top Holders Index
    IS->>HI: Update Coin Stats
    
    Note over HI: Batch updates every 100ms
```

### Query Flow (Read Path)

#### Single Wallet Query

```mermaid
sequenceDiagram
    participant C as Client
    participant RPC as RPC Server
    participant D as DealerService
    participant S1 as Shard 1
    participant S2 as Shard 2
    participant S3 as Shard 3
    participant Redis as Redis Cache

    C->>RPC: POST /sui/getOwnedObjects
    RPC->>D: RouteRequest(owner)
    
    Note over D: Broadcast to all shards<br/>(owner could be anywhere)
    
    par Parallel Queries
        D->>S1: QueryByOwner(owner)
        D->>S2: QueryByOwner(owner)
        D->>S3: QueryByOwner(owner)
    end
    
    S1->>Redis: Check Cache
    Redis-->>S1: Cache Miss
    S1->>S1: Query PebbleDB owner index
    S1->>Redis: Update Cache
    S1-->>D: Results (2 objects)
    
    S2->>Redis: Check Cache
    Redis-->>S2: Cache Hit
    S2-->>D: Results (5 objects)
    
    S3->>S3: Query PebbleDB
    S3-->>D: Results (0 objects)
    
    D->>D: Aggregate Results
    D-->>RPC: Combined Response (7 objects)
    RPC-->>C: JSON Response
```

#### Top Holders Query

```mermaid
sequenceDiagram
    participant C as Client
    participant RPC as RPC Server
    participant D as DealerService
    participant S1 as Shard 1
    participant S2 as Shard 2
    participant S3 as Shard 3
    participant Redis as Redis Cache

    C->>RPC: POST /sui/getTopHolders
    RPC->>D: GetTopHolders(coinType, limit=100)
    
    D->>Redis: Check Cache ("top:SUI:100")
    Redis-->>D: Cache Miss
    
    Note over D: Query all shards<br/>(need global top 100)
    
    par Parallel Queries
        D->>S1: GetTopHolders(coinType, 100)
        D->>S2: GetTopHolders(coinType, 100)
        D->>S3: GetTopHolders(coinType, 100)
    end
    
    S1->>S1: Scan "top:{type}:" reverse
    S1-->>D: Top 100 from shard 1
    
    S2->>S2: Scan "top:{type}:" reverse
    S2-->>D: Top 100 from shard 2
    
    S3->>S3: Scan "top:{type}:" reverse
    S3-->>D: Top 100 from shard 3
    
    D->>D: Merge-sort 3 streams
    D->>D: Take top 100
    D->>Redis: Cache result (TTL: 60s)
    D-->>RPC: Top 100 holders
    RPC-->>C: JSON Response
```

---

## API Design

### New gRPC Methods

```protobuf
service ShardService {
  // Existing methods...
  
  // NEW: Get aggregated holder balance
  rpc GetHolderBalance(GetHolderBalanceRequest) returns (GetHolderBalanceResponse);
  
  // NEW: Get top N holders (streaming)
  rpc GetTopHolders(GetTopHoldersRequest) returns (stream HolderBalance);
  
  // NEW: Get coin statistics
  rpc GetCoinStats(GetCoinStatsRequest) returns (GetCoinStatsResponse);
  
  // NEW: Check if owner has coins (bloom filter)
  rpc MayHaveCoins(MayHaveCoinsRequest) returns (MayHaveCoinsResponse);
}

message GetHolderBalanceRequest {
  string owner = 1;
  string coin_type = 2;
}

message GetHolderBalanceResponse {
  HolderBalance balance = 1;
  bool found = 2;
}

message GetTopHoldersRequest {
  string coin_type = 1;
  uint64 limit = 2;
  optional string cursor = 3;
}

message HolderBalance {
  string owner = 1;
  string coin_type = 2;
  uint64 total_balance = 3;
  uint64 num_coins = 4;
  uint64 last_updated = 5;
}

message GetCoinStatsRequest {
  string coin_type = 1;
}

message GetCoinStatsResponse {
  CoinTypeStats stats = 1;
}

message CoinTypeStats {
  string coin_type = 1;
  uint64 unique_holders = 2;
  uint64 total_coins = 3;
  uint64 total_supply = 4;
  uint64 top10_supply = 5;
  uint64 top100_supply = 6;
  uint64 last_updated = 7;
}

message MayHaveCoinsRequest {
  string owner = 1;
  string coin_type = 2;
}

message MayHaveCoinsResponse {
  bool may_have = 1;  // false = definitely not, true = maybe
}
```

### New HTTP Endpoints

```go
// Get aggregated balance for owner
POST /sui/getHolderBalance
{
  "owner": "0x1234...abcd",
  "coinType": "0x2::coin::Coin<0x2::sui::SUI>"
}

// Get top holders
POST /sui/getTopHolders
{
  "coinType": "0x2::coin::Coin<0x2::sui::SUI>",
  "limit": 100,
  "cursor": "optional_pagination_cursor"
}

// Get coin statistics
POST /sui/getCoinStats
{
  "coinType": "0x2::coin::Coin<0x2::sui::SUI>"
}

// Stream top holders (NDJSON)
GET /stream/sui_getTopHolders?coinType=0x2::coin::Coin<0x2::sui::SUI>&limit=1000
```

---

## Component Breakdown

### 1. HolderIndexService (NEW)

**File:** `node_services/holder_index.go`

**Responsibilities:**
- Maintain holder balance aggregations
- Update top holders sorted index
- Update coin statistics
- Manage bloom filters

**Key Methods:**
```go
type HolderIndexService struct {
    db          *pebble.DB
    bloomFilter *bloom.BloomFilter
    batcher     *IndexBatcher
    mu          sync.RWMutex
}

// Update holder balance when coin object changes
func (s *HolderIndexService) UpdateHolderBalance(obj *Object) error

// Get aggregated balance for owner
func (s *HolderIndexService) GetHolderBalance(owner, coinType string) (*HolderBalance, error)

// Get top N holders (sorted by balance)
func (s *HolderIndexService) GetTopHolders(coinType string, limit int) ([]*HolderBalance, error)

// Get coin statistics
func (s *HolderIndexService) GetCoinStats(coinType string) (*CoinTypeStats, error)

// Check bloom filter
func (s *HolderIndexService) MayHaveCoins(owner, coinType string) bool
```

### 2. IndexBatcher (NEW)

**File:** `node_services/index_batcher.go`

**Responsibilities:**
- Buffer index updates
- Flush periodically (100ms) or when batch full (1000 items)
- Reduce fsync calls by 100x

**Key Methods:**
```go
type IndexBatcher struct {
    updates chan *IndexUpdate
    batch   *pebble.Batch
    ticker  *time.Ticker
}

func (b *IndexBatcher) Add(key, value []byte)
func (b *IndexBatcher) Flush() error
```

### 3. CacheLayer (NEW)

**File:** `services/cache_layer.go`

**Responsibilities:**
- Multi-tier caching (L1: LRU, L2: Redis)
- Cache invalidation on updates
- TTL management

**Key Methods:**
```go
type CacheLayer struct {
    l1 *lru.Cache      // 128MB in-process
    l2 *redis.Client   // 1GB shared
}

func (c *CacheLayer) Get(key string) (interface{}, bool)
func (c *CacheLayer) Set(key string, value interface{}, ttl time.Duration)
func (c *CacheLayer) Invalidate(key string)
```

### 4. DealerService Updates

**File:** `services/dealer.go`

**New Methods:**
```go
// Aggregate holder balances across shards
func (d *DealerService) GetHolderBalance(owner, coinType string) (*HolderBalance, error)

// Merge-sort top holders from all shards
func (d *DealerService) GetTopHolders(coinType string, limit int) ([]*HolderBalance, error)

// Aggregate stats from all shards
func (d *DealerService) GetCoinStats(coinType string) (*CoinTypeStats, error)

// Check bloom filters before querying
func (d *DealerService) optimizeShardQuery(owner, coinType string) []uint8
```

---

## Design Decisions

### Decision 1: Aggregate at Ingestion vs Query Time

**Options:**
- A) Aggregate at query time (scan all Coin objects)
- B) Aggregate at ingestion time (materialized views)

**Chosen:** B (Aggregate at ingestion)

**Rationale:**
- Query latency: <1ms vs 50-200ms
- Read:Write ratio 1000:1 (optimize for reads)
- Storage overhead: +20% (acceptable)
- Complexity: Moderate (worth the performance gain)

**Trade-offs:**
- ✅ 50-200x faster queries
- ✅ Constant query time (not dependent on object count)
- ❌ +20% storage (holder index + stats)
- ❌ More complex ingestion logic

---

### Decision 2: Bloom Filter for Existence Checks

**Options:**
- A) Query all shards for every wallet lookup
- B) Use bloom filters to skip shards

**Chosen:** B (Bloom filters)

**Rationale:**
- Reduces cross-shard queries by 60-80%
- False positive rate: 1% (acceptable)
- Memory cost: 10MB per shard (10M holders)
- Latency improvement: 50ms → 10-20ms

**Trade-offs:**
- ✅ 60-80% fewer shard queries
- ✅ 2-5x faster wallet lookups
- ❌ 1% false positives (query shard unnecessarily)
- ❌ 10MB memory per shard

---

### Decision 3: Redis for L2 Cache

**Options:**
- A) Only in-process LRU cache
- B) Shared Redis cache across shards

**Chosen:** B (Redis L2 cache)

**Rationale:**
- Hot data shared across RPC servers
- Reduces duplicate queries to same shard
- Cache hit rate: 40-60% (L1) + 20-30% (L2) = 60-90% total
- Cost: 1 Redis instance (400MB)

**Trade-offs:**
- ✅ 60-90% cache hit rate (vs 40-60% L1 only)
- ✅ Shared cache across RPC servers
- ❌ Network latency for L2 hits (~1ms)
- ❌ Additional Redis infrastructure

---

### Decision 4: Batch Index Updates

**Options:**
- A) Update indexes immediately per object
- B) Batch updates every 100ms

**Chosen:** B (Batch updates)

**Rationale:**
- Reduces fsync calls by 100x
- Ingestion throughput: 15k/sec → 50k/sec
- Acceptable delay: 100ms (within 500ms SLA)
- Simplifies concurrency (single writer)

**Trade-offs:**
- ✅ 3x ingestion throughput
- ✅ Lower disk I/O
- ❌ +100ms query latency (worst case)
- ❌ More complex error handling

---

## Non-Functional Requirements

### Performance Targets

| Metric | Target | How Achieved |
|--------|--------|--------------|
| **Query Latency (cached)** | <1ms | L1 LRU cache (in-process) |
| **Query Latency (disk)** | <5ms | PebbleDB + gRPC + Protobuf |
| **Top Holders Query** | <20ms | Pre-sorted index + merge-sort |
| **Holder Stats** | <1ms | Materialized aggregates |
| **Ingestion Throughput** | 50k/sec | Batch updates + compression |
| **Cache Hit Rate** | 60-90% | Multi-tier (L1 + L2) |

### Scalability

- **Horizontal:** Add more shard nodes (256 logical partitions)
- **Vertical:** Increase shard node resources (CPU, memory, disk)
- **Sharding:** Hex-prefix ensures uniform distribution
- **Bottlenecks:** NATS throughput (100k/sec), PebbleDB write throughput (50k/sec)

### Reliability

- **Data Durability:** PebbleDB with fsync, NATS persistence
- **Fault Tolerance:** Shard failures handled gracefully (partial results)
- **Recovery:** Automatic replay from NATS on shard restart
- **Monitoring:** Prometheus metrics for all components

### Security

- **API Keys:** Required for all queries
- **Rate Limiting:** Per-key limits (1000 req/min)
- **Input Validation:** Sanitize all user inputs
- **DoS Protection:** Query timeouts, result size limits

---

## Mermaid Diagrams

### Index Structure

```mermaid
graph LR
    subgraph PebbleDB
        OBJ[Object Storage<br/>obj:*]
        TYPE[Type Index<br/>type:*]
        OWNER[Owner Index<br/>owner:*]
        HOLDER[Holder Balance<br/>holder:*]
        TOP[Top Holders<br/>top:*]
        STATS[Coin Stats<br/>stats:*]
    end
    
    OBJ -->|Primary| TYPE
    OBJ -->|Primary| OWNER
    TYPE -->|Aggregate| HOLDER
    HOLDER -->|Sort| TOP
    HOLDER -->|Aggregate| STATS
    
    style HOLDER fill:#ffeb3b
    style TOP fill:#ffeb3b
    style STATS fill:#ffeb3b
```

### Ingestion Pipeline

```mermaid
graph TD
    NATS[NATS Message] -->|BCS Bytes| Decode[BCS Decoder]
    Decode -->|Object| Extract[Extract Coin Info]
    Extract -->|Is Coin?| Check{Coin Type?}
    
    Check -->|Yes| Store[Store Object]
    Check -->|No| Store
    
    Store --> TypeIdx[Update Type Index]
    Store --> OwnerIdx[Update Owner Index]
    
    Check -->|Yes| HolderIdx[Update Holder Balance]
    HolderIdx --> TopIdx[Update Top Holders]
    HolderIdx --> StatsIdx[Update Coin Stats]
    HolderIdx --> Bloom[Update Bloom Filter]
    
    TopIdx --> Batch[Index Batcher]
    StatsIdx --> Batch
    Bloom --> Batch
    
    Batch -->|Every 100ms| Flush[Flush to PebbleDB]
    
    style HolderIdx fill:#4caf50
    style TopIdx fill:#4caf50
    style StatsIdx fill:#4caf50
    style Bloom fill:#4caf50
```

---

## Related Documents

- [Requirements: Token Holder Queries](../requirements/token-holder-queries.md)
- [Planning: Token Holder Tasks](../planning/token-holder-tasks.md)
- [Implementation: Holder Index Service](../implementation/holder-index-service.md)

