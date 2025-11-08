# BCS Encoding Reference for Sui StateSync

**Complete technical reference for deserializing BCS-encoded data from Sui's StateSync broadcast channels**

This document provides the exact struct definitions, field layouts, and encoding details needed to deserialize checkpoint data in Go, Rust, or other languages.

---

## Table of Contents

1. [Overview](#overview)
2. [Checkpoint Structures](#checkpoint-structures)
3. [Object Structure](#object-structure)
4. [Owner Types](#owner-types)
5. [Type Information](#type-information)
6. [Transaction Structure](#transaction-structure)
7. [BCS Encoding Rules](#bcs-encoding-rules)
8. [Go Deserialization Examples](#go-deserialization-examples)
9. [Common Patterns](#common-patterns)

---

## Overview

### What is BCS?

**Binary Canonical Serialization (BCS)** is a compact binary format used throughout Sui for serializing data structures. It provides:
- Deterministic encoding (same data → same bytes)
- Self-describing enums (tagged unions)
- Compact representation
- Language-agnostic

### StateSync Data Flow

```
Sui Node → StateSync → Broadcast Channel → Publisher → NATS
                     (VerifiedCheckpoint)           (BCS bytes)
```

The publisher receives `VerifiedCheckpoint` from StateSync and serializes objects/transactions to BCS before publishing to NATS.

---

## Checkpoint Structures

### 1. VerifiedCheckpoint

**Source:** `crates/sui-types/src/messages_checkpoint.rs`

This is what you receive from `node.subscribe_to_synced_checkpoints()`:

```rust
pub type VerifiedCheckpoint = TrustedEnvelope<CheckpointSummary, AuthorityStrongQuorumSignInfo>;

// Unwrap to get:
pub struct CheckpointSummary {
    pub epoch: u64,                              // EpochId
    pub sequence_number: u64,                    // CheckpointSequenceNumber
    pub network_total_transactions: u64,
    pub content_digest: CheckpointContentsDigest,
    pub previous_digest: Option<CheckpointDigest>,
    pub epoch_rolling_gas_cost_summary: GasCostSummary,
    pub timestamp_ms: u64,                       // milliseconds since Unix epoch
    pub checkpoint_commitments: Vec<CheckpointCommitment>,
    pub end_of_epoch_data: Option<EndOfEpochData>,
    pub version_specific_data: Vec<u8>,
}
```

**Key Fields:**
- `sequence_number` - Unique checkpoint ID (monotonically increasing)
- `timestamp_ms` - When checkpoint was created
- `end_of_epoch_data` - Present only on last checkpoint of epoch

**How to Access:**
```rust
let checkpoint: VerifiedCheckpoint = checkpoint_rx.recv().await?;
let seq = checkpoint.sequence_number();
let timestamp = checkpoint.timestamp_ms;
let epoch = checkpoint.epoch;
```

### 2. CheckpointData

**Source:** `crates/sui-types/src/full_checkpoint_content.rs`

Full checkpoint contents with all transactions:

```rust
pub struct CheckpointData {
    pub checkpoint_summary: CertifiedCheckpointSummary,
    pub checkpoint_contents: CheckpointContents,
    pub transactions: Vec<CheckpointTransaction>,
}
```

**To Get Full Contents:**
```rust
let contents = checkpoint_store
    .get_full_checkpoint_contents_by_sequence_number(seq)?
    .unwrap();

// Then construct CheckpointData:
let checkpoint_data = CheckpointData {
    checkpoint_summary: checkpoint.into_inner(),
    checkpoint_contents: contents.into_inner().into_inner(),
    transactions: /* extracted from store */,
};
```

### 3. CheckpointTransaction

Each transaction in a checkpoint:

```rust
pub struct CheckpointTransaction {
    pub transaction: Transaction,
    pub effects: TransactionEffects,
    pub events: Option<TransactionEvents>,
    pub input_objects: Vec<Object>,        // State before execution
    pub output_objects: Vec<Object>,       // State after execution
}
```

**Key Methods:**
- `.created_objects()` - New objects
- `.changed_objects()` - Modified objects
- `.removed_objects_pre_version()` - Deleted/wrapped objects

---

## Object Structure

### Complete Object Definition

**Source:** `crates/sui-types/src/object.rs`

```rust
pub struct Object(Arc<ObjectInner>);

pub struct ObjectInner {
    pub data: Data,                          // Object contents
    pub owner: Owner,                        // Ownership info
    pub previous_transaction: TransactionDigest,
    pub storage_rebate: u64,
}

pub enum Data {
    Move(MoveObject),                        // Smart contract object
    Package(MovePackage),                    // Published Move package
}

pub struct MoveObject {
    pub type_: MoveObjectType,               // Object type (e.g., 0x2::coin::Coin<0x2::sui::SUI>)
    pub has_public_transfer: bool,           // Can be transferred
    pub version: SequenceNumber,             // Object version
    pub contents: Vec<u8>,                   // BCS-encoded Move struct
}
```

### BCS Serialization Layout

When serialized to BCS, an `Object` has this byte layout:

```
Object:
├─ data: Data (enum, 1 byte tag + contents)
│  ├─ Tag: 0 = Move, 1 = Package
│  └─ Contents: MoveObject or MovePackage
├─ owner: Owner (enum, 1 byte tag + data)
├─ previous_transaction: [u8; 32]
└─ storage_rebate: u64 (8 bytes)

MoveObject:
├─ type_: MoveObjectType
│  ├─ address: [u8; 32]
│  ├─ module: String (length-prefixed)
│  └─ name: String (length-prefixed)
├─ has_public_transfer: bool (1 byte)
├─ version: u64 (8 bytes)
└─ contents: Vec<u8> (length-prefixed)
```

### Object ID Extraction

The first 32 bytes of `MoveObject.contents` is always the ObjectID:

```rust
impl MoveObject {
    pub const ID_END_INDEX: usize = 32; // ObjectID::LENGTH
    
    pub fn id(&self) -> ObjectID {
        ObjectID::from_bytes(&self.contents[0..32]).unwrap()
    }
}
```

**In Go:**
```go
type MoveObject struct {
    Type              MoveObjectType
    HasPublicTransfer bool
    Version           uint64
    Contents          []byte
}

func (m *MoveObject) ID() ObjectID {
    return ObjectID(m.Contents[0:32])
}
```

### Object Type (MoveObjectType)

```rust
pub struct MoveObjectType {
    pub address: AccountAddress,   // Package ID (32 bytes)
    pub module: Identifier,        // Module name (string)
    pub name: Identifier,          // Struct name (string)
}
```

**Examples:**
- SUI Coin: `0x0000000000000000000000000000000000000000000000000000000000000002::coin::Coin<0x2::sui::SUI>`
- Custom NFT: `0x1234...::nft::MyNFT`

**Parsing in Go:**
```go
type MoveObjectType struct {
    Address [32]byte  // Package ID
    Module  string    // e.g., "coin"
    Name    string    // e.g., "Coin"
}

// Full type tag includes generic parameters
type TypeTag struct {
    Tag     uint8           // 0 = Bool, 1 = U8, ..., 7 = Struct
    Struct  *StructTag      // if Tag == 7
}

type StructTag struct {
    Address       [32]byte
    Module        string
    Name          string
    TypeParams    []TypeTag  // Generic parameters
}
```

---

## Owner Types

**Source:** `crates/sui-types/src/object.rs` (line 499)

```rust
pub enum Owner {
    /// Exclusively owned by address (mutable)
    AddressOwner(SuiAddress),
    
    /// Exclusively owned by another object (child object)
    ObjectOwner(SuiAddress),
    
    /// Shared object (mutable, any address can use)
    Shared {
        initial_shared_version: SequenceNumber,
    },
    
    /// Immutable object (never changes)
    Immutable,
    
    /// Owned by address, sequenced via consensus
    ConsensusAddressOwner {
        start_version: SequenceNumber,
        owner: SuiAddress,
    },
}
```

### BCS Encoding

Enums in BCS are encoded as:
1. **1-byte tag** (variant index)
2. **Variant data** (if any)

```
Owner encoding:
├─ 0x00 → AddressOwner
│  └─ SuiAddress (32 bytes)
├─ 0x01 → ObjectOwner
│  └─ SuiAddress (32 bytes)
├─ 0x02 → Shared
│  └─ initial_shared_version (u64, 8 bytes)
├─ 0x03 → Immutable
│  └─ (no data)
└─ 0x04 → ConsensusAddressOwner
   ├─ start_version (u64, 8 bytes)
   └─ owner (SuiAddress, 32 bytes)
```

### Go Deserialization

```go
type Owner struct {
    Type uint8  // 0-4
    
    // Union fields (only one is set based on Type)
    Address                *SuiAddress // AddressOwner, ObjectOwner
    InitialSharedVersion   *uint64     // Shared
    ConsensusStart         *uint64     // ConsensusAddressOwner
    ConsensusOwner         *SuiAddress // ConsensusAddressOwner
}

func DecodeOwner(decoder *bcs.Decoder) (*Owner, error) {
    tag, err := decoder.ReadByte()
    if err != nil {
        return nil, err
    }
    
    owner := &Owner{Type: tag}
    
    switch tag {
    case 0: // AddressOwner
        addr, err := decoder.ReadBytes(32)
        if err != nil {
            return nil, err
        }
        owner.Address = (*SuiAddress)(&addr)
        
    case 1: // ObjectOwner
        addr, err := decoder.ReadBytes(32)
        if err != nil {
            return nil, err
        }
        owner.Address = (*SuiAddress)(&addr)
        
    case 2: // Shared
        version, err := decoder.ReadU64()
        if err != nil {
            return nil, err
        }
        owner.InitialSharedVersion = &version
        
    case 3: // Immutable
        // No data
        
    case 4: // ConsensusAddressOwner
        startVer, err := decoder.ReadU64()
        if err != nil {
            return nil, err
        }
        owner.ConsensusStart = &startVer
        
        addr, err := decoder.ReadBytes(32)
        if err != nil {
            return nil, err
        }
        owner.ConsensusOwner = (*SuiAddress)(&addr)
        
    default:
        return nil, fmt.Errorf("unknown owner type: %d", tag)
    }
    
    return owner, nil
}
```

---

## Type Information

### Full Type Tag Structure

```rust
pub enum TypeTag {
    Bool,
    U8,
    U64,
    U128,
    Address,
    Signer,
    Vector(Box<TypeTag>),
    Struct(Box<StructTag>),
    U16,
    U32,
    U256,
}

pub struct StructTag {
    pub address: AccountAddress,       // 32 bytes
    pub module: Identifier,            // String
    pub name: Identifier,              // String
    pub type_params: Vec<TypeTag>,     // Generic parameters
}
```

### BCS Encoding for TypeTag

```
TypeTag encoding (1 byte tag + data):
├─ 0x00 → Bool (no data)
├─ 0x01 → U8 (no data)
├─ 0x02 → U64 (no data)
├─ 0x03 → U128 (no data)
├─ 0x04 → Address (no data)
├─ 0x05 → Signer (no data)
├─ 0x06 → Vector
│  └─ inner TypeTag (recursive)
├─ 0x07 → Struct
│  ├─ address (32 bytes)
│  ├─ module (length-prefixed string)
│  ├─ name (length-prefixed string)
│  └─ type_params (length-prefixed Vec<TypeTag>)
├─ 0x08 → U16 (no data)
├─ 0x09 → U32 (no data)
└─ 0x0A → U256 (no data)
```

### Example: Coin<SUI>

```
Coin<0x2::sui::SUI> encodes as:

0x07  // Struct tag
  // address: 0x0000...0002 (32 bytes)
  00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00
  00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 02
  
  // module: "coin"
  04 63 6F 69 6E  // length=4, "coin"
  
  // name: "Coin"
  04 43 6F 69 6E  // length=4, "Coin"
  
  // type_params: [SUI]
  01  // Vec length = 1
    0x07  // Struct tag
      // address: 0x0000...0002
      00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00
      00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 02
      
      // module: "sui"
      03 73 75 69  // length=3, "sui"
      
      // name: "SUI"
      03 53 55 49  // length=3, "SUI"
      
      // type_params: []
      00  // Vec length = 0
```

### Go Implementation

```go
type TypeTag struct {
    Tag        uint8     // 0-10
    VectorType *TypeTag  // if Tag == 6
    Struct     *StructTag // if Tag == 7
}

type StructTag struct {
    Address    [32]byte
    Module     string
    Name       string
    TypeParams []TypeTag
}

func (s *StructTag) FullName() string {
    addr := hex.EncodeToString(s.Address[:])
    if len(s.TypeParams) == 0 {
        return fmt.Sprintf("0x%s::%s::%s", addr, s.Module, s.Name)
    }
    
    params := make([]string, len(s.TypeParams))
    for i, p := range s.TypeParams {
        params[i] = p.String()
    }
    
    return fmt.Sprintf("0x%s::%s::%s<%s>", 
        addr, s.Module, s.Name, strings.Join(params, ", "))
}

// Check if this is a Coin type
func (s *StructTag) IsCoin() bool {
    return s.Address == [32]byte{0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,2} &&
           s.Module == "coin" &&
           s.Name == "Coin"
}

// Extract coin type (e.g., SUI from Coin<SUI>)
func (s *StructTag) CoinType() *StructTag {
    if s.IsCoin() && len(s.TypeParams) == 1 {
        if s.TypeParams[0].Tag == 7 { // Struct
            return s.TypeParams[0].Struct
        }
    }
    return nil
}
```

---

## Transaction Structure

### TransactionEffects

What happened during transaction execution:

```rust
pub struct TransactionEffects {
    pub status: ExecutionStatus,           // Success or Failure
    pub executed_epoch: u64,
    pub gas_used: GasCostSummary,
    pub modified_at_versions: Vec<(ObjectID, SequenceNumber)>,
    pub shared_objects: Vec<ObjectRef>,
    pub transaction_digest: TransactionDigest,
    pub created: Vec<(ObjectRef, Owner)>,
    pub mutated: Vec<(ObjectRef, Owner)>,
    pub unwrapped: Vec<(ObjectRef, Owner)>,
    pub deleted: Vec<ObjectRef>,
    pub unwrapped_then_deleted: Vec<ObjectRef>,
    pub wrapped: Vec<ObjectRef>,
    pub gas_object: (ObjectRef, Owner),
    pub events_digest: Option<Digest>,
    pub dependencies: Vec<TransactionDigest>,
}
```

**Key Fields:**
- `created` - New objects created
- `mutated` - Existing objects modified
- `deleted` - Objects deleted
- `wrapped` - Objects wrapped (hidden inside another object)

### Transaction

```rust
pub struct Transaction {
    pub data: TransactionData,
    pub signatures: Vec<GenericSignature>,
}

pub struct TransactionData {
    pub kind: TransactionKind,
    pub sender: SuiAddress,
    pub gas_data: GasData,
    pub expiration: TransactionExpiration,
}
```

---

## BCS Encoding Rules

### Primitive Types

| Type | Size | Encoding |
|------|------|----------|
| bool | 1 byte | 0x00 (false) or 0x01 (true) |
| u8 | 1 byte | Little-endian |
| u16 | 2 bytes | Little-endian |
| u32 | 4 bytes | Little-endian |
| u64 | 8 bytes | Little-endian |
| u128 | 16 bytes | Little-endian |
| u256 | 32 bytes | Little-endian |

### Variable Length Types

#### Strings
```
Length (ULEB128) + UTF-8 bytes

Example: "hello"
  05 68 65 6C 6C 6F
  ^^
  Length = 5
```

#### Vectors
```
Length (ULEB128) + Elements

Example: Vec<u8> = [1, 2, 3]
  03 01 02 03
  ^^
  Length = 3
```

#### Option<T>
```
Tag (1 byte) + Value (if Some)

None: 0x00
Some(x): 0x01 + encode(x)
```

#### Enums
```
Variant index (ULEB128) + Variant data

Example: Owner::AddressOwner(addr)
  0x00 + encode(addr)
  ^^^^
  Variant index
```

### ULEB128 Encoding

Variable-length encoding for integers:
- Small numbers: 1 byte
- Large numbers: Multiple bytes (7 bits per byte)

```
Examples:
  0     → 0x00
  127   → 0x7F
  128   → 0x80 0x01
  255   → 0xFF 0x01
  16384 → 0x80 0x80 0x01
```

---

## Go Deserialization Examples

### Complete Object Decoder

```go
package sui

import (
    "encoding/hex"
    "fmt"
    "github.com/fardream/go-bcs/bcs"
)

type Object struct {
    Data                Data
    Owner               Owner
    PreviousTransaction [32]byte
    StorageRebate       uint64
}

type Data struct {
    Type        uint8  // 0 = Move, 1 = Package
    MoveObject  *MoveObject
    MovePackage *MovePackage
}

type MoveObject struct {
    Type              StructTag
    HasPublicTransfer bool
    Version           uint64
    Contents          []byte
}

// Decode Object from BCS bytes
func DecodeObject(data []byte) (*Object, error) {
    decoder := bcs.NewDecoder(data)
    
    // Read Data enum
    dataTag, err := decoder.ReadByte()
    if err != nil {
        return nil, err
    }
    
    obj := &Object{
        Data: Data{Type: dataTag},
    }
    
    if dataTag == 0 { // Move
        obj.Data.MoveObject, err = DecodeMoveObject(decoder)
        if err != nil {
            return nil, err
        }
    } else if dataTag == 1 { // Package
        obj.Data.MovePackage, err = DecodeMovePackage(decoder)
        if err != nil {
            return nil, err
        }
    }
    
    // Read Owner
    obj.Owner, err = DecodeOwner(decoder)
    if err != nil {
        return nil, err
    }
    
    // Read previous transaction
    prevTx, err := decoder.ReadBytes(32)
    if err != nil {
        return nil, err
    }
    copy(obj.PreviousTransaction[:], prevTx)
    
    // Read storage rebate
    obj.StorageRebate, err = decoder.ReadU64()
    if err != nil {
        return nil, err
    }
    
    return obj, nil
}

func DecodeMoveObject(decoder *bcs.Decoder) (*MoveObject, error) {
    obj := &MoveObject{}
    
    // Read type
    typeTag, err := DecodeStructTag(decoder)
    if err != nil {
        return nil, err
    }
    obj.Type = *typeTag
    
    // Read has_public_transfer
    transfer, err := decoder.ReadByte()
    if err != nil {
        return nil, err
    }
    obj.HasPublicTransfer = transfer != 0
    
    // Read version
    obj.Version, err = decoder.ReadU64()
    if err != nil {
        return nil, err
    }
    
    // Read contents
    contentsLen, err := decoder.ReadULEB128()
    if err != nil {
        return nil, err
    }
    obj.Contents, err = decoder.ReadBytes(int(contentsLen))
    if err != nil {
        return nil, err
    }
    
    return obj, nil
}

// Get ObjectID from MoveObject
func (m *MoveObject) ID() ObjectID {
    if len(m.Contents) < 32 {
        return ObjectID{}
    }
    var id ObjectID
    copy(id[:], m.Contents[0:32])
    return id
}

// Get hex-prefix for sharding
func (m *MoveObject) HexPrefix() string {
    id := m.ID()
    return fmt.Sprintf("%02x", id[0])
}
```

### Checkpoint Transaction Processor

```go
func ProcessCheckpoint(checkpointData []byte) error {
    var checkpoint CheckpointData
    if err := bcs.Unmarshal(checkpointData, &checkpoint); err != nil {
        return err
    }
    
    fmt.Printf("Checkpoint %d (epoch %d)\n", 
        checkpoint.Summary.SequenceNumber,
        checkpoint.Summary.Epoch)
    
    for _, tx := range checkpoint.Transactions {
        // Process output objects
        for _, obj := range tx.OutputObjects {
            if obj.Data.Type == 0 { // Move object
                moveObj := obj.Data.MoveObject
                
                // Extract prefix for sharding
                prefix := moveObj.HexPrefix()
                
                // Publish to NATS
                subject := fmt.Sprintf("sui.objects.%s", prefix)
                objBytes := bcs.Marshal(obj)
                
                js.Publish(subject, objBytes)
                
                fmt.Printf("  Object: %s → %s\n",
                    hex.EncodeToString(moveObj.ID()[:]),
                    subject)
            }
        }
    }
    
    return nil
}
```

---

## Common Patterns

### 1. Extract All Coins

```go
func ExtractCoins(obj *Object) ([]Coin, error) {
    if obj.Data.Type != 0 { // Not a Move object
        return nil, nil
    }
    
    moveObj := obj.Data.MoveObject
    if !moveObj.Type.IsCoin() {
        return nil, nil
    }
    
    // Decode coin contents
    decoder := bcs.NewDecoder(moveObj.Contents)
    
    // Skip ObjectID (first 32 bytes)
    decoder.ReadBytes(32)
    
    // Read balance (u64)
    balance, err := decoder.ReadU64()
    if err != nil {
        return nil, err
    }
    
    coin := Coin{
        ID:      moveObj.ID(),
        Balance: balance,
        Type:    moveObj.Type.CoinType(),
    }
    
    return []Coin{coin}, nil
}
```

### 2. Filter by Owner

```go
func FilterByOwner(objects []*Object, owner SuiAddress) []*Object {
    var filtered []*Object
    
    for _, obj := range objects {
        if obj.Owner.Type == 0 { // AddressOwner
            if *obj.Owner.Address == owner {
                filtered = append(filtered, obj)
            }
        }
    }
    
    return filtered
}
```

### 3. Hex-Prefix Routing

```go
func RouteToShard(objectID ObjectID, numShards int) int {
    // Use first byte for routing
    firstByte := objectID[0]
    
    // Map 0x00-0xFF to shard 0-(numShards-1)
    return int(firstByte) * numShards / 256
}

// Alternative: use first 2 hex chars (256 buckets)
func GetHexBucket(objectID ObjectID) string {
    return fmt.Sprintf("%02x", objectID[0])
}
```

---

## Quick Reference

### Object Fields
```
Object:
  ├─ data.move_object.type_          → Object type (Coin, NFT, etc.)
  ├─ data.move_object.contents[0:32] → ObjectID
  ├─ data.move_object.version        → Version number
  ├─ owner                           → Who owns it
  └─ previous_transaction            → Last tx that modified it
```

### Owner Types
```
0x00 → AddressOwner (32 bytes)
0x01 → ObjectOwner (32 bytes)
0x02 → Shared (u64)
0x03 → Immutable
0x04 → ConsensusAddressOwner (u64 + 32 bytes)
```

### Type Tag
```
0x07 → Struct
  ├─ address (32 bytes)
  ├─ module (string)
  ├─ name (string)
  └─ type_params (Vec<TypeTag>)
```

### Checkpoint Flow
```
1. Receive VerifiedCheckpoint from StateSync
2. Get sequence_number
3. Fetch full contents from checkpoint_store
4. Iterate over transactions
5. For each output_object:
   - Extract ObjectID (first 32 bytes of contents)
   - Get hex prefix (first 2 hex chars)
   - Serialize to BCS
   - Publish to NATS: sui.objects.{prefix}
```

---

## Testing

### Verify BCS Encoding

```go
func TestBCSRoundTrip(t *testing.T) {
    // Create test object
    obj := &Object{
        Data: Data{
            Type: 0,
            MoveObject: &MoveObject{
                Type: StructTag{
                    Address: [32]byte{0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,2},
                    Module: "coin",
                    Name: "Coin",
                },
                HasPublicTransfer: true,
                Version: 1,
                Contents: make([]byte, 32),
            },
        },
        Owner: Owner{
            Type: 0,
            Address: &SuiAddress{},
        },
    }
    
    // Serialize
    encoded := bcs.Marshal(obj)
    
    // Deserialize
    decoded, err := DecodeObject(encoded)
    require.NoError(t, err)
    
    // Verify
    assert.Equal(t, obj.Data.MoveObject.Version, decoded.Data.MoveObject.Version)
}
```

---

## Resources

- **BCS Spec:** https://github.com/diem/bcs
- **Sui Types:** `crates/sui-types/src/`
- **Go BCS Library:** https://github.com/fardream/go-bcs
- **Rust BCS Library:** https://github.com/diem/bcs

---

**This reference covers the complete BCS encoding format for Sui objects. Use it to build robust deserialization in your Go shards!** 🚀
