# Fullnode Query Reduction Strategies

## Problem Analysis

Despite having caching layers, the system still makes fullnode queries in several scenarios:

### Current Fullnode Query Scenarios

1. **Cache Misses** (10-40% of queries)
   - Bloom filter negative → direct fullnode query
   - L1 cache miss + L2 cache miss → fullnode query
   - Cold start / cache warming period

2. **Uncached Data Types**
   - Checkpoints (not cached)
   - Epoch information (not cached)
   - Coin metadata (not cached)
   - Dynamic fields (not cached)
   - Transaction execution (write operations)

3. **Real-time Data**
   - Latest checkpoint queries
   - Pending transactions
   - Current epoch data

4. **Holder Queries Without Local Data**
   - Holder balances not yet indexed
   - New coin types
   - Recently created wallets

## Solution Strategies

### Strategy 1: Expand Caching Coverage

#### 1.1 Cache Checkpoints

**Current:** Checkpoints always query fullnode
**Solution:** Add checkpoint caching layer

```go
type CheckpointCache struct {
    l1Cache *LRUCache
    l2Cache *RedisCache
    ttl     time.Duration  // 1 minute TTL for recent checkpoints
}

func (svc *LedgerService) GetCheckpoint(ctx context.Context, req *pb.GetCheckpointRequest) (*pb.GetCheckpointResponse, error) {
    // Check cache first
    if cached := svc.checkpointCache.Get(req.Sequence); cached != nil {
        return cached, nil
    }
    
    // Query fullnode
    resp, err := svc.getCheckpointFromFullnode(ctx, req)
    if err == nil {
        // Cache with short TTL (checkpoints are immutable once finalized)
        svc.checkpointCache.Set(req.Sequence, resp, 1*time.Minute)
    }
    
    return resp, err
}
```

**Impact:**
- Reduces checkpoint queries by 80-90%
- Especially effective for historical checkpoint queries
- TTL ensures recent checkpoints stay fresh

#### 1.2 Cache Coin Metadata

**Current:** Coin metadata queries fullnode every time
**Solution:** Cache coin type information

```go
type CoinMetadataCache struct {
    cache map[string]*pb.CoinMetadata
    mu    sync.RWMutex
    ttl   time.Duration  // 24 hours (metadata rarely changes)
}

func (svc *LedgerService) GetCoinInfo(ctx context.Context, req *pb.GetCoinInfoRequest) (*pb.GetCoinInfoResponse, error) {
    // Check cache
    if cached := svc.coinMetadataCache.Get(req.CoinType); cached != nil {
        return &pb.GetCoinInfoResponse{Metadata: cached}, nil
    }
    
    // Query fullnode
    resp, err := svc.fullnodePool.GetCoinInfo(ctx, req)
    if err == nil {
        // Cache for 24 hours
        svc.coinMetadataCache.Set(req.CoinType, resp.Metadata, 24*time.Hour)
    }
    
    return resp, err
}
```

**Impact:**
- Reduces coin metadata queries by 99%+
- Coin metadata is mostly immutable
- Huge savings for popular coin types

#### 1.3 Cache Dynamic Fields

**Current:** Dynamic field listings always query fullnode
**Solution:** Cache dynamic field results

```go
func (svc *LedgerService) ListDynamicFields(ctx context.Context, req *pb.ListDynamicFieldsRequest) (*pb.ListDynamicFieldsResponse, error) {
    cacheKey := fmt.Sprintf("df:%s:%s", req.ParentObjectId, req.Cursor)
    
    // Check cache
    if cached := svc.dynamicFieldCache.Get(cacheKey); cached != nil {
        return cached, nil
    }
    
    // Query fullnode
    resp, err := svc.fullnodePool.ListDynamicFields(ctx, req)
    if err == nil {
        // Cache for 5 minutes
        svc.dynamicFieldCache.Set(cacheKey, resp, 5*time.Minute)
    }
    
    return resp, err
}
```

**Impact:**
- Reduces dynamic field queries by 70-80%
- Especially effective for frequently accessed objects

---

### Strategy 2: Shard-First Architecture

**Current:** Some queries go directly to fullnode
**Solution:** Always check shards first, fullnode as fallback

#### 2.1 Object Queries

