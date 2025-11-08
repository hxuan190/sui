---
phase: requirements
title: Token Holder Query System
description: Real-time indexed database for efficient Sui token holder queries
---

# Token Holder Query System - Requirements

## Problem Statement

**What problem are we solving?**

Current Sui RPC nodes require expensive operations to answer token holder questions:
- "What tokens does this wallet hold?" → Requires scanning all objects owned by address
- "Who are the largest holders of this token?" → Requires scanning entire blockchain
- "How many unique holders does this token have?" → Requires aggregating across all objects
- "What is the total supply distribution?" → No efficient way to compute

**Who is affected?**

- DeFi applications needing real-time holder analytics
- Token creators tracking distribution metrics
- Wallets displaying user portfolio balances
- Analytics platforms building holder dashboards
- DEX frontends showing liquidity provider rankings

**Current situation:**

Without specialized indexing:
- Full blockchain scan: 10-60 seconds per query
- Official RPC nodes: Rate limited, no aggregation APIs
- Custom solutions: Expensive, complex to maintain
- Data staleness: Minutes to hours behind chain state

---

## Goals & Objectives

### Primary Goals

1. **Instant Token Holder Lookups**
   - Query wallet holdings in <1ms (cached) or <5ms (disk)
   - Support batch queries (100+ wallets in <50ms)
   - Real-time updates (100-500ms ingestion latency)

2. **Top Holder Rankings**
   - Get top N holders by balance in <10ms
   - Support pagination for large holder lists
   - Aggregate multiple Coin objects per owner

3. **Holder Statistics**
   - Unique holder count in <1ms (materialized)
   - Total supply calculation
   - Distribution metrics (Gini coefficient, concentration)

4. **High Performance**
   - 5-10k queries/sec per RPC server
   - 50k+ objects/sec ingestion throughput
   - <500MB memory per shard node

### Secondary Goals

- Support filtering by balance range (e.g., holders with >1000 tokens)
- Historical holder snapshots (checkpoint-based)
- Holder change notifications (WebSocket streaming)
- Multi-token portfolio queries (all tokens for wallet)

### Non-Goals

- Transaction history (separate indexer)
- Token metadata (use official RPC)
- Price/market data (external service)
- Smart contract execution (not an RPC replacement)

---

## User Stories & Use Cases

### Use Case 1: Wallet Portfolio Display

**As a** wallet application developer  
**I want to** query all tokens owned by a user's address  
**So that** I can display their complete portfolio instantly

**Acceptance Criteria:**
- Query returns all Coin objects for given owner
- Results include token type, balance, and object IDs
- Response time <5ms for typical wallet (10-100 tokens)
- Supports pagination for large portfolios (1000+ tokens)

**Example Query:**
```json
POST /sui/getOwnedObjects
{
  "owner": "0x1234...abcd",
  "filter": {
    "StructType": "0x2::coin::Coin"
  },
  "options": {
    "showType": true,
    "showContent": true
  }
}
```

---

### Use Case 2: Token Holder Leaderboard

**As a** DeFi protocol frontend  
**I want to** display top 100 holders of my governance token  
**So that** users can see token distribution and whale activity

**Acceptance Criteria:**
- Query returns holders sorted by total balance (descending)
- Aggregates multiple Coin objects per owner
- Response time <20ms for top 100
- Updates within 500ms of on-chain changes

**Example Query:**
```json
POST /sui/getTopHolders
{
  "coinType": "0xABC::governance::GOV",
  "limit": 100,
  "options": {
    "showOwner": true,
    "showBalance": true
  }
}
```

---

### Use Case 3: Token Analytics Dashboard

**As a** token creator  
**I want to** track unique holder count and supply distribution  
**So that** I can monitor adoption and decentralization metrics

**Acceptance Criteria:**
- Query returns unique holder count, total supply, distribution stats
- Response time <1ms (materialized aggregates)
- Updates incrementally on each checkpoint
- Historical snapshots available (daily/weekly)

**Example Query:**
```json
POST /sui/getHolderStats
{
  "coinType": "0xABC::token::TOKEN",
  "includeDistribution": true
}
```

**Example Response:**
```json
{
  "coinType": "0xABC::token::TOKEN",
  "uniqueHolders": 15234,
  "totalCoins": 45678,
  "totalSupply": "1000000000000",
  "distribution": {
    "top10Percentage": 45.2,
    "top100Percentage": 78.5,
    "giniCoefficient": 0.65
  },
  "lastUpdated": 12345678
}
```

---

### Use Case 4: Real-Time Holder Monitoring

**As a** trading bot developer  
**I want to** receive notifications when large holders move tokens  
**So that** I can react to whale activity in real-time

**Acceptance Criteria:**
- WebSocket stream of holder balance changes
- Filter by minimum balance change (e.g., >10000 tokens)
- Latency <500ms from on-chain transaction
- Support multiple token subscriptions per connection

