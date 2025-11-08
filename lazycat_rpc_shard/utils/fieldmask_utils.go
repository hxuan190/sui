package utils

import (
	"fmt"
	"strings"

	"github.com/hxuan190/guppy_rpc/dto"
	pb "github.com/hxuan190/guppy_rpc/proto/sui/rpc/v2"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

type FieldMaskFilter struct {
	paths map[string]bool
}

func NewFieldMaskFilter(mask *fieldmaskpb.FieldMask) *FieldMaskFilter {
	if mask == nil || len(mask.Paths) == 0 {
		return &FieldMaskFilter{paths: nil}
	}

	paths := make(map[string]bool, len(mask.Paths))
	for _, path := range mask.Paths {
		paths[path] = true
	}

	return &FieldMaskFilter{paths: paths}
}

func (f *FieldMaskFilter) ShouldInclude(field string) bool {
	if f.paths == nil {
		return true
	}
	return f.paths[field]
}

func (f *FieldMaskFilter) IsEmpty() bool {
	return len(f.paths) == 0
}

func (f *FieldMaskFilter) HasAny(fields ...string) bool {
	if f.paths == nil {
		return true
	}
	for _, field := range fields {
		if f.paths[field] {
			return true
		}
	}
	return false
}

func ApplyFieldMaskToObject(obj *pb.Object, mask *fieldmaskpb.FieldMask) *pb.Object {
	if mask == nil || len(mask.Paths) == 0 {
		return obj
	}

	filter := NewFieldMaskFilter(mask)
	filtered := &pb.Object{}

	if filter.ShouldInclude("object_id") {
		filtered.ObjectId = obj.ObjectId
	}
	if filter.ShouldInclude("version") {
		filtered.Version = obj.Version
	}
	if filter.ShouldInclude("digest") {
		filtered.Digest = obj.Digest
	}
	if filter.ShouldInclude("owner") {
		filtered.Owner = obj.Owner
	}
	if filter.ShouldInclude("object_type") {
		filtered.ObjectType = obj.ObjectType
	}
	if filter.ShouldInclude("has_public_transfer") {
		filtered.HasPublicTransfer = obj.HasPublicTransfer
	}
	if filter.ShouldInclude("contents") {
		filtered.Contents = obj.Contents
	}
	if filter.ShouldInclude("package") {
		filtered.Package = obj.Package
	}
	if filter.ShouldInclude("previous_transaction") {
		filtered.PreviousTransaction = obj.PreviousTransaction
	}
	if filter.ShouldInclude("storage_rebate") {
		filtered.StorageRebate = obj.StorageRebate
	}
	if filter.ShouldInclude("json") {
		filtered.Json = obj.Json
	}
	if filter.ShouldInclude("balance") {
		filtered.Balance = obj.Balance
	}
	if filter.ShouldInclude("bcs") {
		filtered.Bcs = obj.Bcs
	}

	return filtered
}

func ApplyFieldMaskToDynamicField(field *pb.DynamicField, mask *fieldmaskpb.FieldMask) *pb.DynamicField {
	if mask == nil || len(mask.Paths) == 0 {
		return field
	}

	filter := NewFieldMaskFilter(mask)
	filtered := &pb.DynamicField{}

	if filter.ShouldInclude("kind") {
		filtered.Kind = field.Kind
	}
	if filter.ShouldInclude("parent") {
		filtered.Parent = field.Parent
	}
	if filter.ShouldInclude("field_id") {
		filtered.FieldId = field.FieldId
	}
	if filter.ShouldInclude("field_object") {
		filtered.FieldObject = field.FieldObject
	}
	if filter.ShouldInclude("name") {
		filtered.Name = field.Name
	}
	if filter.ShouldInclude("value") {
		filtered.Value = field.Value
	}
	if filter.ShouldInclude("value_type") {
		filtered.ValueType = field.ValueType
	}
	if filter.ShouldInclude("child_id") {
		filtered.ChildId = field.ChildId
	}
	if filter.ShouldInclude("child_object") {
		filtered.ChildObject = field.ChildObject
	}

	return filtered
}

func FieldMaskToDataOptions(mask *fieldmaskpb.FieldMask) *dto.SuiObjectDataOptions {
	if mask == nil || len(mask.Paths) == 0 {
		return dto.DefaultSuiObjectDataOptions()
	}

	filter := NewFieldMaskFilter(mask)
	return &dto.SuiObjectDataOptions{
		ShowType:                filter.ShouldInclude("object_type"),
		ShowOwner:               filter.ShouldInclude("owner"),
		ShowPreviousTransaction: filter.ShouldInclude("previous_transaction"),
		ShowDisplay:             filter.ShouldInclude("json"),
		ShowContent:             filter.ShouldInclude("contents") || filter.ShouldInclude("json"),
		ShowBcs:                 filter.ShouldInclude("bcs"),
		ShowStorageRebate:       filter.ShouldInclude("storage_rebate"),
	}
}

func DataOptionsToFieldMask(options *dto.SuiObjectDataOptions) *fieldmaskpb.FieldMask {
	if options == nil {
		return nil
	}

	var paths []string

	paths = append(paths, "object_id", "version", "digest")

	if options.ShowType {
		paths = append(paths, "object_type")
	}
	if options.ShowOwner {
		paths = append(paths, "owner")
	}
	if options.ShowPreviousTransaction {
		paths = append(paths, "previous_transaction")
	}
	if options.ShowDisplay {
		paths = append(paths, "json")
	}
	if options.ShowContent {
		paths = append(paths, "contents", "json")
	}
	if options.ShowBcs {
		paths = append(paths, "bcs")
	}
	if options.ShowStorageRebate {
		paths = append(paths, "storage_rebate")
	}

	return &fieldmaskpb.FieldMask{Paths: paths}
}

func ValidateFieldMask(mask *fieldmaskpb.FieldMask) error {
	if mask == nil {
		return nil
	}

	validFields := map[string]bool{
		"object_id":            true,
		"version":              true,
		"digest":               true,
		"owner":                true,
		"object_type":          true,
		"has_public_transfer":  true,
		"contents":             true,
		"package":              true,
		"previous_transaction": true,
		"storage_rebate":       true,
		"json":                 true,
		"balance":              true,
		"bcs":                  true,
	}

	for _, path := range mask.Paths {
		if !validFields[path] {
			return fmt.Errorf("invalid field path: %s", path)
		}
	}

	return nil
}

func MergeFieldMasks(masks ...*fieldmaskpb.FieldMask) *fieldmaskpb.FieldMask {
	pathSet := make(map[string]bool)

	for _, mask := range masks {
		if mask == nil {
			continue
		}
		for _, path := range mask.Paths {
			pathSet[path] = true
		}
	}

	if len(pathSet) == 0 {
		return nil
	}

	paths := make([]string, 0, len(pathSet))
	for path := range pathSet {
		paths = append(paths, path)
	}

	return &fieldmaskpb.FieldMask{Paths: paths}
}

func DefaultFieldMask() *fieldmaskpb.FieldMask {
	return &fieldmaskpb.FieldMask{
		Paths: []string{"object_id", "version", "digest"},
	}
}

func FullFieldMask() *fieldmaskpb.FieldMask {
	return &fieldmaskpb.FieldMask{
		Paths: []string{
			"object_id",
			"version",
			"digest",
			"owner",
			"object_type",
			"has_public_transfer",
			"contents",
			"package",
			"previous_transaction",
			"storage_rebate",
			"json",
			"balance",
			"bcs",
		},
	}
}

func ParseFieldMaskString(s string) (*fieldmaskpb.FieldMask, error) {
	if s == "" {
		return DefaultFieldMask(), nil
	}

	paths := strings.Split(s, ",")
	for i, path := range paths {
		paths[i] = strings.TrimSpace(path)
	}

	mask := &fieldmaskpb.FieldMask{Paths: paths}
	if err := ValidateFieldMask(mask); err != nil {
		return nil, err
	}

	return mask, nil
}

func FieldMaskToString(mask *fieldmaskpb.FieldMask) string {
	if mask == nil || len(mask.Paths) == 0 {
		return ""
	}
	return strings.Join(mask.Paths, ",")
}

func ApplyFieldMaskToCheckpoint(checkpoint *pb.Checkpoint, mask *fieldmaskpb.FieldMask) *pb.Checkpoint {
	if mask == nil || len(mask.Paths) == 0 {
		return checkpoint
	}

	filter := NewFieldMaskFilter(mask)
	filtered := &pb.Checkpoint{}

	if filter.ShouldInclude("sequence_number") {
		filtered.SequenceNumber = checkpoint.SequenceNumber
	}
	if filter.ShouldInclude("digest") {
		filtered.Digest = checkpoint.Digest
	}
	if filter.ShouldInclude("summary") {
		filtered.Summary = checkpoint.Summary
	}
	if filter.ShouldInclude("signature") {
		filtered.Signature = checkpoint.Signature
	}
	if filter.ShouldInclude("contents") {
		filtered.Contents = checkpoint.Contents
	}
	if filter.ShouldInclude("transactions") {
		filtered.Transactions = checkpoint.Transactions
	}
	if filter.ShouldInclude("objects") {
		filtered.Objects = checkpoint.Objects
	}

	return filtered
}

func ApplyFieldMaskToEpoch(epoch *pb.Epoch, mask *fieldmaskpb.FieldMask) *pb.Epoch {
	if mask == nil || len(mask.Paths) == 0 {
		return epoch
	}

	filter := NewFieldMaskFilter(mask)
	filtered := &pb.Epoch{}

	if filter.ShouldInclude("epoch") {
		filtered.Epoch = epoch.Epoch
	}
	if filter.ShouldInclude("committee") {
		filtered.Committee = epoch.Committee
	}
	if filter.ShouldInclude("system_state") {
		filtered.SystemState = epoch.SystemState
	}
	if filter.ShouldInclude("first_checkpoint") {
		filtered.FirstCheckpoint = epoch.FirstCheckpoint
	}
	if filter.ShouldInclude("last_checkpoint") {
		filtered.LastCheckpoint = epoch.LastCheckpoint
	}
	if filter.ShouldInclude("start") {
		filtered.Start = epoch.Start
	}
	if filter.ShouldInclude("end") {
		filtered.End = epoch.End
	}
	if filter.ShouldInclude("reference_gas_price") {
		filtered.ReferenceGasPrice = epoch.ReferenceGasPrice
	}
	if filter.ShouldInclude("protocol_config") {
		filtered.ProtocolConfig = epoch.ProtocolConfig
	}

	return filtered
}

func ApplyFieldMaskToExecutedTransaction(tx *pb.ExecutedTransaction, mask *fieldmaskpb.FieldMask) *pb.ExecutedTransaction {
	if mask == nil || len(mask.Paths) == 0 {
		return tx
	}

	filter := NewFieldMaskFilter(mask)
	filtered := &pb.ExecutedTransaction{}

	if filter.ShouldInclude("digest") {
		filtered.Digest = tx.Digest
	}
	if filter.ShouldInclude("transaction") {
		filtered.Transaction = tx.Transaction
	}
	if filter.ShouldInclude("signatures") {
		filtered.Signatures = tx.Signatures
	}
	if filter.ShouldInclude("effects") {
		filtered.Effects = tx.Effects
	}
	if filter.ShouldInclude("events") {
		filtered.Events = tx.Events
	}
	if filter.ShouldInclude("checkpoint") {
		filtered.Checkpoint = tx.Checkpoint
	}
	if filter.ShouldInclude("timestamp") {
		filtered.Timestamp = tx.Timestamp
	}
	if filter.ShouldInclude("balance_changes") {
		filtered.BalanceChanges = tx.BalanceChanges
	}
	if filter.ShouldInclude("objects") {
		filtered.Objects = tx.Objects
	}

	return filtered
}
