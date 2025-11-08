---
phase: planning
title: Hybrid Transaction Cache Implementation
description: Cache recent transactions locally with fullnode fallback for historical queries
---

# Hybrid Transaction Cache Implementation Plan

**Feature Name:** transaction-cache  
**Created:** 2025-11-05  
**Status:** Planning Complete  
**Estimated Effort:** 12 hours

---

## Problem Statement

Transaction query methods (GetTransaction, BatchGetTransactions) cannot be implemented without transaction storage. However, storing all historical transactions would require significant storage and complexity.

**Key Insight:** 90% of transaction queries are for recent transactions (status checks, confirmations), while only 10% are for historical data.

---

## Solution: Hybrid Approach

### Architecture

```
┌─────────────────────────────────────────────────┐
│  LedgerService.GetTransaction(digest)          │
└──────────────────┬──────────────────────────────┘
                   │
                   ▼
         ┌─────────────────┐
         │ Try Local Cache │ ◄── 90% hit rate
         └────────┬────────┘
                  │
         ┌────────┴────────┐
         │                 │
    Hit  │            Miss │
         ▼                 ▼
   ┌─────────┐      ┌──────────────┐
   │ Return  │      │ Query        │
   │ <5ms    │      │ Fullnode     │
   └─────────┘      │ ~100ms       │
                    └──────┬───────┘
                           │
                           ▼
                    ┌──────────────┐
                    │ Cache Result │
                    │ (Optional)   │
                    └──────────────┘
```

### Components

1. **TransactionStore** - Local PebbleDB cache
2. **SuiFullnodeClient** - gRPC client for fallback
3. **IngestService Extension** - Extract and store transactions
4. **Metrics** - Track performance and hit rates

---

## Task Breakdown

### Task 4.2.4a: TransactionStore Service (4h)

**File:** `node_services/transaction_store.go`

**Responsibilities:**
- Store transactions in PebbleDB
- Index by digest (primary key)
- Index by checkpoint (for cleanup)
- LRU eviction (keep last N checkpoints)
- Thread-safe operations

**Key Functions:**
```go
type TransactionStore struct {
    db             *pebble.DB
    maxCheckpoints uint64
    mu             sync.RWMutex
}

// Store transaction from checkpoint
func (s *TransactionStore) Store(
    checkpoint uint64,
    digest string,
    tx *dto.Transaction,
) error

// Get transaction by digest
func (s *TransactionStore) Get(
    ctx context.Context,
    digest string,
) (*dto.Transaction, error)

// Cleanup old checkpoints
func (s *TransactionStore) CleanupOldCheckpoints(
    latestCheckpoint uint64,
) error

// Get cache statistics
func (s *TransactionStore) GetStats() *CacheStats
```

**Storage Schema:**
```
Key Format:
- tx:{digest} → transaction data (BCS or JSON)
- cp:{checkpoint}:tx:{digest} → checkpoint index
- meta:oldest_checkpoint → uint64
- meta:newest_checkpoint → uint64
- meta:tx_count → uint64
```

**Configuration:**
```go
const (
    DefaultMaxCheckpoints = 1000
    DefaultMaxStorageSize = 100 * 1024 * 1024 // 100MB
)
```

**Acceptance Criteria:**
- [ ] Store and retrieve transactions
- [ ] Checkpoint-based indexing
- [ ] Auto-cleanup old checkpoints
- [ ] Thread-safe operations
- [ ] Unit tests with 80%+ coverage

---

### Task 4.2.4b: SuiFullnodeClient (2h)

**File:** `services/sui_fullnode_client.go`

**Responsibilities:**
- gRPC connection to Sui fullnode
- Connection pooling and reuse
- Retry logic with exponential backoff
- Circuit breaker for failures
- Health monitoring

**Key Functions:**
```go
type SuiFullnodeClient struct {
    conn       *grpc.ClientConn
    ledger     pb.LedgerServiceClient
    url        string
    retryPolicy *RetryPolicy
    mu         sync.RWMutex
}

// Create new client
func NewSuiFullnodeClient(url string) (*SuiFullnodeClient, error)

// Get transaction from fullnode
func (c *SuiFullnodeClient) GetTransaction(
    ctx context.Context,
    req *pb.GetTransactionRequest,
) (*pb.GetTransactionResponse, error)

// Batch get transactions
func (c *SuiFullnodeClient) BatchGetTransactions(
    ctx context.Context,
    req *pb.BatchGetTransactionsRequest,
) (*pb.BatchGetTransactionsResponse, error)

// Health check
func (c *SuiFullnodeClient) HealthCheck(ctx context.Context) error

// Close connection
func (c *SuiFullnodeClient) Close() error
```

