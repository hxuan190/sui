---
phase: planning
title: Token Holder Query Implementation Plan
description: Detailed task breakdown and timeline for token holder indexing
---

# Token Holder Query Implementation Plan

## Overview

**Goal:** Add high-performance token holder query capabilities to existing Sui RPC shard system

**Timeline:** 2-3 weeks (80-120 hours)

**Dependencies:** Phase 1-5 complete (foundation, storage, RPC, runtime)

---

## Milestones

- [x] **Milestone 0:** Foundation Complete (Phases 1-5)
- [ ] **Milestone 1:** Quick Wins Complete (Week 1) - 3-5x performance
- [ ] **Milestone 2:** Indexing Complete (Week 2) - 10-20x holder queries
- [ ] **Milestone 3:** Advanced Features Complete (Week 3) - Production ready

---

## Phase 1: Quick Wins (Week 1) - 6 tasks, 32 hours

**Goal:** Immediate performance improvements with minimal changes

### 1.1 Hot Data Caching (8h)

**Priority:** HIGH  
**Complexity:** LOW  
**Impact:** 3-5x query performance

**Tasks:**
- [ ] 1.1.1 Add LRU cache to PebbleService (4h)
  - Import `github.com/hashicorp/golang-lru`
  - Add 128MB LRU cache to PebbleService
  - Wrap Get() with cache check
  - Invalidate on Put/Delete
  
- [ ] 1.1.2 Add Redis L2 cache (4h)
  - Create `services/cache_layer.go`
  - Implement multi-tier cache (L1: LRU, L2: Redis)
  - Add cache metrics (hits, misses, evictions)
  - Configure TTL per data type

**Acceptance Criteria:**
- Cache hit rate >60% for repeated queries
- L1 hit latency <0.1ms
- L2 hit latency <1ms
- Tests: cache hit/miss, eviction, invalidation

---

### 1.2 Batch Write Optimization (6h)

**Priority:** HIGH  
**Complexity:** LOW  
**Impact:** 3x ingestion throughput

**Tasks:**
- [ ] 1.2.1 Create IndexBatcher (4h)
  - Create `node_services/index_batcher.go`
  - Buffer updates in channel (capacity: 10000)
  - Flush every 100ms or when batch reaches 1000
  - Use pebble.Batch for atomic writes
  
- [ ] 1.2.2 Integrate with IngestService (2h)
  - Replace immediate writes with batched writes
  - Update TypeIndexService to use batcher
  - Add metrics (batch size, flush frequency)

**Acceptance Criteria:**
- Ingestion throughput: 15k/sec → 50k/sec
- Batch size average: 500-1000 updates
- Flush latency <10ms
- Tests: batch accumulation, periodic flush, full batch flush

---

### 1.3 Compression (6h)

**Priority:** MEDIUM  
**Complexity:** LOW  
**Impact:** -60% storage, +100% cache efficiency

**Tasks:**
- [ ] 1.3.1 Add compression to PebbleService (4h)
  - Import `github.com/klauspost/compress/zstd`
  - Compress values before Put()
  - Decompress on Get()
  - Benchmark compression ratio and latency
  
- [ ] 1.3.2 Update cache to store compressed (2h)
  - Store compressed values in cache
  - Decompress only when returning to caller
  - Measure memory savings

**Acceptance Criteria:**
- Storage reduction: 60%
- Compression overhead: <0.5ms per object
- Cache capacity: 2x more objects
- Tests: compress/decompress, cache integration

---

### 1.4 Query Optimization (6h)

**Priority:** MEDIUM  
**Complexity:** MEDIUM  
**Impact:** 2x query performance

**Tasks:**
- [ ] 1.4.1 Add query result streaming (3h)
  - Update BackendService to stream results
  - Avoid buffering large result sets
  - Use gRPC streaming for multi-object queries
  
- [ ] 1.4.2 Optimize PebbleDB iterators (3h)
  - Use prefix bloom filters
  - Set appropriate bounds for range scans
  - Reuse iterators where possible

