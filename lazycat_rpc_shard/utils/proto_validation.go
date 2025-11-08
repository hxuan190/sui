package utils

import (
	"fmt"
	"regexp"

	pb "github.com/hxuan190/guppy_rpc/proto/sui/rpc/v2"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

var (
	protoObjectIDRegex = regexp.MustCompile(`^0x[a-fA-F0-9]{64}$`)
	protoAddressRegex  = regexp.MustCompile(`^0x[a-fA-F0-9]{64}$`)
	protoDigestRegex   = regexp.MustCompile(`^[A-Za-z0-9+/]{43}=$`)
)

func ValidateProtoObjectID(objectID string) error {
	if objectID == "" {
		return fmt.Errorf("object_id is required")
	}
	if !protoObjectIDRegex.MatchString(objectID) {
		return fmt.Errorf("invalid object_id format: %s", objectID)
	}
	return nil
}

func ValidateProtoAddress(address string) error {
	if address == "" {
		return fmt.Errorf("address is required")
	}
	if !protoAddressRegex.MatchString(address) {
		return fmt.Errorf("invalid address format: %s", address)
	}
	return nil
}

func ValidateProtoDigest(digest string) error {
	if digest == "" {
		return fmt.Errorf("digest is required")
	}
	if !protoDigestRegex.MatchString(digest) {
		return fmt.Errorf("invalid digest format: %s", digest)
	}
	return nil
}

func ValidateGetObjectRequest(req *pb.GetObjectRequest) error {
	if req == nil {
		return fmt.Errorf("request is nil")
	}

	objectID := req.GetObjectId()
	if err := ValidateProtoObjectID(objectID); err != nil {
		return err
	}

	if req.ReadMask != nil {
		if err := ValidateFieldMask(req.ReadMask); err != nil {
			return fmt.Errorf("invalid read_mask: %w", err)
		}
	}

	return nil
}

func ValidateBatchGetObjectsRequest(req *pb.BatchGetObjectsRequest) error {
	if req == nil {
		return fmt.Errorf("request is nil")
	}

	if len(req.Requests) > 1000 {
		return fmt.Errorf("too many requests: %d (max 1000)", len(req.Requests))
	}

	for i, r := range req.Requests {
		if err := ValidateGetObjectRequest(r); err != nil {
			return fmt.Errorf("request[%d]: %w", i, err)
		}
	}

	if req.ReadMask != nil {
		if err := ValidateFieldMask(req.ReadMask); err != nil {
			return fmt.Errorf("invalid read_mask: %w", err)
		}
	}

	return nil
}

func ValidateListOwnedObjectsRequest(req *pb.ListOwnedObjectsRequest) error {
	if req == nil {
		return fmt.Errorf("request is nil")
	}

	owner := req.GetOwner()
	if err := ValidateProtoAddress(owner); err != nil {
		return fmt.Errorf("invalid owner: %w", err)
	}

	if req.PageSize != nil {
		pageSize := req.GetPageSize()
		if pageSize == 0 {
			return fmt.Errorf("page_size must be greater than 0")
		}
		if pageSize > 1000 {
			return fmt.Errorf("page_size too large: %d (max 1000)", pageSize)
		}
	}

	if req.ReadMask != nil {
		if err := ValidateFieldMask(req.ReadMask); err != nil {
			return fmt.Errorf("invalid read_mask: %w", err)
		}
	}

	return nil
}

func ValidateGetBalanceRequest(req *pb.GetBalanceRequest) error {
	if req == nil {
		return fmt.Errorf("request is nil")
	}

	owner := req.GetOwner()
	if err := ValidateProtoAddress(owner); err != nil {
		return fmt.Errorf("invalid owner: %w", err)
	}

	coinType := req.GetCoinType()
	if coinType == "" {
		return fmt.Errorf("coin_type is required")
	}

	return nil
}

func ValidateListBalancesRequest(req *pb.ListBalancesRequest) error {
	if req == nil {
		return fmt.Errorf("request is nil")
	}

	owner := req.GetOwner()
	if err := ValidateProtoAddress(owner); err != nil {
		return fmt.Errorf("invalid owner: %w", err)
	}

	return nil
}

func ValidateGetCoinInfoRequest(req *pb.GetCoinInfoRequest) error {
	if req == nil {
		return fmt.Errorf("request is nil")
	}

	coinType := req.GetCoinType()
	if coinType == "" {
		return fmt.Errorf("coin_type is required")
	}

	return nil
}

func ValidateListDynamicFieldsRequest(req *pb.ListDynamicFieldsRequest) error {
	if req == nil {
		return fmt.Errorf("request is nil")
	}

	parentId := req.GetParent()
	if err := ValidateProtoObjectID(parentId); err != nil {
		return fmt.Errorf("invalid parent_id: %w", err)
	}

	if req.PageSize != nil {
		pageSize := req.GetPageSize()
		if pageSize == 0 {
			return fmt.Errorf("page_size must be greater than 0")
		}
		if pageSize > 1000 {
			return fmt.Errorf("page_size too large: %d (max 1000)", pageSize)
		}
	}

	if req.ReadMask != nil {
		if err := ValidateDynamicFieldMask(req.ReadMask); err != nil {
			return fmt.Errorf("invalid read_mask: %w", err)
		}
	}

	return nil
}

func ValidateDynamicFieldMask(mask *fieldmaskpb.FieldMask) error {
	if mask == nil {
		return nil
	}

	validFields := map[string]bool{
		"kind":         true,
		"parent":       true,
		"field_id":     true,
		"field_object": true,
		"name":         true,
		"value":        true,
		"value_type":   true,
		"child_id":     true,
		"child_object": true,
	}

	for _, path := range mask.Paths {
		if !validFields[path] {
			return fmt.Errorf("invalid field path: %s", path)
		}
	}

	return nil
}

func ValidateGetTransactionRequest(req *pb.GetTransactionRequest) error {
	if req == nil {
		return fmt.Errorf("request is nil")
	}

	digest := req.GetDigest()
	if digest == "" {
		return fmt.Errorf("digest is required")
	}

	if req.ReadMask != nil {
		if err := ValidateFieldMask(req.ReadMask); err != nil {
			return fmt.Errorf("invalid read_mask: %w", err)
		}
	}

	return nil
}

func ValidateBatchGetTransactionsRequest(req *pb.BatchGetTransactionsRequest) error {
	if req == nil {
		return fmt.Errorf("request is nil")
	}

	if len(req.Digests) == 0 {
		return fmt.Errorf("digests is empty")
	}

	if len(req.Digests) > 1000 {
		return fmt.Errorf("too many digests: %d (max 1000)", len(req.Digests))
	}

	for i, digest := range req.Digests {
		if digest == "" {
			return fmt.Errorf("digest[%d] is empty", i)
		}
	}

	if req.ReadMask != nil {
		if err := ValidateFieldMask(req.ReadMask); err != nil {
			return fmt.Errorf("invalid read_mask: %w", err)
		}
	}

	return nil
}

func ValidateGetCheckpointRequest(req *pb.GetCheckpointRequest) error {
	if req == nil {
		return fmt.Errorf("request is nil")
	}

	if req.ReadMask != nil {
		if err := ValidateFieldMask(req.ReadMask); err != nil {
			return fmt.Errorf("invalid read_mask: %w", err)
		}
	}

	return nil
}

func ValidateGetEpochRequest(req *pb.GetEpochRequest) error {
	if req == nil {
		return fmt.Errorf("request is nil")
	}

	if req.ReadMask != nil {
		if err := ValidateFieldMask(req.ReadMask); err != nil {
			return fmt.Errorf("invalid read_mask: %w", err)
		}
	}

	return nil
}

func NormalizeObjectID(objectID string) string {
	if len(objectID) < 66 {
		return fmt.Sprintf("0x%064s", objectID[2:])
	}
	return objectID
}

func NormalizeAddress(address string) string {
	if len(address) < 66 {
		return fmt.Sprintf("0x%064s", address[2:])
	}
	return address
}

func ValidateExecuteTransactionRequest(req *pb.ExecuteTransactionRequest) error {
	if req == nil {
		return fmt.Errorf("request is nil")
	}

	if req.Transaction == nil {
		return fmt.Errorf("transaction is required")
	}

	if len(req.Signatures) == 0 {
		return fmt.Errorf("at least one signature is required")
	}

	if req.ReadMask != nil {
		if err := ValidateFieldMask(req.ReadMask); err != nil {
			return fmt.Errorf("invalid read_mask: %w", err)
		}
	}

	return nil
}

func ValidateSimulateTransactionRequest(req *pb.SimulateTransactionRequest) error {
	if req == nil {
		return fmt.Errorf("request is nil")
	}

	if req.Transaction == nil {
		return fmt.Errorf("transaction is required")
	}

	if req.ReadMask != nil {
		if err := ValidateFieldMask(req.ReadMask); err != nil {
			return fmt.Errorf("invalid read_mask: %w", err)
		}
	}

	return nil
}