**Configuration:**
```bash
# .env
SUI_FULLNODE_URL=https://fullnode.mainnet.sui.io:443
SUI_FULLNODE_ENABLED=true
SUI_FULLNODE_TIMEOUT=30s
SUI_FULLNODE_MAX_RETRIES=3
```

**Acceptance Criteria:**
- [ ] Connect to Sui fullnode
- [ ] Retry logic with backoff
- [ ] Connection pooling
- [ ] Health monitoring
- [ ] Unit tests with mocked fullnode

---

### Task 4.2.4c: Extend IngestService (4h)

**File:** `services/ingest_service.go`

**Responsibilities:**
- Extract transactions from checkpoint data
- Store in TransactionStore
- Maintain checkpoint→transaction mapping
- Trigger cleanup on new checkpoints

**Changes:**
```go
type IngestService struct {
    // ... existing fields
    txStore *TransactionStore  // NEW
}

// Enhanced checkpoint processing
func (svc *IngestService) processCheckpoint(
    checkpoint *dto.CheckpointData,
) error {
    // 1. Process objects (existing)
    svc.processObjects(checkpoint.Objects)
    
    // 2. Process transactions (NEW)
    for _, tx := range checkpoint.Transactions {
        err := svc.txStore.Store(
            checkpoint.SequenceNumber,
            tx.Digest,
            tx,
        )
        if err != nil {
            log.Error().Err(err).Msg("Failed to store transaction")
        }
    }
    
    // 3. Cleanup old checkpoints (NEW)
    if checkpoint.SequenceNumber % 100 == 0 {
        svc.txStore.CleanupOldCheckpoints(checkpoint.SequenceNumber)
    }
    
    return nil
}
```

**Checkpoint Data Structure:**
```go
type CheckpointData struct {
    SequenceNumber uint64
    Digest         string
    Timestamp      uint64
    Objects        []*SuiObject
    Transactions   []*Transaction  // NEW
}

type Transaction struct {
    Digest      string
    Sender      string
    GasData     *GasData
    Commands    []*Command
    Effects     *TransactionEffects
    Events      []*Event
    Timestamp   uint64
}
```

**Acceptance Criteria:**
- [ ] Extract transactions from checkpoints
- [ ] Store in TransactionStore
- [ ] Cleanup old checkpoints
- [ ] Handle errors gracefully
- [ ] Integration tests

---

### Task 4.2.4d: Metrics & Monitoring (2h)

**File:** `services/transaction_metrics.go`

**Responsibilities:**
- Track cache hit/miss rates
- Monitor query latency (local vs remote)
- Track storage size
- Monitor fullnode availability

**Metrics:**
```go
type TransactionMetrics struct {
    // Cache performance
    CacheHits      prometheus.Counter
    CacheMisses    prometheus.Counter
    CacheHitRate   prometheus.Gauge
    
    // Query latency
    LocalQueryLatency  prometheus.Histogram
    RemoteQueryLatency prometheus.Histogram
    
    // Storage
    StorageSize        prometheus.Gauge
    TransactionCount   prometheus.Gauge
    OldestCheckpoint   prometheus.Gauge
    NewestCheckpoint   prometheus.Gauge
    
    // Fullnode health
    FullnodeAvailable  prometheus.Gauge
    FullnodeErrors     prometheus.Counter
}
```

**Dashboard Queries:**
```promql
# Cache hit rate
rate(tx_cache_hits_total[5m]) / 
  (rate(tx_cache_hits_total[5m]) + rate(tx_cache_misses_total[5m]))

# Average query latency
histogram_quantile(0.95, tx_query_latency_seconds)

# Storage growth
tx_storage_size_bytes
```

**Acceptance Criteria:**
- [ ] Prometheus metrics exposed
- [ ] Grafana dashboard template
- [ ] Alerting rules defined
- [ ] Documentation for metrics

---

## Implementation Order

### Phase 1: Foundation (Day 1)
1. Create TransactionStore service
2. Add unit tests
3. Test storage and retrieval

### Phase 2: Fullnode Integration (Day 1)
4. Create SuiFullnodeClient
5. Add retry logic
6. Test connection

### Phase 3: Ingestion (Day 2)
7. Extend IngestService
8. Add transaction extraction
9. Test end-to-end flow

### Phase 4: Metrics & Polish (Day 2)
10. Add metrics
11. Create dashboard
12. Documentation

---

## Configuration

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `TX_CACHE_ENABLED` | `true` | Enable transaction cache |
| `TX_CACHE_MAX_CHECKPOINTS` | `1000` | Max checkpoints to cache |
| `TX_CACHE_MAX_SIZE_MB` | `100` | Max storage size |
| `SUI_FULLNODE_URL` | Required | Fullnode gRPC URL |
| `SUI_FULLNODE_ENABLED` | `true` | Enable fullnode fallback |
| `SUI_FULLNODE_TIMEOUT` | `30s` | Request timeout |
| `SUI_FULLNODE_MAX_RETRIES` | `3` | Max retry attempts |