**Acceptance Criteria:**
- Memory usage constant (no buffering)
- First result latency <5ms
- Iterator reuse: 50% of queries
- Tests: streaming, iterator bounds, memory usage

---

### 1.5 Monitoring & Metrics (4h)

**Priority:** MEDIUM  
**Complexity:** LOW  
**Impact:** Observability

**Tasks:**
- [ ] 1.5.1 Add cache metrics (2h)
  - Prometheus metrics for L1/L2 cache
  - Hit rate, miss rate, eviction rate
  - Latency histograms
  
- [ ] 1.5.2 Add ingestion metrics (2h)
  - Batch size histogram
  - Flush frequency
  - Compression ratio
  - Index update latency

**Acceptance Criteria:**
- Grafana dashboard showing all metrics
- Alerts for cache hit rate <50%
- Alerts for ingestion lag >1s

---

### 1.6 Documentation (2h)

**Priority:** LOW  
**Complexity:** LOW

**Tasks:**
- [ ] 1.6.1 Update performance docs (1h)
  - Document cache configuration
  - Document batch tuning parameters
  
- [ ] 1.6.2 Update deployment guide (1h)
  - Add Redis setup instructions
  - Add monitoring setup

---

## Phase 2: Holder Indexing (Week 2) - 9 tasks, 48 hours

**Goal:** Implement specialized indexes for holder queries

### 2.1 Holder Balance Index (12h)

**Priority:** HIGH  
**Complexity:** HIGH  
**Impact:** 20x holder query performance

**Tasks:**
- [ ] 2.1.1 Create HolderIndexService (6h)
  - Create `node_services/holder_index.go`
  - Implement holder balance aggregation
  - Store: `holder:{coin_type}:{owner}` → HolderBalance
  - Integrate with IngestService
  
- [ ] 2.1.2 Implement UpdateHolderBalance (4h)
  - Extract balance from Coin contents
  - Aggregate multiple Coin objects per owner
  - Update on object create/modify/delete
  - Handle owner transfers
  
- [ ] 2.1.3 Write tests (2h)
  - Test aggregation logic
  - Test concurrent updates
  - Test owner transfers

**Acceptance Criteria:**
- Holder balance query: <1ms
- Aggregation accuracy: 100%
- Tests: 20+ covering all cases
- Benchmark: 10k updates/sec

---

### 2.2 Top Holders Index (10h)

**Priority:** HIGH  
**Complexity:** HIGH  
**Impact:** 50x top holder query performance

**Tasks:**
- [ ] 2.2.1 Implement sorted index (5h)
  - Key format: `top:{coin_type}:{balance_padded}:{owner}`
  - Zero-pad balance to 20 digits for sorting
  - Update on balance changes
  - Handle balance decreases (delete old key)
  
- [ ] 2.2.2 Implement GetTopHolders (3h)
  - Reverse iteration for top-N
  - Stream results via gRPC
  - Support pagination with cursor
  
- [ ] 2.2.3 Write tests (2h)
  - Test sorting correctness
  - Test pagination
  - Test concurrent updates

**Acceptance Criteria:**
- Top 100 query: <10ms per shard
- Sorting: 100% accurate
- Pagination: cursor-based
- Tests: 15+ covering edge cases

---

### 2.3 Coin Stats Materialization (8h)

**Priority:** HIGH  
**Complexity:** MEDIUM  
**Impact:** 200x stats query performance

**Tasks:**
- [ ] 2.3.1 Implement CoinTypeStats (4h)
  - Create stats structure
  - Store: `stats:coin:{coin_type}` → CoinTypeStats
  - Update incrementally on holder changes
  - Track unique holders, total supply, top10/100
  
- [ ] 2.3.2 Implement GetCoinStats (2h)
  - Single key lookup
  - Aggregate across shards in DealerService
  - Cache in Redis (TTL: 60s)
  
- [ ] 2.3.3 Write tests (2h)
  - Test incremental updates
  - Test cross-shard aggregation
  - Test cache behavior

