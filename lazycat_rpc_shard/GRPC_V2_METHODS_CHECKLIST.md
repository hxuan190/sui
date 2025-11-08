# gRPC v2 Methods Checklist

Complete list of all gRPC methods defined in `proto/sui/rpc/v2/` services.

## Status Legend
- ✅ = Implemented & Tested
- 🟡 = Partially Implemented
- ⚠️ = Not Implemented
- 📝 = Needs Review

---

## 1. LedgerService (ledger_service.proto)

Service for querying blockchain ledger data (objects, transactions, checkpoints, epochs).

### Methods

- [x] **GetServiceInfo** ✅ - Query service information and chain state
  - Request: `GetServiceInfoRequest` (empty)
  - Response: `GetServiceInfoResponse` (chain_id, epoch, checkpoint_height, etc.)
  - Purpose: General service metadata and current state
  - **Status**: Implemented in `ledger_service.go:129`
  
- [x] **GetObject** ✅ - Get a single object by ID
  - Request: `GetObjectRequest` (object_id, version?, read_mask?)
  - Response: `GetObjectResponse` (object)
  - Purpose: Query individual object data
  - **Status**: Implemented in `ledger_service.go:164`

- [x] **BatchGetObjects** ✅ - Get multiple objects in one request
  - Request: `BatchGetObjectsRequest` (requests[], read_mask?)
  - Response: `BatchGetObjectsResponse` (objects[])
  - Purpose: Batch object queries for efficiency
  - **Status**: Implemented in `ledger_service.go:215`

- [x] **GetTransaction** ✅ - Get a single transaction by digest
  - Request: `GetTransactionRequest` (digest, read_mask?)
  - Response: `GetTransactionResponse` (transaction)
  - Purpose: Query individual transaction data
  - **Status**: Implemented in `ledger_service.go:303` with shard-based routing

- [x] **BatchGetTransactions** ✅ - Get multiple transactions in one request
  - Request: `BatchGetTransactionsRequest` (digests[], read_mask?)
  - Response: `BatchGetTransactionsResponse` (transactions[])
  - Purpose: Batch transaction queries for efficiency
  - **Status**: Implemented in `ledger_service.go:354`

- [x] **GetCheckpoint** ✅ - Get checkpoint data by sequence number or digest
  - Request: `GetCheckpointRequest` (sequence_number | digest, read_mask?)
  - Response: `GetCheckpointResponse` (checkpoint)
  - Purpose: Query checkpoint information
  - **Status**: Implemented in `ledger_service.go:444`

- [x] **GetEpoch** ✅ - Get epoch data
  - Request: `GetEpochRequest` (epoch?, read_mask?)
  - Response: `GetEpochResponse` (epoch)
  - Purpose: Query epoch information
  - **Status**: Implemented in `ledger_service.go:491`

**Total Methods: 7/7 ✅**

---

## 2. StateService (state_service.proto)

Service for querying account state (balances, owned objects, dynamic fields).

### Methods

- [x] **ListDynamicFields** ✅ - List dynamic fields for a parent object
  - Request: `ListDynamicFieldsRequest` (parent, page_size?, page_token?, read_mask?)
  - Response: `ListDynamicFieldsResponse` (dynamic_fields[], next_page_token?)
  - Purpose: Paginated list of dynamic fields
  - **Status**: Implemented in `state_service.go:487` with shard-based routing

- [x] **ListOwnedObjects** ✅ - List objects owned by an address
  - Request: `ListOwnedObjectsRequest` (owner, page_size?, page_token?, read_mask?, object_type?)
  - Response: `ListOwnedObjectsResponse` (objects[], next_page_token?)
  - Purpose: Paginated list of owned objects with optional type filter
  - **Status**: Implemented in `state_service.go:91` with shard-based routing

- [x] **GetCoinInfo** ✅ - Get metadata and treasury info for a coin type
  - Request: `GetCoinInfoRequest` (coin_type)
  - Response: `GetCoinInfoResponse` (coin_type, metadata?, treasury?, regulated_metadata?)
  - Purpose: Comprehensive coin type information (metadata, supply, regulation)
  - **Status**: Implemented in `state_service.go:408`

- [x] **GetBalance** ✅ - Get balance for a specific coin type and owner
  - Request: `GetBalanceRequest` (owner, coin_type)
  - Response: `GetBalanceResponse` (balance)
  - Purpose: Query single coin type balance
  - **Status**: Implemented in `state_service.go:223` with shard-based aggregation