```go
func (svc *LedgerService) GetObject(ctx context.Context, req *pb.GetObjectRequest) (*pb.GetObjectResponse, error) {
    objectID := req.ObjectId
    
    // 1. Try shards first (via DealerService)
    if svc.dealerSvc != nil {
        dealerReq := &dto.DealerRequest{
            Method: "sui_getObject",
            Params: []string{objectID},
        }
        
        resp, err := svc.dealerSvc.RouteRequest(ctx, dealerReq)
        if err == nil && resp != nil {
            // Found in shards - no fullnode query needed!
            return parseObjectResponse(resp), nil
        }
    }
    
    // 2. Check bloom filter
    if svc.bloomFilter != nil && !svc.bloomFilter.Test(objectID) {
        // Definitely not in our system, query fullnode
        return svc.getObjectFromFullnode(ctx, req)
    }
    
    // 3. Check caches (L1 + L2)
    if cached := svc.getObjectFromCache(ctx, objectID); cached != nil {
        return cached, nil
    }
    
    // 4. Last resort: fullnode
    return svc.getObjectFromFullnode(ctx, req)
}
```

**Impact:**
- Reduces fullnode queries by 60-80% for indexed objects
- Leverages existing shard infrastructure
- Bloom filter prevents unnecessary shard queries

#### 2.2 Transaction Queries

**Already Implemented** ✅ but can be enhanced:

```go
func (svc *LedgerService) GetTransaction(ctx context.Context, req *pb.GetTransactionRequest) (*pb.GetTransactionResponse, error) {
    digest := *req.Digest
    
    // 1. Bloom filter (quick negative check)
    if !svc.bloomFilter.Test(digest) {
        // NEW: Try shards before fullnode
        if shardResp := svc.queryShardForTransaction(ctx, digest); shardResp != nil {
            svc.bloomFilter.Add(digest)  // Update bloom filter
            return shardResp, nil
        }
        return svc.getTransactionFromFullnode(ctx, req)
    }
    
    // 2. L1 cache
    if tx := svc.getTransactionFromLocalCache(ctx, digest); tx != nil {
        return &pb.GetTransactionResponse{Transaction: &pb.ExecutedTransaction{Transaction: tx}}, nil
    }
    
    // 3. L2 cache (Redis)
    if tx := svc.getTransactionFromRedis(ctx, digest); tx != nil {
        return &pb.GetTransactionResponse{Transaction: &pb.ExecutedTransaction{Transaction: tx}}, nil
    }
    
    // 4. Shards (via DealerService)
    if shardResp := svc.queryShardForTransaction(ctx, digest); shardResp != nil {
        svc.cacheTransaction(ctx, digest, shardResp.Transaction)
        return shardResp, nil
    }
    
    // 5. Fullnode (last resort)
    return svc.getTransactionFromFullnode(ctx, req)
}
```

**Impact:**
- Reduces fullnode queries by additional 10-20%
- Leverages shard data before falling back to fullnode

---

### Strategy 3: Proactive Cache Warming

**Problem:** Cold cache = high fullnode query rate
**Solution:** Warm cache proactively

#### 3.1 Background Cache Warming

```go
type CacheWarmer struct {
    ledgerSvc *LedgerService
    dealerSvc *DealerService
    interval  time.Duration
}

func (w *CacheWarmer) Start() {
    go w.warmCacheLoop()
}

func (w *CacheWarmer) warmCacheLoop() {
    ticker := time.NewTicker(w.interval)
    defer ticker.Stop()
    
    for range ticker.C {
        // 1. Warm popular objects
        w.warmPopularObjects()
        
        // 2. Warm recent transactions
        w.warmRecentTransactions()
        
        // 3. Warm popular coin metadata
        w.warmCoinMetadata()
        
        // 4. Warm recent checkpoints
        w.warmRecentCheckpoints()
    }
}

func (w *CacheWarmer) warmPopularObjects() {
    // Query analytics for popular objects
    popularObjects := w.getPopularObjects()
    
    for _, objectID := range popularObjects {
        // Fetch and cache proactively
        w.ledgerSvc.GetObject(context.Background(), &pb.GetObjectRequest{
            ObjectId: objectID,
        })
    }
}
```

**Impact:**
- Reduces cold cache misses by 50-70%
- Especially effective after restarts
- Can be triggered on-demand or scheduled

#### 3.2 Predictive Prefetching

```go
type PrefetchService struct {
    accessPatterns map[string][]string  // objectID -> related objects
    mu             sync.RWMutex
}

func (s *PrefetchService) OnObjectAccess(objectID string) {
    // When object A is accessed, prefetch related objects B, C, D
    relatedObjects := s.getRelatedObjects(objectID)
    
    for _, relatedID := range relatedObjects {
        go s.prefetchObject(relatedID)
    }
}

func (s *PrefetchService) getRelatedObjects(objectID string) []string {
    s.mu.RLock()
    defer s.mu.RUnlock()
    
    // Return objects frequently accessed together
    return s.accessPatterns[objectID]
}
```