**Acceptance Criteria:**
- Stats query: <1ms per shard
- Accuracy: 100% (incremental updates)
- Tests: 10+ covering updates
- Cache hit rate: >80%

---

### 2.4 Bloom Filter Integration (6h)

**Priority:** MEDIUM  
**Complexity:** MEDIUM  
**Impact:** 5x wallet query optimization

**Tasks:**
- [ ] 2.4.1 Add bloom filter to HolderIndexService (4h)
  - Import `github.com/bits-and-blooms/bloom`
  - Initialize 10M capacity, 1% false positive
  - Update on holder balance changes
  - Persist to disk on shutdown
  
- [ ] 2.4.2 Optimize DealerService routing (2h)
  - Check bloom filters before querying shards
  - Skip shards with negative results
  - Measure query reduction

**Acceptance Criteria:**
- False positive rate: <1%
- Memory usage: <10MB per shard
- Query reduction: 60-80%
- Tests: bloom filter accuracy

---

### 2.5 gRPC Protocol Updates (6h)

**Priority:** HIGH  
**Complexity:** MEDIUM

**Tasks:**
- [ ] 2.5.1 Update proto/shard.proto (2h)
  - Add GetHolderBalance RPC
  - Add GetTopHolders RPC (streaming)
  - Add GetCoinStats RPC
  - Add MayHaveCoins RPC
  
- [ ] 2.5.2 Generate Go code (1h)
  - Run protoc
  - Update imports
  
- [ ] 2.5.3 Implement shard gRPC handlers (3h)
  - Implement GetHolderBalance in grpc_server.go
  - Implement GetTopHolders (streaming)
  - Implement GetCoinStats
  - Implement MayHaveCoins

**Acceptance Criteria:**
- All RPCs working
- Streaming functional
- Error handling complete
- Tests: gRPC integration tests

---

### 2.6 DealerService Aggregation (6h)

**Priority:** HIGH  
**Complexity:** HIGH

**Tasks:**
- [ ] 2.6.1 Implement holder balance aggregation (2h)
  - Query all shards (bloom filter optimized)
  - Aggregate balances across shards
  - Cache result in Redis
  
- [ ] 2.6.2 Implement top holders merge-sort (3h)
  - Query all shards in parallel
  - Merge-sort streams
  - Early termination when top N found
  
- [ ] 2.6.3 Implement stats aggregation (1h)
  - Sum unique holders (deduplicate)
  - Sum total supply
  - Aggregate top10/100 percentages

**Acceptance Criteria:**
- Aggregation accuracy: 100%
- Latency: <20ms for top 100
- Tests: multi-shard aggregation

---

## Phase 3: Advanced Features (Week 3) - 7 tasks, 40 hours

**Goal:** Production-ready features and optimizations

### 3.1 HTTP API Endpoints (8h)

**Priority:** HIGH  
**Complexity:** MEDIUM

**Tasks:**
- [ ] 3.1.1 Create holder_http.go (4h)
  - POST /sui/getHolderBalance
  - POST /sui/getTopHolders
  - POST /sui/getCoinStats
  - GET /stream/sui_getTopHolders (NDJSON)
  
- [ ] 3.1.2 Add request validation (2h)
  - Validate coin types
  - Validate owner addresses
  - Validate limits (max 1000)
  
- [ ] 3.1.3 Write integration tests (2h)
  - Test all endpoints
  - Test error cases
  - Test streaming

**Acceptance Criteria:**
- All endpoints functional
- Validation complete
- Tests: 20+ integration tests

---

### 3.2 Early Termination Optimization (6h)

**Priority:** MEDIUM  
**Complexity:** HIGH

**Tasks:**
- [ ] 3.2.1 Implement merge-sort with early stop (4h)
  - Use min-heap for K-way merge
  - Stop when top N found
  - Measure speedup
  
- [ ] 3.2.2 Write benchmarks (2h)
  - Compare with full scan
  - Measure latency improvement