**Example WebSocket:**
```json
// Subscribe
{
  "method": "subscribe",
  "params": {
    "coinType": "0x2::sui::SUI",
    "minBalanceChange": "10000000000"
  }
}

// Event
{
  "event": "holderBalanceChanged",
  "data": {
    "owner": "0x5678...efgh",
    "coinType": "0x2::sui::SUI",
    "oldBalance": "50000000000",
    "newBalance": "40000000000",
    "change": "-10000000000",
    "checkpoint": 12345678
  }
}
```

---

## Success Criteria

### Performance Metrics

| Metric | Target | Measurement |
|--------|--------|-------------|
| **Query Latency (cached)** | <1ms | P50 response time |
| **Query Latency (disk)** | <5ms | P95 response time |
| **Top Holders Query** | <20ms | 100 holders, P95 |
| **Holder Stats Query** | <1ms | Materialized, P50 |
| **Ingestion Latency** | 100-500ms | Checkpoint to queryable |
| **Query Throughput** | 5-10k/sec | Per RPC server |
| **Ingestion Throughput** | 50k/sec | System-wide, 5 shards |

### Functional Requirements

- ✅ Query all tokens owned by address
- ✅ Query top N holders by balance
- ✅ Query unique holder count
- ✅ Aggregate multiple Coin objects per owner
- ✅ Support pagination (cursor-based)
- ✅ Filter by token type
- ✅ Real-time updates (<500ms lag)

### Data Accuracy

- 100% accuracy (no missed objects)
- Eventual consistency acceptable (500ms lag)
- Checkpoint-based consistency guarantees
- Automatic recovery from missed checkpoints

---

## Constraints & Assumptions

### Technical Constraints

1. **Storage**
   - PebbleDB LSM-tree (append-optimized)
   - Limited to 1TB per shard node
   - No distributed transactions

2. **Sharding**
   - Hex-prefix based (first 2 chars of ObjectID)
   - 256 logical partitions, 5 physical nodes
   - No cross-shard transactions

3. **Sui Blockchain**
   - Object-centric model (not account-based)
   - Multiple Coin objects per owner (fragmentation)
   - Owner can change (transfers)

### Business Constraints

- Must work with existing V3 architecture (gRPC + HTTP/2)
- No breaking changes to existing APIs
- Backward compatible with current clients
- Minimal infrastructure cost increase (<20%)

### Assumptions

1. **Data Distribution**
   - Uniform distribution across hex prefixes (BLAKE2b hash)
   - Most wallets have <100 token types
   - Top 1% holders own 40-60% of supply (typical)

2. **Query Patterns**
   - 80% queries are single-wallet lookups
   - 15% queries are top holder rankings
   - 5% queries are aggregation/stats
   - Read:Write ratio 1000:1

3. **Scale**
   - 10M+ unique holders per popular token
   - 100M+ total Coin objects in system
   - 1000+ new checkpoints per day
   - 10k+ objects per checkpoint

---

## Questions & Open Items

### Unresolved Questions

1. **Historical Data**
   - Q: Should we store historical holder snapshots?
   - Options: (a) Only current state, (b) Daily snapshots, (c) Checkpoint-based history
   - Decision: Start with current state, add snapshots in Phase 2

2. **Aggregation Granularity**
   - Q: Aggregate at ingestion time or query time?
   - Trade-off: Storage cost vs query latency
   - Decision: Aggregate at ingestion (materialized views)

3. **Cache Strategy**
   - Q: What data should be cached in Redis?
   - Options: (a) Hot wallets, (b) Top holders, (c) Stats only
   - Decision: Multi-tier (L1: hot wallets, L2: top holders, L3: stats)

### Items Requiring Stakeholder Input

- [ ] Maximum holder list size (pagination limit)
- [ ] Historical data retention policy
- [ ] WebSocket subscription limits per client
- [ ] Rate limiting for expensive queries (top 10k holders)

### Research Needed

- [ ] Bloom filter false positive rate optimization
- [ ] Compression ratio for Coin object storage
- [ ] Optimal batch size for index updates
- [ ] Redis vs in-memory cache trade-offs

---

## Dependencies

### External Dependencies

- Sui fullnode (StateSync broadcast)
- NATS JetStream (message queue)
- PebbleDB (storage engine)
- gRPC + HTTP/2 (communication)

### Internal Dependencies

- Phase 1-5 complete (foundation, storage, RPC, runtime)
- BCS decoder working (dto/bcs_decoder.go)
- Type indexing operational (node_services/pebble_index.go)
- Hex-prefix routing stable (routing/prefix_router.go)

---

## Related Documents

- [Architecture V3](../../../SUI_ARCHITECTURE_V3.md) - System architecture
- [BCS Encoding Reference](../../../BCS_ENCODING_REFERENCE.md) - Data format
- [Design: Token Holder Indexing](../design/token-holder-indexing.md) - Technical design
- [Planning: Token Holder Tasks](../planning/token-holder-tasks.md) - Implementation plan

