package utils

import (
	"encoding/base64"
	"fmt"

	"github.com/hxuan190/guppy_rpc/dto"
	pb "github.com/hxuan190/guppy_rpc/proto/sui/rpc/v2"
	"google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

func ProtoObjectToDTO(protoObj *pb.Object) (*dto.SuiObject, error) {
	if protoObj == nil {
		return dto.NewNotFoundObject(), nil
	}

	objData := &dto.ObjectData{
		ObjectID: protoObj.GetObjectId(),
		Version:  protoObj.GetVersion(),
		Digest:   protoObj.GetDigest(),
		Type:     protoObj.GetObjectType(),
	}

	if protoObj.Owner != nil {
		owner, err := ProtoOwnerToDTO(protoObj.Owner)
		if err != nil {
			return nil, fmt.Errorf("convert owner: %w", err)
		}
		objData.Owner = owner
	}

	if protoObj.PreviousTransaction != nil {
		objData.PreviousTransaction = *protoObj.PreviousTransaction
	}

	if protoObj.StorageRebate != nil {
		objData.StorageRebate = *protoObj.StorageRebate
	}

	if protoObj.Json != nil {
		content, err := structpbToMap(protoObj.Json)
		if err != nil {
			return nil, fmt.Errorf("convert json: %w", err)
		}
		objData.Content = content
	}

	if protoObj.Bcs != nil && protoObj.Bcs.Value != nil {
		objData.BcsBytes = protoObj.Bcs.Value
	}

	return &dto.SuiObject{
		Status: dto.ObjectStatusExists,
		Data:   objData,
	}, nil
}

func DTOObjectToProto(dtoObj *dto.SuiObject) (*pb.Object, error) {
	if dtoObj == nil || dtoObj.Data == nil {
		return nil, nil
	}

	data := dtoObj.Data
	protoObj := &pb.Object{
		ObjectId:   &data.ObjectID,
		Version:    &data.Version,
		Digest:     &data.Digest,
		ObjectType: &data.Type,
	}

	owner, err := DTOOwnerToProto(data.Owner)
	if err != nil {
		return nil, fmt.Errorf("convert owner: %w", err)
	}
	protoObj.Owner = owner

	if data.PreviousTransaction != "" {
		protoObj.PreviousTransaction = &data.PreviousTransaction
	}

	if data.StorageRebate > 0 {
		protoObj.StorageRebate = &data.StorageRebate
	}

	if len(data.Content) > 0 {
		jsonValue, err := mapToStructpb(data.Content)
		if err != nil {
			return nil, fmt.Errorf("convert content: %w", err)
		}
		protoObj.Json = jsonValue
	}

	if len(data.BcsBytes) > 0 {
		protoObj.Bcs = &pb.Bcs{Value: data.BcsBytes}
	}

	return protoObj, nil
}

func ProtoOwnerToDTO(protoOwner *pb.Owner) (dto.Owner, error) {
	if protoOwner == nil {
		return dto.Owner{}, fmt.Errorf("owner is nil")
	}

	kind := protoOwner.GetKind()
	switch kind {
	case pb.Owner_ADDRESS:
		return dto.NewAddressOwner(protoOwner.GetAddress()), nil
	case pb.Owner_OBJECT:
		return dto.NewObjectOwner(protoOwner.GetAddress()), nil
	case pb.Owner_SHARED:
		return dto.NewSharedOwner(protoOwner.GetVersion()), nil
	case pb.Owner_IMMUTABLE:
		return dto.NewImmutableOwner(), nil
	default:
		return dto.Owner{}, fmt.Errorf("unknown owner kind: %v", kind)
	}
}

func DTOOwnerToProto(dtoOwner dto.Owner) (*pb.Owner, error) {
	switch dtoOwner.Type {
	case "AddressOwner":
		kind := pb.Owner_ADDRESS
		address := dtoOwner.GetAddress()
		return &pb.Owner{
			Kind:    &kind,
			Address: &address,
		}, nil
	case "ObjectOwner":
		kind := pb.Owner_OBJECT
		objectID := dtoOwner.GetObjectID()
		return &pb.Owner{
			Kind:    &kind,
			Address: &objectID,
		}, nil
	case "Shared":
		kind := pb.Owner_SHARED
		version := dtoOwner.GetInitialSharedVersion()
		return &pb.Owner{
			Kind:    &kind,
			Version: &version,
		}, nil
	case "Immutable":
		kind := pb.Owner_IMMUTABLE
		return &pb.Owner{
			Kind: &kind,
		}, nil
	default:
		return nil, fmt.Errorf("unknown owner type: %s", dtoOwner.Type)
	}
}

func ProtoObjectsToDTO(protoObjs []*pb.Object) ([]*dto.SuiObject, error) {
	dtoObjs := make([]*dto.SuiObject, 0, len(protoObjs))
	for _, protoObj := range protoObjs {
		dtoObj, err := ProtoObjectToDTO(protoObj)
		if err != nil {
			return nil, err
		}
		dtoObjs = append(dtoObjs, dtoObj)
	}
	return dtoObjs, nil
}

func DTOObjectsToProto(dtoObjs []*dto.SuiObject) ([]*pb.Object, error) {
	protoObjs := make([]*pb.Object, 0, len(dtoObjs))
	for _, dtoObj := range dtoObjs {
		protoObj, err := DTOObjectToProto(dtoObj)
		if err != nil {
			return nil, err
		}
		if protoObj != nil {
			protoObjs = append(protoObjs, protoObj)
		}
	}
	return protoObjs, nil
}

func ProtoGetObjectResultToDTO(result *pb.GetObjectResult) (*dto.SuiObject, error) {
	if result == nil {
		return dto.NewNotFoundObject(), nil
	}

	switch v := result.Result.(type) {
	case *pb.GetObjectResult_Object:
		return ProtoObjectToDTO(v.Object)
	case *pb.GetObjectResult_Error:
		obj := dto.NewNotFoundObject()
		if v.Error != nil {
			obj.Error = v.Error.Message
		}
		return obj, nil
	default:
		return dto.NewNotFoundObject(), nil
	}
}

func DTOObjectToGetObjectResult(dtoObj *dto.SuiObject) (*pb.GetObjectResult, error) {
	if dtoObj == nil || dtoObj.NotFound() {
		return &pb.GetObjectResult{
			Result: &pb.GetObjectResult_Error{
				Error: &status.Status{
					Code:    5,
					Message: "object not found",
				},
			},
		}, nil
	}

	if dtoObj.HasError() {
		return &pb.GetObjectResult{
			Result: &pb.GetObjectResult_Error{
				Error: &status.Status{
					Code:    13,
					Message: dtoObj.Error,
				},
			},
		}, nil
	}

	protoObj, err := DTOObjectToProto(dtoObj)
	if err != nil {
		return nil, err
	}

	return &pb.GetObjectResult{
		Result: &pb.GetObjectResult_Object{
			Object: protoObj,
		},
	}, nil
}

func structpbToMap(value *structpb.Value) (map[string]interface{}, error) {
	if value == nil {
		return nil, nil
	}

	switch v := value.Kind.(type) {
	case *structpb.Value_StructValue:
		return v.StructValue.AsMap(), nil
	default:
		return nil, fmt.Errorf("expected struct value, got %T", v)
	}
}

func mapToStructpb(m map[string]interface{}) (*structpb.Value, error) {
	s, err := structpb.NewStruct(m)
	if err != nil {
		return nil, err
	}
	return structpb.NewStructValue(s), nil
}

func EncodeCursor(objectID string, version uint64) string {
	cursor := dto.NewCursor(objectID, version)
	encoded, _ := cursor.Encode()
	return encoded
}

func DecodeCursor(encoded string) (string, uint64, error) {
	cursor, err := dto.DecodeCursor(encoded)
	if err != nil {
		return "", 0, err
	}
	return cursor.ObjectID, cursor.Version, nil
}

func EncodePageToken(objectID string, version uint64) string {
	return base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%d", objectID, version)))
}

func DecodePageToken(token string) (string, uint64, error) {
	decoded, err := base64.StdEncoding.DecodeString(token)
	if err != nil {
		return "", 0, fmt.Errorf("decode token: %w", err)
	}

	var objectID string
	var version uint64
	_, err = fmt.Sscanf(string(decoded), "%s:%d", &objectID, &version)
	if err != nil {
		return "", 0, fmt.Errorf("parse token: %w", err)
	}

	return objectID, version, nil
}