**Acceptance Criteria:**
- Speedup: 30-50% for top 100
- Correctness: 100%
- Benchmarks: show improvement

---

### 3.3 Historical Snapshots (8h)

**Priority:** LOW  
**Complexity:** HIGH

**Tasks:**
- [ ] 3.3.1 Design snapshot schema (2h)
  - Key: `snapshot:{coin_type}:{checkpoint}:{owner}`
  - Store daily snapshots
  - Retention: 30 days
  
- [ ] 3.3.2 Implement snapshot creation (4h)
  - Trigger on checkpoint boundaries
  - Copy current holder balances
  - Compress old snapshots
  
- [ ] 3.3.3 Implement snapshot queries (2h)
  - Query historical holder data
  - Compare snapshots (growth tracking)

**Acceptance Criteria:**
- Snapshots created daily
- Storage overhead: <50%
- Query latency: <50ms

---

### 3.4 WebSocket Streaming (8h)

**Priority:** LOW  
**Complexity:** HIGH

**Tasks:**
- [ ] 3.4.1 Create WebSocket service (4h)
  - Implement holder change subscriptions
  - Filter by coin type and min balance
  - Handle client disconnections
  
- [ ] 3.4.2 Integrate with IngestService (2h)
  - Publish holder changes to subscribers
  - Throttle updates (max 10/sec per client)
  
- [ ] 3.4.3 Write tests (2h)
  - Test subscriptions
  - Test filtering
  - Test disconnection handling

**Acceptance Criteria:**
- Real-time updates (<500ms)
- Support 1000+ concurrent clients
- Tests: WebSocket integration

---

### 3.5 Performance Testing (6h)

**Priority:** HIGH  
**Complexity:** MEDIUM

**Tasks:**
- [ ] 3.5.1 Load testing (3h)
  - Test 10k concurrent queries
  - Measure latency under load
  - Identify bottlenecks
  
- [ ] 3.5.2 Stress testing (2h)
  - Test 100k objects/sec ingestion
  - Test memory usage under load
  - Test recovery from failures
  
- [ ] 3.5.3 Document results (1h)
  - Create performance report
  - Update BENCHMARK_SUMMARY.md

**Acceptance Criteria:**
- All targets met (see requirements)
- No memory leaks
- Graceful degradation under overload

---

### 3.6 Documentation (2h)

**Priority:** MEDIUM  
**Complexity:** LOW

**Tasks:**
- [ ] 3.6.1 Update API documentation (1h)
  - Document new endpoints
  - Add examples
  - Add error codes
  
- [ ] 3.6.2 Update architecture docs (1h)
  - Update SUI_ARCHITECTURE_V3.md
  - Add holder indexing diagrams
  - Update performance metrics

---

### 3.7 Production Deployment (2h)

**Priority:** HIGH  
**Complexity:** LOW

**Tasks:**
- [ ] 3.7.1 Update deployment scripts (1h)
  - Add Redis to docker-compose
  - Update environment variables
  - Update health checks
  
- [ ] 3.7.2 Create migration guide (1h)
  - Document upgrade process
  - Document rollback procedure
  - Document monitoring setup

---

## Task Dependencies

```mermaid
graph TD
    P1[Phase 1: Quick Wins] --> P2[Phase 2: Indexing]
    P2 --> P3[Phase 3: Advanced]
    
    subgraph Phase 1
        Cache[1.1 Caching] --> Batch[1.2 Batching]
        Batch --> Compress[1.3 Compression]
        Compress --> Query[1.4 Query Opt]
        Query --> Monitor[1.5 Monitoring]
    end
    
    subgraph Phase 2
        Holder[2.1 Holder Index] --> Top[2.2 Top Holders]
        Holder --> Stats[2.3 Coin Stats]
        Top --> Bloom[2.4 Bloom Filter]
        Stats --> Bloom
        Bloom --> Proto[2.5 gRPC Proto]
        Proto --> Dealer[2.6 Dealer Agg]
    end
    
    subgraph Phase 3
        HTTP[3.1 HTTP API] --> Early[3.2 Early Term]
        HTTP --> Snapshot[3.3 Snapshots]
        HTTP --> WS[3.4 WebSocket]
        Early --> Perf[3.5 Performance]
        Snapshot --> Perf
        WS --> Perf
        Perf --> Docs[3.6 Docs]
        Docs --> Deploy[3.7 Deploy]
    end
    
    style Holder fill:#4caf50
    style Top fill:#4caf50
    style Stats fill:#4caf50
    style Cache fill:#ffeb3b
    style Batch fill:#ffeb3b
```

