package services

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	commonCtx "github.com/alphabatem/common/context"
	pb "github.com/hxuan190/guppy_rpc/proto/sui/rpc/v2"
	"github.com/hxuan190/guppy_rpc/utils"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	NAME_SERVICE_SVC = "name_service_svc"
	SUINS_REGISTRY   = "0x6e0ddefc0ad98889c04bab9639e512c21766c5e6366f89e696956d9be6952871"

	// Cache settings
	maxCacheSize = 10000
	cacheTTL     = 5 * time.Minute
)

// cacheEntry holds a cached name record with expiration
type cacheEntry struct {
	record    *pb.NameRecord
	expiresAt time.Time
}

type NameService struct {
	commonCtx.DefaultService
	pb.UnimplementedNameServiceServer

	dealerSvc *DealerService
	stateSvc  *StateService

	// Cache for forward lookups (name -> record)
	nameCache sync.Map
	// Cache for reverse lookups (address -> record)
	addressCache sync.Map
}

func (svc *NameService) Id() string {
	return NAME_SERVICE_SVC
}

func (svc *NameService) Configure(ctx *commonCtx.Context) error {
	return svc.DefaultService.Configure(ctx)
}

func (svc *NameService) Start() error {
	svc.dealerSvc = svc.Service(DEALER_SVC).(*DealerService)
	svc.stateSvc = svc.Service(STATE_SVC).(*StateService)
	log.Info().Msg("NameService started")
	return nil
}

func (svc *NameService) Shutdown() {
	log.Info().Msg("NameService shutting down")
}

func (svc *NameService) LookupName(ctx context.Context, req *pb.LookupNameRequest) (*pb.LookupNameResponse, error) {
	if req.Name == nil || *req.Name == "" {
		return nil, status.Error(codes.InvalidArgument, "name is required")
	}

	name := *req.Name
	normalizedName := svc.normalizeSuiNSName(name)

	// Check cache first
	if cached := svc.getCachedName(normalizedName); cached != nil {
		log.Debug().Str("name", normalizedName).Msg("Name lookup cache hit")
		return &pb.LookupNameResponse{
			Record: cached,
		}, nil
	}

	record, err := svc.lookupNameRecord(ctx, normalizedName)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return &pb.LookupNameResponse{
				Record: nil,
			}, nil
		}
		return nil, err
	}

	// Cache the result
	svc.cacheNameRecord(normalizedName, record)

	return &pb.LookupNameResponse{
		Record: record,
	}, nil
}

func (svc *NameService) ReverseLookupName(ctx context.Context, req *pb.ReverseLookupNameRequest) (*pb.ReverseLookupNameResponse, error) {
	if req.Address == nil || *req.Address == "" {
		return nil, status.Error(codes.InvalidArgument, "address is required")
	}

	address := *req.Address

	if _, err := utils.ExtractHexPrefix(address); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid address format")
	}

	// Normalize address to lowercase for consistent caching
	normalizedAddr := strings.ToLower(address)

	// Check cache first
	if cached := svc.getCachedAddress(normalizedAddr); cached != nil {
		log.Debug().Str("address", normalizedAddr).Msg("Reverse lookup cache hit")
		return &pb.ReverseLookupNameResponse{
			Record: cached,
		}, nil
	}

	record, err := svc.reverseLookupNameRecord(ctx, normalizedAddr)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return &pb.ReverseLookupNameResponse{
				Record: nil,
			}, nil
		}
		return nil, err
	}

	// Cache the result
	svc.cacheAddressRecord(normalizedAddr, record)

	return &pb.ReverseLookupNameResponse{
		Record: record,
	}, nil
}

func (svc *NameService) lookupNameRecord(ctx context.Context, name string) (*pb.NameRecord, error) {
	// List all dynamic fields to find the matching name
	parent := SUINS_REGISTRY
	pageSize := uint32(1000)
	dynamicFieldReq := &pb.ListDynamicFieldsRequest{
		Parent:   &parent,
		PageSize: &pageSize,
	}

	resp, err := svc.stateSvc.ListDynamicFields(ctx, dynamicFieldReq)
	if err != nil {
		log.Error().Err(err).Str("name", name).Msg("Failed to list dynamic fields")
		return nil, status.Error(codes.Internal, "failed to lookup name")
	}

	// Find the matching dynamic field by decoding the name
	for _, field := range resp.DynamicFields {
		// Try to decode the field name from BCS
		if field.Name != nil && field.Name.Value != nil {
			fieldName := svc.decodeDomainName(field.Name.Value)
			if fieldName != "" && strings.EqualFold(fieldName, name) {
				// Parse the field value to get the NameRecord
				record, err := svc.parseNameRecordFromField(field, fieldName)
				if err != nil {
					log.Warn().Err(err).Str("name", name).Msg("Failed to parse name record")
					continue
				}
				return record, nil
			}
		}
	}

	return nil, status.Errorf(codes.NotFound, "name %s not found", name)
}