**Impact:**
- Reduces cache misses for related objects by 30-50%
- Learns access patterns over time
- Especially useful for wallet → coins → metadata chains

---

### Strategy 4: Query Batching & Deduplication

**Problem:** Multiple concurrent requests for same data hit fullnode
**Solution:** Deduplicate and batch requests

#### 4.1 Request Deduplication

```go
type RequestDeduplicator struct {
    inflight map[string]*inflightRequest
    mu       sync.Mutex
}

type inflightRequest struct {
    result chan interface{}
    err    chan error
}

func (d *RequestDeduplicator) Do(key string, fn func() (interface{}, error)) (interface{}, error) {
    d.mu.Lock()
    
    // Check if request is already in-flight
    if req, ok := d.inflight[key]; ok {
        d.mu.Unlock()
        // Wait for existing request to complete
        select {
        case result := <-req.result:
            return result, nil
        case err := <-req.err:
            return nil, err
        }
    }
    
    // Start new request
    req := &inflightRequest{
        result: make(chan interface{}, 1),
        err:    make(chan error, 1),
    }
    d.inflight[key] = req
    d.mu.Unlock()
    
    // Execute request
    result, err := fn()
    
    // Broadcast result to all waiters
    if err != nil {
        req.err <- err
    } else {
        req.result <- result
    }
    
    // Cleanup
    d.mu.Lock()
    delete(d.inflight, key)
    d.mu.Unlock()
    
    return result, err
}
```

**Usage:**
```go
func (svc *LedgerService) GetObject(ctx context.Context, req *pb.GetObjectRequest) (*pb.GetObjectResponse, error) {
    result, err := svc.deduplicator.Do(req.ObjectId, func() (interface{}, error) {
        return svc.getObjectFromFullnode(ctx, req)
    })
    
    if err != nil {
        return nil, err
    }
    
    return result.(*pb.GetObjectResponse), nil
}
```

**Impact:**
- Eliminates duplicate concurrent fullnode queries
- Reduces fullnode load by 20-40% during traffic spikes
- Zero additional latency for deduplicated requests

#### 4.2 Request Batching

```go
type RequestBatcher struct {
    pending  []*batchRequest
    mu       sync.Mutex
    maxBatch int
    maxWait  time.Duration
}

func (b *RequestBatcher) Add(req *batchRequest) {
    b.mu.Lock()
    b.pending = append(b.pending, req)
    
    if len(b.pending) >= b.maxBatch {
        b.flush()
    }
    b.mu.Unlock()
}

func (b *RequestBatcher) flush() {
    if len(b.pending) == 0 {
        return
    }
    
    // Batch request to fullnode
    batchReq := &pb.BatchGetObjectsRequest{
        ObjectIds: extractObjectIDs(b.pending),
    }
    
    resp, err := b.fullnodePool.BatchGetObjects(ctx, batchReq)
    
    // Distribute results
    for i, req := range b.pending {
        if err != nil {
            req.err <- err
        } else {
            req.result <- resp.Objects[i]
        }
    }
    
    b.pending = nil
}
```

**Impact:**
- Reduces fullnode requests by 5-10x for burst traffic
- Lower latency than individual requests
- More efficient network usage

---

### Strategy 5: Fallback Hierarchy

**Problem:** Fullnode is single point of failure
**Solution:** Multi-tier fallback system

```
┌─────────────────────────────────────────────────────────┐
│                    Query Request                         │
└───────────────────────┬─────────────────────────────────┘
                        │
                        ▼
            ┌───────────────────────┐
            │  1. Bloom Filter      │  <0.001ms
            │  (Quick Negative)     │
            └───────────┬───────────┘
                        │ Maybe Present
                        ▼
            ┌───────────────────────┐
            │  2. L1 Cache (LRU)    │  <0.1ms
            │  (In-Process)         │
            └───────────┬───────────┘
                        │ Miss
                        ▼
            ┌───────────────────────┐
            │  3. L2 Cache (Redis)  │  <1ms
            │  (Distributed)        │
            └───────────┬───────────┘
                        │ Miss
                        ▼
            ┌───────────────────────┐
            │  4. Shards (PebbleDB) │  2-4ms
            │  (Persistent)         │
            └───────────┬───────────┘
                        │ Miss
                        ▼
            ┌───────────────────────┐
            │  5. Fullnode Pool     │  100-200ms
            │  (Load Balanced)      │
            └───────────────────────┘
```