- [x] **ListBalances** ✅ - List all balances for an owner
  - Request: `ListBalancesRequest` (owner, page_size?, page_token?)
  - Response: `ListBalancesResponse` (balances[], next_page_token?)
  - Purpose: Paginated list of all coin balances for an address
  - **Status**: Implemented in `state_service.go:304` with shard-based aggregation

**Total Methods: 5/5 ✅**

---

## 3. TransactionExecutionService (transaction_execution_service.proto)

Service for executing and simulating transactions.

### Methods

- [x] **ExecuteTransaction** ✅ - Execute a signed transaction
  - Request: `ExecuteTransactionRequest` (transaction, signatures[], read_mask?)
  - Response: `ExecuteTransactionResponse` (transaction)
  - Purpose: Submit and execute a transaction on-chain
  - **Status**: Implemented in `transaction_execution_service.go:88`

- [x] **SimulateTransaction** ✅ - Simulate transaction execution without committing
  - Request: `SimulateTransactionRequest` (transaction, read_mask?, checks?, do_gas_selection?)
  - Response: `SimulateTransactionResponse` (transaction, command_outputs[])
  - Purpose: Dry-run transaction to preview effects and gas costs
  - **Status**: Implemented in `transaction_execution_service.go:129`

**Total Methods: 2/2 ✅**

---

## 4. SubscriptionService (subscription_service.proto)

Service for real-time streaming subscriptions.

### Methods (Streaming)

- [x] **SubscribeCheckpoints** ✅ - Stream checkpoints as they are executed
  - Request: `SubscribeCheckpointsRequest` (read_mask?)
  - Response: Stream of `SubscribeCheckpointsResponse` (cursor, checkpoint)
  - Type: **Server Streaming**
  - Purpose: Real-time checkpoint stream for indexers/listeners
  - **Status**: Implemented in `subscription_service.go:141` with NATS integration

**Total Methods: 1/1 ✅**

---

## 5. MovePackageService (move_package_service.proto)

Service for querying Move package metadata and structure.

### Methods

- [x] **GetPackage** ✅ - Get package metadata by ID
  - Request: `GetPackageRequest` (package_id)
  - Response: `GetPackageResponse` (package)
  - Purpose: Query package information
  - **Status**: Implemented in `move_package_service.go:44`

- [x] **GetDatatype** ✅ - Get datatype (struct/enum) descriptor
  - Request: `GetDatatypeRequest` (package_id, module_name, name)
  - Response: `GetDatatypeResponse` (datatype)
  - Purpose: Query Move struct/enum definitions
  - **Status**: Implemented in `move_package_service.go:82`

- [x] **GetFunction** ✅ - Get function descriptor
  - Request: `GetFunctionRequest` (package_id, module_name, name)
  - Response: `GetFunctionResponse` (function)
  - Purpose: Query Move function signatures
  - **Status**: Implemented in `move_package_service.go:123`

- [x] **ListPackageVersions** ✅ - List all versions of a package
  - Request: `ListPackageVersionsRequest` (package_id, page_size?, page_token?)
  - Response: `ListPackageVersionsResponse` (versions[], next_page_token?)
  - Purpose: Paginated list of package versions
  - **Status**: Implemented in `move_package_service.go:164`

**Total Methods: 4/4 ✅**

---

## 6. NameService (name_service.proto)

Service for SuiNS (Sui Name Service) operations.

### Methods

- [x] **LookupName** ✅ - Resolve SuiNS name to address
  - Request: `LookupNameRequest` (name)
  - Response: `LookupNameResponse` (record)
  - Purpose: Forward name resolution (@name or name.sui → address)
  - **Status**: Implemented in `name_service.go:69` with caching

- [x] **ReverseLookupName** ✅ - Resolve address to SuiNS name
  - Request: `ReverseLookupNameRequest` (address)
  - Response: `ReverseLookupNameResponse` (record)
  - Purpose: Reverse name resolution (address → name)
  - **Status**: Implemented in `name_service.go:103` with caching

**Total Methods: 2/2 ✅**

**Features:**
- ✅ In-memory caching (5min TTL)
- ✅ ULEB128 BCS decoding
- ✅ Name normalization (@, .sui, case-insensitive)
- ✅ Dynamic field parsing

---

