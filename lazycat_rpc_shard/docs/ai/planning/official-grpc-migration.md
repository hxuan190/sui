---
phase: planning
title: Official Sui gRPC Migration Plan
description: Migrate from custom JSON-RPC to official Sui gRPC v2 services
---

# Official Sui gRPC Migration Plan

## Current Status: In Progress - Phase 4.1 & 4.2 Partial Complete

**Date:** 2025-11-05  
**Phase:** 4 - Official gRPC Integration  
**Progress:** 25% (7/28 tasks complete + 1 new feature identified)

**Recent Accomplishments:**
- ✅ Proto integration complete (4.1.1-4.1.4)
- ✅ LedgerService partial (GetServiceInfo, GetObject, BatchGetObjects)
- ✅ Proto wrapper utilities with full conversion support
- ✅ Comprehensive validation and FieldMask handling

**Current Blocker:**
- ⚠️ Transaction methods (4.2.4-4.2.5) require transaction storage
- **Decision:** Implement hybrid transaction cache (see new Phase 4.2.x below)

---

## Context

### What Changed

The project initially planned custom JSON-RPC + gRPC APIs. However, Sui now provides **official gRPC v2 proto files** in `proto/sui/rpc/v2/`. 

**Decision:** Adopt official Sui gRPC services instead of custom implementation.

### Why This Matters

**Benefits:**
- ✅ Standard Sui API compatibility
- ✅ Automatic updates with Sui releases
- ✅ Better client library support
- ✅ Reduced maintenance burden
- ✅ Official documentation

**Trade-offs:**
- ❌ More complex than custom API
- ❌ Must support all official methods
- ❌ Less control over API design
- ❌ +112h implementation time

---

## Migration Strategy

### Approach: Big Bang Migration

**Rationale:** Clean break from JSON-RPC, avoid maintaining two APIs

**Timeline:** 4-6 weeks

**Phases:**
1. **Week 1-2:** Core services (Ledger, State)
2. **Week 3-4:** Additional services (Transaction, Subscription)
3. **Week 5-6:** Testing, documentation, deployment

---

## Official Sui gRPC Services

### From `proto/sui/rpc/v2/`

#### 1. LedgerService ⭐ HIGH PRIORITY

**Purpose:** Core object and transaction queries

**Methods:**
- `GetServiceInfo` - Chain info, epoch, checkpoint height
- `GetObject` - Single object query
- `BatchGetObjects` - Multi-object query (streaming)
- `GetTransaction` - Single transaction query
- `BatchGetTransactions` - Multi-transaction query
- `GetCheckpoint` - Checkpoint by sequence/digest
- `GetEpoch` - Epoch information

**Implementation Priority:** CRITICAL  
**Estimated Time:** 24h

---

#### 2. StateService ⭐ HIGH PRIORITY

**Purpose:** Account state queries (balances, owned objects)

**Methods:**
- `ListOwnedObjects` - Objects owned by address
- `GetBalance` - Coin balance for specific type
- `ListBalances` - All coin balances for address
- `GetCoinInfo` - Coin metadata, treasury, regulation
- `ListDynamicFields` - Dynamic fields by parent UID

**Implementation Priority:** CRITICAL  
**Estimated Time:** 20h

---

#### 3. TransactionExecutionService

**Purpose:** Transaction submission and simulation

**Methods:**
- `ExecuteTransaction` - Submit signed transaction
- `SimulateTransaction` - Dry-run transaction

**Implementation Priority:** HIGH  
**Estimated Time:** 12h

**Note:** Requires Sui fullnode connection for execution

---

#### 4. SubscriptionService

**Purpose:** Real-time checkpoint streaming

**Methods:**
- `SubscribeCheckpoints` - Stream checkpoints (server-side streaming)

**Implementation Priority:** HIGH  
**Estimated Time:** 8h

**Note:** Integrates with existing IngestService

---

#### 5. MovePackageService

**Purpose:** Move package introspection

**Methods:**
- `GetMovePackage` - Get package by ObjectID
- `GetNormalizedMovePackage` - Normalized package representation
- `GetNormalizedMoveModule` - Normalized module
- `GetNormalizedMoveFunction` - Function signature

**Implementation Priority:** MEDIUM  
**Estimated Time:** 6h

---

#### 6. NameService

**Purpose:** SuiNS name resolution

**Methods:**
- `ResolveName` - SuiNS name → address
- `ReverseResolveName` - Address → SuiNS name

**Implementation Priority:** MEDIUM  
**Estimated Time:** 4h