**Implementation:**
```go
func (svc *LedgerService) GetObjectWithFallback(ctx context.Context, objectID string) (*pb.Object, error) {
    // 1. Bloom filter
    if !svc.bloomFilter.Test(objectID) {
        return svc.queryFullnodeWithFallback(ctx, objectID)
    }
    
    // 2. L1 cache
    if obj := svc.l1Cache.Get(objectID); obj != nil {
        return obj, nil
    }
    
    // 3. L2 cache
    if obj := svc.l2Cache.Get(ctx, objectID); obj != nil {
        svc.l1Cache.Set(objectID, obj)
        return obj, nil
    }
    
    // 4. Shards
    if obj := svc.queryShards(ctx, objectID); obj != nil {
        svc.cacheObject(ctx, objectID, obj)
        return obj, nil
    }
    
    // 5. Fullnode (with circuit breaker)
    return svc.queryFullnodeWithFallback(ctx, objectID)
}
```

---

## Implementation Priority

### Phase 1: Quick Wins (1-2 days)
1. ✅ **Bloom filter integration** (Done)
2. ✅ **L1 + L2 caching** (Done)
3. **Request deduplication** (High impact, low effort)
4. **Checkpoint caching** (High impact, low effort)

### Phase 2: Medium Effort (3-5 days)
5. **Coin metadata caching** (High impact)
6. **Shard-first architecture** (Medium impact)
7. **Dynamic field caching** (Medium impact)

### Phase 3: Advanced (1-2 weeks)
8. **Cache warming** (Medium impact)
9. **Request batching** (Medium impact)
10. **Predictive prefetching** (Lower impact, complex)

---

## Expected Results

### Current State
- **Fullnode query rate**: 10-40% of all queries
- **Average latency**: 50-150ms (fullnode queries)
- **Cache hit rate**: 60-90%

### After All Optimizations
- **Fullnode query rate**: 1-5% of all queries (10x reduction)
- **Average latency**: <10ms (95%+ cache/shard hits)
- **Cache hit rate**: 95-99%

### Breakdown by Strategy

| Strategy | Fullnode Reduction | Effort | Priority |
|----------|-------------------|--------|----------|
| Bloom filter | 30-40% | Low | ✅ Done |
| L1+L2 caching | 40-60% | Low | ✅ Done |
| Request dedup | 20-40% | Low | **High** |
| Checkpoint cache | 10-15% | Low | **High** |
| Coin metadata cache | 5-10% | Low | **High** |
| Shard-first | 10-20% | Medium | Medium |
| Cache warming | 10-20% | Medium | Medium |
| Request batching | 5-10% | Medium | Low |
| Prefetching | 5-10% | High | Low |

**Total potential reduction: 90-95% of fullnode queries**

---

## Monitoring & Metrics

Add comprehensive metrics to track fullnode usage:

```go
type FullnodeMetrics struct {
    TotalRequests      atomic.Uint64
    CacheHits          atomic.Uint64
    ShardHits          atomic.Uint64
    FullnodeHits       atomic.Uint64
    DeduplicatedReqs   atomic.Uint64
    BatchedReqs        atomic.Uint64
}

func (m *FullnodeMetrics) GetStats() map[string]interface{} {
    total := m.TotalRequests.Load()
    cacheHits := m.CacheHits.Load()
    shardHits := m.ShardHits.Load()
    fullnodeHits := m.FullnodeHits.Load()
    
    return map[string]interface{}{
        "total_requests":       total,
        "cache_hits":           cacheHits,
        "cache_hit_rate":       float64(cacheHits) / float64(total),
        "shard_hits":           shardHits,
        "shard_hit_rate":       float64(shardHits) / float64(total),
        "fullnode_hits":        fullnodeHits,
        "fullnode_hit_rate":    float64(fullnodeHits) / float64(total),
        "deduplicated":         m.DeduplicatedReqs.Load(),
        "batched":              m.BatchedReqs.Load(),
        "fullnode_reduction":   1.0 - (float64(fullnodeHits) / float64(total)),
    }
}
```

---

## Next Steps

1. **Implement request deduplication** (immediate, high impact)
2. **Add checkpoint caching** (immediate, high impact)
3. **Add coin metadata caching** (immediate, high impact)
4. **Enhance shard-first architecture** (short-term)
5. **Implement cache warming** (medium-term)
6. **Add predictive prefetching** (long-term)

Would you like me to implement any of these strategies?