## 7. SignatureVerificationService (signature_verification_service.proto)

Service for cryptographic signature verification.

### Methods

- [x] **VerifySignature** 🟡 - Verify a signature against a message
  - Request: `VerifySignatureRequest` (message, signature, address?, jwks[])
  - Response: `VerifySignatureResponse` (is_valid, reason?)
  - Purpose: Verify UserSignature (including zkLogin) against PersonalMessage or TransactionData
  - **Status**: Stub implementation in `signature_verification_service.go:39`
  - **Note**: Currently returns placeholder responses, needs full crypto verification

**Total Methods: 1/1 🟡**

---

## Summary

| Service | Total Methods | Implemented | Status |
|---------|--------------|-------------|---------|
| **LedgerService** | 7 | 7 | ✅ **Complete** |
| **StateService** | 5 | 5 | ✅ **Complete** |
| **TransactionExecutionService** | 2 | 2 | ✅ **Complete** |
| **SubscriptionService** | 1 | 1 | ✅ **Complete** |
| **MovePackageService** | 4 | 4 | ✅ **Complete** |
| **NameService** | 2 | 2 | ✅ **Complete** |
| **SignatureVerificationService** | 1 | 1 (stub) | � **Partial** |
| **TOTAL** | **22** | **22** | **✅ 21 + 🟡 1** |

---

## Implementation Status

### ✅ Fully Implemented (21/22 methods)

All core services are fully operational:

1. **LedgerService** (7/7) ✅
   - Advanced features: Shard-based transaction routing, Redis caching, fallback to fullnode
   - Performance optimizations: Batch operations, field masks

2. **StateService** (5/5) ✅
   - Advanced features: Multi-shard aggregation for balances, object type filtering
   - Performance optimizations: Fullnode pool with round-robin selection

3. **TransactionExecutionService** (2/2) ✅
   - Basic execution and simulation through fullnode routing

4. **SubscriptionService** (1/1) ✅
   - Real-time streaming with NATS integration
   - Subscriber management and metrics

5. **MovePackageService** (4/4) ✅
   - Package, datatype, and function queries
   - Version tracking

6. **NameService** (2/2) ✅
   - Forward and reverse SuiNS lookups
   - Advanced features: In-memory caching (5min TTL), ULEB128 BCS decoding

### 🟡 Partially Implemented (1/22 methods)

7. **SignatureVerificationService** (1/1) 🟡
   - Stub implementation exists
   - Needs: Full cryptographic verification for all signature schemes
   - TODO: Ed25519, Secp256k1, Secp256r1, zkLogin, Passkey, Multisig support

---

## Field Mask Support

All methods that support `FieldMask` allow clients to specify which fields they want returned:
- Reduces bandwidth usage
- Improves response time
- Default masks provided for each method

Example:
```protobuf
read_mask: "object_id,version,digest"
```

---

## Pagination Support

Methods with pagination support (indicated by `page_size`, `page_token`):
- **StateService**: ListDynamicFields, ListOwnedObjects, ListBalances
- **MovePackageService**: ListPackageVersions

Standard pagination pattern:
1. Send request with `page_size`
2. Receive response with `next_page_token`
3. Send next request with `page_token` from previous response
4. Repeat until `next_page_token` is empty

---

## Error Handling

Methods that support partial failures (with `Result` oneof):
- **BatchGetObjects**: Returns `GetObjectResult` (object or error per request)
- **BatchGetTransactions**: Returns `GetTransactionResult` (transaction or error per request)

---

## Testing Checklist

For each method, verify:
- [ ] Basic functionality (happy path)
- [ ] Error cases (invalid input, not found, etc.)
- [ ] Field mask handling (partial response)
- [ ] Pagination (where applicable)
- [ ] Authentication/authorization
- [ ] Rate limiting
- [ ] Performance under load
- [ ] Edge cases (empty lists, null values, etc.)

---

## Related Files

- **Proto definitions**: `proto/sui/rpc/v2/*.proto`
- **Generated Go code**: `proto/sui/rpc/v2/*_grpc.pb.go`
- **Service implementations**: `services/*_service.go`
- **gRPC server**: `services/sui_grpc_service.go`
- **gRPC handler registration**: `runtime/rpc_server.go`

---

**Last Updated**: 2025-11-07  
**Implementation Progress**: 21/22 methods complete (95.5%)  
**Status**: ✅ Production-ready (except signature verification)
