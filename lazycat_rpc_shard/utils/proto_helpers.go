package utils

import (
	"fmt"

	pb "github.com/hxuan190/guppy_rpc/proto/sui/rpc/v2"
	"google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

func NewObjectNotFoundError(objectID string) error {
	return grpcstatus.Errorf(codes.NotFound, "object not found: %s", objectID)
}

func NewInvalidArgumentError(field string, reason string) error {
	return grpcstatus.Errorf(codes.InvalidArgument, "invalid %s: %s", field, reason)
}

func NewProtoInternalError(message string) error {
	return grpcstatus.Errorf(codes.Internal, "internal error: %s", message)
}

func NewUnavailableError(message string) error {
	return grpcstatus.Errorf(codes.Unavailable, "service unavailable: %s", message)
}

func WrapError(err error, message string) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", message, err)
}

func IsNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	st, ok := grpcstatus.FromError(err)
	return ok && st.Code() == codes.NotFound
}

func IsInvalidArgumentError(err error) bool {
	if err == nil {
		return false
	}
	st, ok := grpcstatus.FromError(err)
	return ok && st.Code() == codes.InvalidArgument
}

func NewErrorStatus(code int32, message string) *status.Status {
	return &status.Status{
		Code:    code,
		Message: message,
	}
}

func NewObjectNotFoundStatus(objectID string) *status.Status {
	return &status.Status{
		Code:    5,
		Message: fmt.Sprintf("object not found: %s", objectID),
	}
}

func NewInvalidArgumentStatus(field string, reason string) *status.Status {
	return &status.Status{
		Code:    3,
		Message: fmt.Sprintf("invalid %s: %s", field, reason),
	}
}

func NewInternalErrorStatus(message string) *status.Status {
	return &status.Status{
		Code:    13,
		Message: fmt.Sprintf("internal error: %s", message),
	}
}

func ErrorToStatus(err error) *status.Status {
	if err == nil {
		return nil
	}

	st, ok := grpcstatus.FromError(err)
	if !ok {
		return &status.Status{
			Code:    13,
			Message: err.Error(),
		}
	}

	return &status.Status{
		Code:    int32(st.Code()),
		Message: st.Message(),
	}
}

func StringPtr(s string) *string {
	return &s
}

func Uint64Ptr(u uint64) *uint64 {
	return &u
}

func BoolPtr(b bool) *bool {
	return &b
}

func GetStringValue(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func GetUint64Value(u *uint64) uint64 {
	if u == nil {
		return 0
	}
	return *u
}

func GetBoolValue(b *bool) bool {
	if b == nil {
		return false
	}
	return *b
}

func MergeGetObjectRequests(reqs []*pb.GetObjectRequest, globalMask *fieldmaskpb.FieldMask) []*pb.GetObjectRequest {
	merged := make([]*pb.GetObjectRequest, len(reqs))
	for i, req := range reqs {
		merged[i] = &pb.GetObjectRequest{
			ObjectId: req.ObjectId,
			Version:  req.Version,
			ReadMask: MergeFieldMasks(req.ReadMask, globalMask),
		}
	}
	return merged
}

func GroupObjectsByPrefix(objectIDs []string) map[string][]string {
	groups := make(map[string][]string)
	for _, objectID := range objectIDs {
		prefix, err := ExtractHexPrefix(objectID)
		if err != nil {
			continue
		}
		groups[prefix] = append(groups[prefix], objectID)
	}
	return groups
}

func DefaultPageSize() uint32 {
	return 50
}

func MaxPageSize() uint32 {
	return 1000
}

func ValidatePageSize(pageSize uint32) uint32 {
	if pageSize == 0 {
		return DefaultPageSize()
	}
	if pageSize > MaxPageSize() {
		return MaxPageSize()
	}
	return pageSize
}

func BuildPageToken(lastObjectID string, lastVersion uint64) string {
	return EncodePageToken(lastObjectID, lastVersion)
}

func ParsePageToken(token string) (string, uint64, error) {
	if token == "" {
		return "", 0, nil
	}
	return DecodePageToken(token)
}
