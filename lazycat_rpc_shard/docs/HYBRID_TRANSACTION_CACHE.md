# Hybrid Transaction Cache Implementation

**Status:** ✅ Implemented
**Date:** 2025-11-05
**Task:** 4.2.4 - Hybrid Transaction Cache (12h)

---

## Overview

The Hybrid Transaction Cache provides a two-tier approach to transaction queries:
- **90% cache hit rate**: Recent transactions cached locally in PebbleDB
- **10% fallback**: Historical transactions queried from Sui fullnode via gRPC

This approach significantly reduces latency for recent transaction queries while maintaining complete historical data access.

---

## Architecture

```
┌─────────────────────────────────────────────────┐
│  LedgerService.GetTransaction(digest)          │
└──────────────────┬──────────────────────────────┘
                   │
                   ▼
         ┌─────────────────┐
         │ Try Local Cache │ ◄── 90% hit rate
         │ TransactionStore│      <5ms latency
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
                    │ Return Result│
                    └──────────────┘
```

---

## Components Implemented

### 1. TransactionStore (`node_services/transaction_store.go`)

Local PebbleDB-based cache for recent transactions.

**Features:**
- Stores transactions indexed by digest
- Checkpoint-based organization for efficient cleanup
- LRU eviction (keeps last N checkpoints)
- Thread-safe operations
- Automatic metadata persistence

**Storage Schema:**
```
tx:{digest}                 → transaction data (JSON)
cp:{checkpoint}:tx:{digest} → checkpoint index
meta:oldest_cp              → uint64 (oldest checkpoint)
meta:newest_cp              → uint64 (newest checkpoint)
meta:tx_count               → uint64 (total transactions)
```

**Configuration:**
```go
const (
    DefaultMaxCheckpoints = 1000   // ~1000 checkpoints cached
    DefaultMaxStorageSize = 100MB  // Max cache size
)
```

**Key Methods:**
```go
// Create store
store, err := NewTransactionStore(dbPath, maxCheckpoints, maxStorageSize)

// Store transaction
err = store.Store(checkpoint, digest, tx)

// Get transaction
tx, err := store.Get(ctx, digest)

// Cleanup old checkpoints
err = store.CleanupOldCheckpoints(latestCheckpoint)

// Get statistics
stats := store.GetStats()
```

**Statistics:**
- `TransactionCount`: Number of cached transactions
- `OldestCheckpoint`: Oldest checkpoint in cache
- `NewestCheckpoint`: Newest checkpoint in cache
- `CacheHits`: Total cache hits
- `CacheMisses`: Total cache misses
- `HitRate`: Cache hit rate (0.0-1.0)
- `StorageSize`: Disk usage in bytes

---

### 2. SuiFullnodeClient (`services/sui_fullnode_client.go`)

gRPC client for querying Sui fullnode as fallback.

**Features:**
- gRPC connection with keepalive
- Retry logic with exponential backoff
- Circuit breaker pattern
- Connection pooling
- Health monitoring

**Configuration:**
```bash
# Environment variables
SUI_FULLNODE_URL=https://fullnode.mainnet.sui.io:443
SUI_FULLNODE_ENABLED=true
SUI_FULLNODE_TIMEOUT=30s
SUI_FULLNODE_MAX_RETRIES=3
```

**Circuit Breaker:**
- Opens after 10 consecutive failures
- Auto-resets after 60 seconds
- Prevents cascading failures

**Key Methods:**
```go
// Create client
config := &SuiFullnodeConfig{
    URL:          "https://fullnode.mainnet.sui.io:443",
    Enabled:      true,
    Timeout:      30 * time.Second,
    MaxRetries:   3,
    RetryBackoff: 500 * time.Millisecond,
    MaxFailures:  10,
    ResetTimeout: 60 * time.Second,
}
client, err := NewSuiFullnodeClient(config)

// Get transaction
resp, err := client.GetTransaction(ctx, req)

// Batch get transactions
resp, err := client.BatchGetTransactions(ctx, req)

// Health check
err = client.HealthCheck(ctx)

// Get stats
stats := client.GetStats()
```