---

## Timeline & Estimates

| Phase | Tasks | Hours | Days | Status |
|-------|-------|-------|------|--------|
| **Phase 1: Quick Wins** | 6 | 32h | 4-5 days | ⬜ Not Started |
| **Phase 2: Indexing** | 9 | 48h | 6-7 days | ⬜ Not Started |
| **Phase 3: Advanced** | 7 | 40h | 5-6 days | ⬜ Not Started |
| **TOTAL** | **22** | **120h** | **15-18 days** | **0% (0/22)** |

**Buffer:** +20% (24h) for unknowns = **144h total (18-22 days)**

---

## Risks & Mitigation

### Technical Risks

| Risk | Probability | Impact | Mitigation |
|------|-------------|--------|------------|
| **Index corruption** | Medium | High | Atomic batch writes, checksums, backups |
| **Cache inconsistency** | Medium | Medium | TTL-based invalidation, version tags |
| **Bloom filter false positives** | Low | Low | Tune to 1%, acceptable trade-off |
| **Memory exhaustion** | Medium | High | LRU eviction, memory limits, monitoring |
| **Query timeout** | Low | Medium | Streaming, pagination, early termination |

### Mitigation Strategies

1. **Index Corruption**
   - Use pebble.Batch for atomic writes
   - Add checksums to stored values
   - Daily backups with retention
   - Rebuild index from objects if corrupted

2. **Cache Inconsistency**
   - Short TTL (60s) for aggregated data
   - Invalidate on updates
   - Version tags for cache entries
   - Accept eventual consistency

3. **Memory Issues**
   - Set LRU cache size limits (128MB)
   - Monitor memory usage (Prometheus)
   - Graceful degradation (disable cache if OOM)
   - Kubernetes resource limits

---

## Resources Needed

### Team

- 1 Backend Engineer (full-time, 3 weeks)
- 1 DevOps Engineer (part-time, 1 week for deployment)

### Infrastructure

- Redis instance (1GB memory)
- Additional disk space (+20% for indexes)
- Monitoring (Prometheus + Grafana)

### Tools & Libraries

```go
// New dependencies
github.com/hashicorp/golang-lru        // LRU cache
github.com/go-redis/redis/v8           // Redis client
github.com/klauspost/compress/zstd     // Compression
github.com/bits-and-blooms/bloom/v3    // Bloom filters
```

---

## Success Metrics

### Performance Targets (from requirements)

- [x] Ingestion latency: 100-500ms (already met)
- [ ] Query latency (cached): <1ms
- [ ] Query latency (disk): <5ms
- [ ] Top holders query: <20ms
- [ ] Holder stats query: <1ms
- [ ] Query throughput: 5-10k/sec
- [ ] Ingestion throughput: 50k/sec
- [ ] Cache hit rate: 60-90%

### Completion Criteria

- [ ] All 22 tasks complete
- [ ] All tests passing (>80% coverage)
- [ ] All performance targets met
- [ ] Documentation updated
- [ ] Production deployment successful
- [ ] Monitoring configured
- [ ] Zero data loss during migration

---

## Related Documents

- [Requirements: Token Holder Queries](../requirements/token-holder-queries.md)
- [Design: Token Holder Indexing](../design/token-holder-indexing.md)
- [Task Checklist](../../../TASK_CHECKLIST.md) - Main project tasks
- [Architecture V3](../../../SUI_ARCHITECTURE_V3.md) - System architecture