func (svc *NameService) reverseLookupNameRecord(ctx context.Context, address string) (*pb.NameRecord, error) {
	// List all dynamic fields to find names pointing to this address
	parent := SUINS_REGISTRY
	pageSize := uint32(1000)
	dynamicFieldReq := &pb.ListDynamicFieldsRequest{
		Parent:   &parent,
		PageSize: &pageSize,
	}

	resp, err := svc.stateSvc.ListDynamicFields(ctx, dynamicFieldReq)
	if err != nil {
		log.Error().Err(err).Str("address", address).Msg("Failed to list dynamic fields")
		return nil, status.Error(codes.Internal, "failed to reverse lookup name")
	}

	// Iterate through dynamic fields and check which one points to this address
	for _, field := range resp.DynamicFields {
		if field.Name != nil && field.Name.Value != nil {
			fieldName := svc.decodeDomainName(field.Name.Value)
			if fieldName == "" {
				continue
			}

			// Parse the field value to get the NameRecord
			record, err := svc.parseNameRecordFromField(field, fieldName)
			if err != nil {
				continue
			}

			// Check if this record points to the requested address
			if record.TargetAddress != nil && strings.EqualFold(*record.TargetAddress, address) {
				return record, nil
			}
		}
	}

	return nil, status.Errorf(codes.NotFound, "no name found for address %s", address)
}

func (svc *NameService) normalizeSuiNSName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimPrefix(name, "@")
	name = strings.TrimSuffix(name, ".sui")
	return strings.ToLower(name)
}

// decodeDomainName decodes a BCS-encoded domain name from dynamic field
func (svc *NameService) decodeDomainName(bcsData []byte) string {
	// SuiNS stores domain names as BCS-encoded strings
	// The format is: [ULEB128 length][string bytes]
	if len(bcsData) == 0 {
		return ""
	}

	reader := bytes.NewReader(bcsData)

	// Read ULEB128-encoded length
	length, bytesRead := svc.readULEB128(reader)
	if bytesRead == 0 || length == 0 {
		return ""
	}

	// Read the string bytes
	if int(length) > reader.Len() {
		return ""
	}

	strBytes := make([]byte, length)
	n, err := reader.Read(strBytes)
	if err != nil || n != int(length) {
		return ""
	}

	return string(strBytes)
}

// readULEB128 reads an unsigned LEB128-encoded integer
func (svc *NameService) readULEB128(reader *bytes.Reader) (uint64, int) {
	var result uint64
	var shift uint
	var bytesRead int

	for {
		b, err := reader.ReadByte()
		if err != nil {
			return 0, 0
		}
		bytesRead++

		result |= uint64(b&0x7F) << shift
		if b&0x80 == 0 {
			break
		}
		shift += 7

		if shift >= 64 {
			return 0, 0
		}
	}

	return result, bytesRead
}

// parseNameRecordFromField extracts NameRecord data from a dynamic field
func (svc *NameService) parseNameRecordFromField(field *pb.DynamicField, name string) (*pb.NameRecord, error) {
	record := &pb.NameRecord{
		Name: &name,
	}

	if field.FieldId != nil {
		record.Id = field.FieldId
	}

	// Parse the value field to extract NameRecord data
	if field.Value != nil && field.Value.Value != nil {
		// Attempt to decode the BCS value into NameRecord fields
		nameRecordData := svc.decodeNameRecordValue(field.Value.Value)
		if nameRecordData != nil {
			if nameRecordData.TargetAddress != "" {
				record.TargetAddress = &nameRecordData.TargetAddress
			}
			if nameRecordData.RegistrationNftId != "" {
				record.RegistrationNftId = &nameRecordData.RegistrationNftId
			}
			if nameRecordData.ExpirationTimestamp > 0 {
				expTime := timestamppb.New(time.UnixMilli(int64(nameRecordData.ExpirationTimestamp)))
				record.ExpirationTimestamp = expTime
			}
			if len(nameRecordData.Data) > 0 {
				record.Data = nameRecordData.Data
			}
		}
	}

	// If we have a child object (dynamic object field), try to get more details
	if field.ChildObject != nil {
		// Extract additional data from the child object's JSON representation
		if field.ChildObject.Json != nil {
			// Parse the JSON value to extract NameRecord fields
			if jsonBytes, err := json.Marshal(field.ChildObject.Json.AsInterface()); err == nil {
				svc.parseNameRecordFromJSON(record, string(jsonBytes))
			}
		}
	}

	return record, nil
}

// decodeNameRecordValue decodes BCS-encoded NameRecord value
type nameRecordData struct {
	TargetAddress       string
	RegistrationNftId   string
	ExpirationTimestamp uint64
	Data                map[string]string
}