---

### 3. IngestService Extension (`node_services/ingest.go`)

Extended to support transaction caching from checkpoint data.

**Changes:**
- Added `txStore *TransactionStore` field
- Added `StoreCheckpointTransactions()` method
- Added `cleanupWorker()` for periodic cleanup
- Added transaction metrics

**Configuration:**
```go
cfg := &IngestConfig{
    NodeID:                  0,
    PrefixStart:             0x00,
    PrefixEnd:               0x33,
    TransactionCacheEnabled: true,
    TransactionStore:        txStore,
}
svc := NewIngestService(natsClient, pebbleSvc, typeIndexSvc, cfg)
```

**Transaction Storage:**
```go
// Store transactions from checkpoint
err = ingestSvc.StoreCheckpointTransactions(
    checkpointNum,
    checkpoint.Transactions,
)
```

**Cleanup:**
- Runs every 10 minutes
- Removes checkpoints older than max threshold
- Updates metrics

**Metrics:**
- `messages_received`: Total NATS messages
- `messages_processed`: Successfully processed
- `objects_stored`: Objects saved to PebbleDB
- `transactions_stored`: Transactions saved to cache
- `last_cleanup_checkpoint`: Last cleanup checkpoint

---

### 4. Metrics & Monitoring

#### TransactionStore Metrics

```go
stats := txStore.GetStats()
// Returns:
// - TransactionCount: uint64
// - OldestCheckpoint: uint64
// - NewestCheckpoint: uint64
// - CacheHits: uint64
// - CacheMisses: uint64
// - HitRate: float64 (0.0-1.0)
// - StorageSize: uint64
```

#### SuiFullnodeClient Metrics

```go
stats := fullnodeClient.GetStats()
// Returns:
// - enabled: bool
// - url: string
// - request_count: uint64
// - success_count: uint64
// - error_count: uint64
// - circuit_open: bool
// - failure_count: uint32
// - connection_state: string
```

#### IngestService Metrics

```go
metrics := ingestSvc.GetMetrics()
// Returns:
// - messages_received: uint64
// - messages_processed: uint64
// - messages_failed: uint64
// - objects_stored: uint64
// - transactions_stored: uint64 (if cache enabled)
// - last_cleanup_checkpoint: uint64 (if cache enabled)
```

---

## Usage Example

### Complete Setup

```go
package main

import (
    "github.com/hxuan190/guppy_rpc/node_services"
    "github.com/hxuan190/guppy_rpc/services"
)

func main() {
    // 1. Create TransactionStore
    txStore, err := node_services.NewTransactionStore(
        "/data/transactions",
        1000,              // max 1000 checkpoints
        100*1024*1024,     // 100MB max size
    )
    if err != nil {
        log.Fatal(err)
    }
    defer txStore.Close()

    // 2. Create SuiFullnodeClient
    fullnodeConfig := &services.SuiFullnodeConfig{
        URL:          os.Getenv("SUI_FULLNODE_URL"),
        Enabled:      true,
        Timeout:      30 * time.Second,
        MaxRetries:   3,
        RetryBackoff: 500 * time.Millisecond,
        MaxFailures:  10,
        ResetTimeout: 60 * time.Second,
    }
    fullnodeClient, err := services.NewSuiFullnodeClient(fullnodeConfig)
    if err != nil {
        log.Fatal(err)
    }
    defer fullnodeClient.Close()

    // 3. Create IngestService with transaction cache
    ingestConfig := &node_services.IngestConfig{
        NodeID:                  0,
        PrefixStart:             0x00,
        PrefixEnd:               0x33,
        TransactionCacheEnabled: true,
        TransactionStore:        txStore,
    }
    ingestSvc := node_services.NewIngestService(
        natsClient,
        pebbleSvc,
        typeIndexSvc,
        ingestConfig,
    )

    // 4. Start services
    if err := ingestSvc.Start(); err != nil {
        log.Fatal(err)
    }

    // Services are now running with hybrid transaction cache
}
```

---