---

#### 7. SignatureVerificationService

**Purpose:** Signature validation

**Methods:**
- `VerifySignature` - Verify single signature
- `VerifyMultiSignature` - Verify multi-sig

**Implementation Priority:** LOW  
**Estimated Time:** 2h

---

## Task Breakdown

### Phase 4.1: Proto Integration (8h)

#### 4.1.1 Remove Custom Proto (1h)
- Delete `proto/shard.proto` (if exists)
- Remove custom message definitions
- Keep only token holder extensions

#### 4.1.2 Verify Official Proto (2h)
- Confirm all `.proto` files compile
- Check Go package paths
- Verify imports

#### 4.1.3 Update Imports (3h)
- Replace custom proto imports
- Update `services/` imports
- Update `node_services/` imports
- Update `dto/` imports

#### 4.1.4 Create Proto Wrappers (2h)
- Create conversion utilities
- Map official types to internal types
- Handle FieldMask parsing

---

### Phase 4.2: LedgerService (24h → 37h with transaction storage)

**Status Update (2025-11-05):**
- ✅ 4.2.1-4.2.3 Complete (13h actual)
- 🔄 4.2.4-4.2.5 Blocked - requires transaction storage
- ⭐ **New requirement identified:** Hybrid transaction cache

#### 4.2.1 GetServiceInfo (3h) ✅ COMPLETE
```go
// services/ledger_service.go
func (s *LedgerService) GetServiceInfo(
    ctx context.Context,
    req *pb.GetServiceInfoRequest,
) (*pb.GetServiceInfoResponse, error) {
    // Return chain ID, epoch, checkpoint height
    // Query CheckpointService for latest checkpoint
    // Track lowest available checkpoint
}
```

**Tasks:**
- Implement service info tracking
- Add chain ID configuration
- Track lowest available checkpoint
- Add metrics

#### 4.2.2 GetObject (4h) ✅ COMPLETE
```go
func (s *LedgerService) GetObject(
    ctx context.Context,
    req *pb.GetObjectRequest,
) (*pb.GetObjectResponse, error) {
    // Extract ObjectID and version
    // Route to shard by hex prefix
    // Apply FieldMask
    // Return object
}
```

**Tasks:**
- Route by ObjectID prefix
- Support version parameter
- Implement FieldMask filtering
- Handle not found errors

#### 4.2.3 BatchGetObjects (6h) ✅ COMPLETE
```go
func (s *LedgerService) BatchGetObjects(
    ctx context.Context,
    req *pb.BatchGetObjectsRequest,
) (*pb.BatchGetObjectsResponse, error) {
    // Group requests by shard
    // Parallel shard queries
    // Stream results
    // Handle per-object errors
}
```

**Tasks:**
- Implement multi-shard routing
- Parallel query execution
- Error handling per object
- Result streaming

#### 4.2.4 NEW: Hybrid Transaction Cache (12h) 🆕
**Rationale:** 90% of transaction queries are for recent transactions. Hybrid approach:
- Store last 1000 checkpoints in local cache (~100MB)
- Fallback to Sui fullnode for older transactions
- Best of both worlds: fast for recent, complete for historical

**Sub-tasks:**
- 4.2.4a: TransactionStore service (4h)
  - PebbleDB storage for transactions
  - Index by digest and checkpoint
  - LRU eviction (keep last 1000 checkpoints)
  - Auto-cleanup on checkpoint ingestion

- 4.2.4b: SuiFullnodeClient (2h)
  - gRPC client to Sui fullnode
  - Connection pooling
  - Retry logic
  - Configuration via env vars

- 4.2.4c: Extend IngestService (4h)
  - Extract transactions from checkpoints
  - Store in TransactionStore
  - Maintain checkpoint→transaction index
  - Cleanup old checkpoints

- 4.2.4d: Metrics & Monitoring (2h)
  - Cache hit/miss rates
  - Query latency (local vs remote)
  - Storage size tracking
  - Fullnode availability

**Expected Performance:**
- 90% queries: <5ms (local cache)
- 10% queries: ~100ms (fullnode fallback)
- Average: ~15ms
- Storage: ~100MB

#### 4.2.5 GetTransaction (3h) ⏸️ DEPENDS ON 4.2.4
- Query transaction by digest
- Try local cache first (fast path)
- Fallback to fullnode (slow path)
- FieldMask support
- Metrics tracking