func (svc *NameService) decodeNameRecordValue(bcsData []byte) *nameRecordData {
	// Improved BCS decoder for NameRecord structure
	// NameRecord typically contains:
	// - nft_id (ObjectID - 32 bytes)
	// - target_address (SuiAddress - 32 bytes)
	// - expiration_timestamp_ms (u64 - 8 bytes)
	// - data (map of string->string)

	if len(bcsData) < 72 {
		// Minimum size: 32 (nft_id) + 32 (target_address) + 8 (timestamp)
		return &nameRecordData{
			Data: make(map[string]string),
		}
	}

	reader := bytes.NewReader(bcsData)
	record := &nameRecordData{
		Data: make(map[string]string),
	}

	// Try to read NFT ID (32 bytes)
	nftIdBytes := make([]byte, 32)
	if n, err := reader.Read(nftIdBytes); err == nil && n == 32 {
		record.RegistrationNftId = "0x" + fmt.Sprintf("%x", nftIdBytes)
	}

	// Try to read target address (32 bytes)
	addrBytes := make([]byte, 32)
	if n, err := reader.Read(addrBytes); err == nil && n == 32 {
		record.TargetAddress = "0x" + fmt.Sprintf("%x", addrBytes)
	}

	// Try to read expiration timestamp (u64 - 8 bytes, little-endian)
	if reader.Len() >= 8 {
		var timestamp uint64
		if err := binary.Read(reader, binary.LittleEndian, &timestamp); err == nil {
			record.ExpirationTimestamp = timestamp
		}
	}

	// Additional data fields would require more complex parsing
	// For now, rely on JSON parsing from child objects

	return record
}

// parseNameRecordFromJSON extracts NameRecord fields from JSON content
func (svc *NameService) parseNameRecordFromJSON(record *pb.NameRecord, jsonStr string) {
	var data map[string]interface{}
	if err := json.Unmarshal([]byte(jsonStr), &data); err != nil {
		log.Warn().Err(err).Msg("Failed to unmarshal name record JSON")
		return
	}

	// Extract target_address
	if targetAddr, ok := data["target_address"].(string); ok && targetAddr != "" {
		record.TargetAddress = &targetAddr
	}

	// Extract nft_id
	if nftId, ok := data["nft_id"].(string); ok && nftId != "" {
		record.RegistrationNftId = &nftId
	}

	// Extract expiration_timestamp_ms
	if expMs, ok := data["expiration_timestamp_ms"].(float64); ok && expMs > 0 {
		expTime := timestamppb.New(time.UnixMilli(int64(expMs)))
		record.ExpirationTimestamp = expTime
	}

	// Extract additional data fields
	if dataFields, ok := data["data"].(map[string]interface{}); ok {
		if record.Data == nil {
			record.Data = make(map[string]string)
		}
		for k, v := range dataFields {
			if strVal, ok := v.(string); ok {
				record.Data[k] = strVal
			} else {
				record.Data[k] = fmt.Sprintf("%v", v)
			}
		}
	}
}

func timestampFromMillis(ms uint64) time.Time {
	return time.Unix(int64(ms/1000), 0)
}

// Cache helper methods

// getCachedName retrieves a cached name record
func (svc *NameService) getCachedName(name string) *pb.NameRecord {
	if val, ok := svc.nameCache.Load(name); ok {
		entry := val.(*cacheEntry)
		if time.Now().Before(entry.expiresAt) {
			return entry.record
		}
		// Expired, remove from cache
		svc.nameCache.Delete(name)
	}
	return nil
}

// cacheNameRecord caches a name record
func (svc *NameService) cacheNameRecord(name string, record *pb.NameRecord) {
	entry := &cacheEntry{
		record:    record,
		expiresAt: time.Now().Add(cacheTTL),
	}
	svc.nameCache.Store(name, entry)

	// Also cache by address if target_address is available
	if record.TargetAddress != nil && *record.TargetAddress != "" {
		svc.cacheAddressRecord(strings.ToLower(*record.TargetAddress), record)
	}
}

// getCachedAddress retrieves a cached record by address
func (svc *NameService) getCachedAddress(address string) *pb.NameRecord {
	if val, ok := svc.addressCache.Load(address); ok {
		entry := val.(*cacheEntry)
		if time.Now().Before(entry.expiresAt) {
			return entry.record
		}
		// Expired, remove from cache
		svc.addressCache.Delete(address)
	}
	return nil
}

// cacheAddressRecord caches a record by address
func (svc *NameService) cacheAddressRecord(address string, record *pb.NameRecord) {
	entry := &cacheEntry{
		record:    record,
		expiresAt: time.Now().Add(cacheTTL),
	}
	svc.addressCache.Store(address, entry)
}

// ClearCache clears all cached entries (useful for testing or maintenance)
func (svc *NameService) ClearCache() {
	svc.nameCache = sync.Map{}
	svc.addressCache = sync.Map{}
	log.Info().Msg("NameService cache cleared")
}

// GetCacheStats returns cache statistics
func (svc *NameService) GetCacheStats() map[string]int {
	nameCount := 0
	addressCount := 0

	svc.nameCache.Range(func(_, _ interface{}) bool {
		nameCount++
		return true
	})

	svc.addressCache.Range(func(_, _ interface{}) bool {
		addressCount++
		return true
	})

	return map[string]int{
		"name_cache_size":    nameCount,
		"address_cache_size": addressCount,
	}
}