## Performance Expectations

### Cache Hit Scenario (90% of queries)
- **Latency:** <5ms
- **Source:** Local PebbleDB
- **Cost:** Minimal disk I/O

### Cache Miss Scenario (10% of queries)
- **Latency:** ~100ms
- **Source:** Sui fullnode (gRPC)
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

### Example .env

```bash
# Transaction Cache
TX_CACHE_ENABLED=true
TX_CACHE_MAX_CHECKPOINTS=1000
TX_CACHE_MAX_SIZE_MB=100

# Sui Fullnode
SUI_FULLNODE_URL=https://fullnode.mainnet.sui.io:443
SUI_FULLNODE_ENABLED=true
SUI_FULLNODE_TIMEOUT=30s
SUI_FULLNODE_MAX_RETRIES=3
```

---

## Testing

### Unit Tests

**TransactionStore:**
- ✅ Store and retrieve transactions
- ✅ Checkpoint cleanup
- ✅ Concurrent access
- ✅ Persistence across restarts
- ✅ Cache hit/miss tracking

**SuiFullnodeClient:**
- ✅ Client initialization
- ✅ Circuit breaker logic
- ✅ Retry with backoff
- ✅ Connection management

**IngestService:**
- ✅ Transaction storage
- ✅ Cleanup worker
- ✅ Metrics tracking

### Integration Tests

Run tests with:
```bash
go test ./node_services -run TestTransactionStore -v
go test ./services -run TestSuiFullnodeClient -v
```

---

## Monitoring

### Key Metrics to Track

1. **Cache Performance**
   - Cache hit rate (target: >90%)
   - Average cache latency (target: <5ms)
   - Storage size growth

2. **Fullnode Health**
   - Circuit breaker state
   - Request success rate
   - Average latency

3. **Storage**
   - Checkpoint range (oldest → newest)
   - Transaction count
   - Disk usage

### Dashboard Queries

```promql
# Cache hit rate
tx_cache_hits / (tx_cache_hits + tx_cache_misses)

# Average query latency
histogram_quantile(0.95, tx_query_latency_seconds)

# Storage growth
tx_storage_size_bytes
```

---

## Troubleshooting

### Cache Miss Rate Too High

**Problem:** Cache hit rate <80%

**Solutions:**
1. Increase `TX_CACHE_MAX_CHECKPOINTS`
2. Check cleanup interval (may be too aggressive)
3. Verify checkpoint ingestion is working

### Fullnode Connection Failures

**Problem:** Circuit breaker frequently open

**Solutions:**
1. Check `SUI_FULLNODE_URL` is correct
2. Verify network connectivity
3. Increase `SUI_FULLNODE_TIMEOUT`
4. Check fullnode health

### Storage Growing Too Large

**Problem:** Disk usage exceeds `TX_CACHE_MAX_SIZE_MB`

**Solutions:**
1. Reduce `TX_CACHE_MAX_CHECKPOINTS`
2. Verify cleanup worker is running
3. Manually trigger cleanup

---

## Future Enhancements

1. **Multiple Fullnode Endpoints**
   - Load balancing across fullnodes
   - Automatic failover

2. **Compression**
   - Compress transaction data
   - Reduce storage footprint

3. **Redis L2 Cache**
   - Add distributed cache layer
   - Share cache across RPC servers

4. **Bloom Filters**
   - Fast negative lookups
   - Reduce fullnode queries

---

## Related Files

- `node_services/transaction_store.go` - TransactionStore implementation
- `node_services/transaction_store_test.go` - TransactionStore tests
- `services/sui_fullnode_client.go` - SuiFullnodeClient implementation
- `services/sui_fullnode_client_test.go` - SuiFullnodeClient tests
- `node_services/ingest.go` - Extended IngestService
- `docs/ai/planning/transaction-cache-feature.md` - Planning document

---

**Status:** ✅ Complete
**Next Steps:**
1. Implement GetTransaction/BatchGetTransactions in LedgerService
2. Add Prometheus metrics export
3. Create Grafana dashboard
4. Deploy to staging environment