#### 4.2.6 BatchGetTransactions (4h) ⏸️ DEPENDS ON 4.2.4
- Multi-transaction query
- Batch local cache lookup
- Batch fullnode fallback
- Streaming results
- Error handling

#### 4.2.7 GetCheckpoint (2h)
- Query by sequence number or digest
- Return latest if neither provided
- Integrate with CheckpointService

#### 4.2.8 GetEpoch (2h)
- Query epoch information
- Return current epoch if not specified

---

### Phase 4.3: StateService (20h)

#### 4.3.1 ListOwnedObjects (6h)
```go
func (s *StateService) ListOwnedObjects(
    ctx context.Context,
    req *pb.ListOwnedObjectsRequest,
) (*pb.ListOwnedObjectsResponse, error) {
    // Broadcast to all shards
    // Filter by object_type if provided
    // Apply FieldMask
    // Paginate results
}
```

**Tasks:**
- Broadcast query to all shards
- Object type filtering
- Pagination with page_token
- FieldMask support

#### 4.3.2 GetBalance (4h)
```go
func (s *StateService) GetBalance(
    ctx context.Context,
    req *pb.GetBalanceRequest,
) (*pb.GetBalanceResponse, error) {
    // Query all shards (bloom filter optimization)
    // Aggregate coin balances
    // Return total balance
}
```

**Tasks:**
- Multi-shard query
- Balance aggregation
- Bloom filter optimization
- Cache results

#### 4.3.3 ListBalances (6h)
- List all coin types for owner
- Aggregate across shards
- Pagination support
- Cache hot wallets

#### 4.3.4 GetCoinInfo (2h)
- Query coin metadata
- Treasury cap information
- Regulated coin metadata

#### 4.3.5 ListDynamicFields (2h)
- Query dynamic fields by parent UID
- Pagination support

---

### Phase 4.4: TransactionExecutionService (12h)

#### 4.4.1 ExecuteTransaction (6h)
```go
func (s *TransactionExecutionService) ExecuteTransaction(
    ctx context.Context,
    req *pb.ExecuteTransactionRequest,
) (*pb.ExecuteTransactionResponse, error) {
    // Validate signatures
    // Forward to Sui fullnode
    // Wait for execution
    // Return results
}
```

**Tasks:**
- Add Sui fullnode client
- Signature validation
- Transaction forwarding
- Result handling
- Error mapping

#### 4.4.2 SimulateTransaction (6h)
- Dry-run transaction
- Gas estimation
- Command output simulation
- Forward to fullnode

---

### Phase 4.5: SubscriptionService (8h)

#### 4.5.1 SubscribeCheckpoints (6h)
```go
func (s *SubscriptionService) SubscribeCheckpoints(
    req *pb.SubscribeCheckpointsRequest,
    stream pb.SubscriptionService_SubscribeCheckpointsServer,
) error {
    // Stream checkpoints to client
    // Support cursor-based resumption
    // Apply FieldMask
    // Handle client disconnection
}
```

**Tasks:**
- Integrate with IngestService
- Checkpoint buffer management
- Cursor-based resumption
- FieldMask support

#### 4.5.2 Checkpoint Buffer (2h)
- In-memory buffer (last 1000 checkpoints)
- Handle client reconnections
- Cleanup old checkpoints

---

### Phase 4.6: Additional Services (16h)

#### 4.6.1 MovePackageService (6h)
- GetMovePackage
- GetNormalizedMovePackage
- GetNormalizedMoveModule
- GetNormalizedMoveFunction

#### 4.6.2 NameService (4h)
- ResolveName (SuiNS → address)
- ReverseResolveName (address → SuiNS)

#### 4.6.3 SignatureVerificationService (2h)
- VerifySignature
- VerifyMultiSignature

#### 4.6.4 Service Health Checks (2h)
- Per-service health endpoints
- Dependency health tracking

#### 4.6.5 Service Metrics (2h)
- Request counters per service
- Latency histograms
- Error rates

---

### Phase 4.7: DealerService Updates (12h)

#### 4.7.1 Routing Updates (4h)
- Map official requests to shards
- Handle FieldMask routing
- Update shard selection logic

#### 4.7.2 Aggregation (4h)
- Aggregate ListOwnedObjects
- Aggregate balances
- Merge results from multiple shards

#### 4.7.3 Transaction Forwarding (4h)
- Forward ExecuteTransaction to fullnode
- Forward SimulateTransaction to fullnode
- Handle fullnode responses

---

### Phase 4.8: Remove JSON-RPC (8h)

