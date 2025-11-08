# Token Holder Query System - Executive Summary

**High-performance token holder indexing for Sui blockchain**

---

## Problem

Current Sui RPC nodes cannot efficiently answer:
- "What tokens does this wallet hold?" → Requires full scan
- "Who are the largest holders of this token?" → No indexing
- "How many unique holders?" → Expensive aggregation

**Impact:** 10-60 seconds per query, rate limits, no analytics APIs

---

## Solution

Specialized indexing system with:
1. **Materialized aggregates** - Pre-computed holder balances
2. **Sorted indexes** - Pre-sorted top holders
3. **Multi-tier caching** - 60-90% cache hit rate
4. **Bloom filters** - Skip unnecessary shard queries

---

## Performance Improvements

| Query Type | Before | After | Improvement |
|------------|--------|-------|-------------|
| **Wallet tokens** | 50-200ms | **<1ms** | **50-200x** |
| **Top 100 holders** | 500-2000ms | **5-20ms** | **100-400x** |
| **Holder count** | 200-1000ms | **<1ms** | **200-1000x** |
| **Ingestion** | 15k/sec | **50k/sec** | **3x** |

---

## Architecture

```
Client → RPC Server → DealerService → Shards (gRPC)
                                         ↓
                                   Holder Indexes
                                         ↓
                                   Multi-Tier Cache
                                         ↓
                                   PebbleDB
```

### Key Indexes

1. **Holder Balance** - Aggregated balance per owner
   - Key: `holder:{coin_type}:{owner}`
   - Value: `{TotalBalance, NumCoins, LastUpdated}`
   - Query time: <1ms

2. **Top Holders** - Pre-sorted by balance
   - Key: `top:{coin_type}:{balance_padded}:{owner}`
   - Reverse iteration for top-N
   - Query time: <20ms for top 100

3. **Coin Stats** - Materialized statistics
   - Key: `stats:coin:{coin_type}`
   - Value: `{UniqueHolders, TotalSupply, Distribution}`
   - Query time: <1ms

---

## Implementation Plan

### Phase 1: Quick Wins (Week 1) - 32h
- LRU cache (L1)
- Redis cache (L2)
- Batch writes
- Compression
- **Impact:** 3-5x performance

### Phase 2: Holder Indexing (Week 2) - 48h
- HolderIndexService
- Top holders sorted index
- Coin stats materialization
- Bloom filters
- gRPC protocol updates
- **Impact:** 10-20x holder queries

### Phase 3: Advanced Features (Week 3) - 40h
- HTTP API endpoints
- Early termination optimization
- Performance testing
- Documentation
- **Impact:** Production ready

**Total:** 22 tasks, 120 hours, 3 weeks

---

## Resource Requirements

### Infrastructure
- Redis instance (1GB memory) - $20/month
- Additional disk space (+20% for indexes) - $10/month
- **Total cost increase:** <$50/month

### Team
- 1 Backend Engineer (3 weeks full-time)
- 1 DevOps Engineer (1 week part-time)

### Dependencies
```go
github.com/hashicorp/golang-lru        // LRU cache
github.com/go-redis/redis/v8           // Redis client
github.com/klauspost/compress/zstd     // Compression
github.com/bits-and-blooms/bloom/v3    // Bloom filters
```

---

## Benefits

### For Users
- ✅ Instant wallet portfolio queries (<1ms)
- ✅ Real-time holder leaderboards (<20ms)
- ✅ Token analytics dashboards (<1ms)
- ✅ No rate limiting (self-hosted)

### For Developers
- ✅ Simple HTTP/gRPC APIs
- ✅ Streaming support for large results
- ✅ Pagination with cursors
- ✅ Comprehensive documentation

### For Business
- ✅ 10-50x faster queries
- ✅ 3x ingestion throughput
- ✅ <$50/month cost increase
- ✅ Competitive advantage

---

## Risks & Mitigation

| Risk | Probability | Impact | Mitigation |
|------|-------------|--------|------------|
| **Index corruption** | Medium | High | Atomic writes, backups, rebuild |
| **Cache inconsistency** | Medium | Medium | TTL, version tags |
| **Memory exhaustion** | Medium | High | LRU limits, monitoring |
| **Query timeout** | Low | Medium | Streaming, pagination |

---

## Success Metrics

### Performance Targets
- [x] Ingestion latency: 100-500ms ✅
- [ ] Query latency (cached): <1ms
- [ ] Query latency (disk): <5ms
- [ ] Top holders query: <20ms
- [ ] Holder stats query: <1ms
- [ ] Query throughput: 5-10k/sec
- [ ] Cache hit rate: 60-90%

### Business Metrics
- [ ] User satisfaction: >90%
- [ ] Query success rate: >99.9%
- [ ] System uptime: >99.9%
- [ ] Cost per query: <$0.0001

---

## Timeline

```
Week 1: Quick Wins
├─ Day 1-2: Caching (L1 + L2)
├─ Day 3-4: Batch writes + compression
└─ Day 5: Monitoring

Week 2: Holder Indexing
├─ Day 1-2: HolderIndexService
├─ Day 3-4: Top holders + stats
└─ Day 5: gRPC protocol

Week 3: Advanced Features
├─ Day 1-2: HTTP APIs
├─ Day 3-4: Performance testing
└─ Day 5: Documentation + deployment
```

---

## Next Steps

1. **Review & Approve** - Stakeholder sign-off
2. **Phase 1 Start** - Quick wins (Week 1)
3. **Phase 2 Start** - Holder indexing (Week 2)
4. **Phase 3 Start** - Advanced features (Week 3)
5. **Production Deploy** - Gradual rollout

---

## Documentation

- [Requirements](docs/ai/requirements/token-holder-queries.md) - Detailed requirements
- [Design](docs/ai/design/token-holder-indexing.md) - Technical architecture
- [Planning](docs/ai/planning/token-holder-tasks.md) - Task breakdown
- [Performance Guide](TOKEN_HOLDER_PERFORMANCE.md) - Optimization strategies
- [Architecture V3](SUI_ARCHITECTURE_V3.md) - System architecture

---

## Conclusion

Token holder query system delivers:
- **10-50x performance improvement**
- **3 weeks implementation time**
- **<$50/month cost increase**
- **Competitive advantage** for Sui ecosystem

**Recommendation:** Proceed with implementation

---

**Prepared by:** AI Development Team  
**Date:** 2025-11-04  
**Version:** 1.0