### Example Configuration

```bash
# .env
TX_CACHE_ENABLED=true
TX_CACHE_MAX_CHECKPOINTS=1000
TX_CACHE_MAX_SIZE_MB=100

SUI_FULLNODE_URL=https://fullnode.mainnet.sui.io:443
SUI_FULLNODE_ENABLED=true
SUI_FULLNODE_TIMEOUT=30s
SUI_FULLNODE_MAX_RETRIES=3
```

---

## Expected Performance

### Cache Hit Scenario (90% of queries)
- **Latency:** <5ms
- **Source:** Local PebbleDB
- **Cost:** Minimal (disk I/O)

### Cache Miss Scenario (10% of queries)
- **Latency:** ~100ms
- **Source:** Sui fullnode
- **Cost:** Network + fullnode processing

### Average Performance
- **Average Latency:** ~15ms
- **P50:** 5ms
- **P95:** 100ms
- **P99:** 150ms

### Storage
- **Per Transaction:** ~1-2KB
- **1000 Checkpoints:** ~100MB
- **Growth Rate:** Stable (LRU eviction)

---

## Testing Strategy

### Unit Tests
- [ ] TransactionStore CRUD operations
- [ ] Checkpoint cleanup logic
- [ ] SuiFullnodeClient connection
- [ ] Retry logic
- [ ] Metrics collection

### Integration Tests
- [ ] End-to-end transaction flow
- [ ] Cache hit scenario
- [ ] Cache miss + fullnode fallback
- [ ] Cleanup on checkpoint ingestion
- [ ] Error handling

### Performance Tests
- [ ] Benchmark local queries
- [ ] Benchmark fullnode queries
- [ ] Stress test with high query rate
- [ ] Storage growth over time

### Manual Testing
- [ ] Query recent transaction (should hit cache)
- [ ] Query old transaction (should hit fullnode)
- [ ] Monitor metrics dashboard
- [ ] Verify cleanup happens
- [ ] Test fullnode unavailable scenario

---

## Risks & Mitigation

### Risk 1: Fullnode Unavailability
**Impact:** High (10% of queries fail)  
**Probability:** Medium

**Mitigation:**
- Multiple fullnode endpoints
- Circuit breaker to prevent cascading failures
- Graceful degradation (return cached data if available)
- Alert on fullnode errors

### Risk 2: Storage Growth
**Impact:** Medium (disk space)  
**Probability:** Low (LRU eviction)

**Mitigation:**
- Monitor storage size
- Alert on >80% of max size
- Configurable max size
- Manual cleanup command

### Risk 3: Cache Inconsistency
**Impact:** Low (stale data)  
**Probability:** Low

**Mitigation:**
- TTL on cached transactions (optional)
- Refresh on fullnode query
- Version tracking
- Cache invalidation on reorg (rare)

### Risk 4: Performance Degradation
**Impact:** Medium (slower queries)  
**Probability:** Low

**Mitigation:**
- Monitor P95/P99 latencies
- Index optimization
- Connection pooling
- Query batching

---

## Success Criteria

### Functional
- [ ] GetTransaction works for recent transactions (<5ms)
- [ ] GetTransaction works for old transactions (~100ms)
- [ ] BatchGetTransactions works efficiently
- [ ] Automatic cleanup maintains storage limit
- [ ] Graceful fallback when fullnode unavailable

### Performance
- [ ] 90%+ cache hit rate for production traffic
- [ ] <5ms P50 latency
- [ ] <100ms P95 latency
- [ ] Storage stays under 100MB

### Quality
- [ ] 80%+ test coverage
- [ ] All integration tests pass
- [ ] Metrics dashboard functional
- [ ] Documentation complete

---

## Next Steps

1. **Review & Approve** - Get stakeholder sign-off
2. **Start 4.2.4a** - Implement TransactionStore
3. **Test Locally** - Verify storage works
4. **Continue 4.2.4b-d** - Complete remaining tasks
5. **Integration Test** - End-to-end validation
6. **Deploy** - Roll out to staging first

---

## Related Documents

- [Official gRPC Migration Plan](./official-grpc-migration.md)
- [LedgerService Implementation](../../services/ledger_service.go)
- [IngestService](../../services/ingest_service.go)
- [Task Checklist](../../TASK_CHECKLIST.md)

---

**Status:** Ready for Implementation  
**Next Task:** 4.2.4a - TransactionStore Service  
**Estimated Start:** 2025-11-05