#### 4.8.1 Remove HTTP/REST (2h)
- Remove `services/http.go` REST handlers
- Keep `/health` endpoint only
- Update middleware

#### 4.8.2 Remove JSON-RPC DTOs (2h)
- Remove `dto/rpc_request.go`
- Remove `dto/rpc_response.go`
- Keep core DTOs

#### 4.8.3 Update Documentation (2h)
- Remove JSON-RPC examples
- Update API docs for gRPC only
- Update README

#### 4.8.4 Update Tests (2h)
- Remove HTTP integration tests
- Update to gRPC tests
- Update mocks

---

### Phase 4.9: Testing (4h)

#### 4.9.1 Service Integration Tests (2h)
- Test each service independently
- Test error handling
- Test FieldMask support

#### 4.9.2 End-to-End Tests (2h)
- Test complete workflows
- Test multi-service interactions
- Test failover scenarios

---

## Dependencies

### External Dependencies
- **Sui Fullnode:** Required for transaction execution
- **Official Proto Files:** Already present in `proto/sui/rpc/v2/`
- **Sui SDK (Go):** For fullnode client

### Internal Dependencies
- **CheckpointService:** For GetServiceInfo
- **IngestService:** For SubscribeCheckpoints
- **DealerService:** For routing and aggregation
- **PebbleService:** For storage

---

## Risks & Mitigation

### Risk 1: Proto Breaking Changes
**Probability:** Medium  
**Impact:** High

**Mitigation:**
- Pin to specific Sui version
- Monitor Sui releases
- Automated proto update tests

### Risk 2: Transaction Forwarding Complexity
**Probability:** High  
**Impact:** Medium

**Mitigation:**
- Use official Sui SDK
- Implement retry logic
- Add circuit breaker

### Risk 3: Performance Regression
**Probability:** Medium  
**Impact:** High

**Mitigation:**
- Continuous benchmarking
- Performance testing before deployment
- Gradual rollout

### Risk 4: Migration Downtime
**Probability:** Low  
**Impact:** Medium

**Mitigation:**
- Feature flags for gradual rollout
- Blue-green deployment
- Rollback plan

---

## Timeline

### Week 1-2: Core Services (40h)
- Proto integration (8h)
- LedgerService core methods (13h)
- StateService core methods (10h)
- Remove JSON-RPC (8h)

### Week 3-4: Additional Services (44h)
- LedgerService remaining (11h)
- StateService remaining (10h)
- TransactionExecutionService (12h)
- SubscriptionService (8h)
- Testing (4h)

### Week 5-6: Extended Services (28h)
- MovePackageService (6h)
- NameService (4h)
- SignatureVerificationService (2h)
- DealerService updates (12h)
- Health checks & metrics (4h)

**Total:** 112 hours (6 weeks)

---

## Success Criteria

### Functional
- [ ] All 7 official services implemented
- [ ] All methods working correctly
- [ ] FieldMask support complete
- [ ] Pagination working
- [ ] Error handling robust

### Performance
- [ ] GetObject: <5ms (disk)
- [ ] BatchGetObjects: <50ms (100 objects)
- [ ] ListOwnedObjects: <100ms (typical wallet)
- [ ] GetBalance: <10ms (cached)
- [ ] No performance regression vs V3

### Quality
- [ ] 80%+ test coverage
- [ ] All integration tests passing
- [ ] Load tests passing (10k req/sec)
- [ ] Documentation complete

---

## Next Steps

### Immediate (This Week)
1. **Review & Approve** - Stakeholder sign-off on migration plan
2. **Setup Environment** - Sui fullnode connection
3. **Start 4.1.1** - Remove custom proto

### Week 1-2
4. **Implement Core Services** - LedgerService + StateService
5. **Remove JSON-RPC** - Clean up old code
6. **Initial Testing** - Smoke tests

### Week 3-4
7. **Complete Services** - Transaction + Subscription
8. **Integration Testing** - End-to-end tests
9. **Performance Testing** - Benchmarks

---

## Related Documents

- [Implementation Tasks](../../../IMPLEMENTATION_TASKS.md) - Complete task list
- [Architecture V3](../../../SUI_ARCHITECTURE_V3.md) - System architecture
- [Official Sui Proto](../../../proto/sui/rpc/v2/) - Proto files
- [Task Checklist](../../../TASK_CHECKLIST.md) - Progress tracking

---

**Status:** Planning Complete, Ready for Implementation  
**Prepared by:** AI Development Team  
**Date:** 2025-11-04  
**Version:** 1.0

