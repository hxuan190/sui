package dto

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

func ConvertBCSObjectToSuiObject(bcsObj *BCSObject) (*SuiObject, error) {
	if bcsObj.Data.Tag != 0 {
		return nil, fmt.Errorf("only Move objects are supported, got tag: %d", bcsObj.Data.Tag)
	}

	moveObj := bcsObj.Data.MoveObject
	if moveObj == nil {
		return nil, fmt.Errorf("move object is nil")
	}

	objectID := moveObj.ID()
	objectType := moveObj.Type.FullName()

	owner, err := convertBCSOwner(&bcsObj.Owner)
	if err != nil {
		return nil, fmt.Errorf("failed to convert owner: %w", err)
	}

	digest := calculateObjectDigest(bcsObj)

	objData := &ObjectData{
		ObjectID:            objectID.String(),
		Version:             moveObj.Version,
		Digest:              digest,
		Type:                objectType,
		Owner:               *owner,
		PreviousTransaction: bcsObj.PreviousTransaction.String(),
		StorageRebate:       bcsObj.StorageRebate,
		Content:             nil,
		BcsBytes:            moveObj.Contents,
	}

	return &SuiObject{
		Status: ObjectStatusExists,
		Data:   objData,
	}, nil
}

func convertBCSOwner(bcsOwner *BCSOwner) (*Owner, error) {
	switch bcsOwner.Tag {
	case 0:
		if bcsOwner.Address == nil {
			return nil, fmt.Errorf("address owner has nil address")
		}
		return &Owner{
			Type:    OwnerTypeAddress,
			Address: bcsOwner.Address.String(),
		}, nil

	case 1:
		if bcsOwner.Address == nil {
			return nil, fmt.Errorf("object owner has nil address")
		}
		return &Owner{
			Type:    OwnerTypeObject,
			Address: bcsOwner.Address.String(),
		}, nil

	case 2:
		if bcsOwner.InitialSharedVersion == nil {
			return nil, fmt.Errorf("shared owner has nil initial version")
		}
		return &Owner{
			Type:    OwnerTypeShared,
			Version: *bcsOwner.InitialSharedVersion,
		}, nil

	case 3:
		return &Owner{
			Type: OwnerTypeImmutable,
		}, nil

	case 4:
		if bcsOwner.ConsensusOwner == nil {
			return nil, fmt.Errorf("consensus owner has nil address")
		}
		return &Owner{
			Type:    OwnerTypeAddress,
			Address: bcsOwner.ConsensusOwner.String(),
		}, nil

	default:
		return nil, fmt.Errorf("unknown owner tag: %d", bcsOwner.Tag)
	}
}

func calculateObjectDigest(obj *BCSObject) string {
	hash := sha256.New()

	hash.Write([]byte{obj.Data.Tag})

	if obj.Data.MoveObject != nil {
		moveObj := obj.Data.MoveObject
		hash.Write([]byte(moveObj.Type.FullName()))
		if moveObj.HasPublicTransfer {
			hash.Write([]byte{1})
		} else {
			hash.Write([]byte{0})
		}
		versionBytes := make([]byte, 8)
		for i := 0; i < 8; i++ {
			versionBytes[i] = byte(moveObj.Version >> (i * 8))
		}
		hash.Write(versionBytes)
		hash.Write(moveObj.Contents)
	}

	hash.Write([]byte{obj.Owner.Tag})
	if obj.Owner.Address != nil {
		hash.Write(obj.Owner.Address[:])
	}

	hash.Write(obj.PreviousTransaction[:])

	rebateBytes := make([]byte, 8)
	for i := 0; i < 8; i++ {
		rebateBytes[i] = byte(obj.StorageRebate >> (i * 8))
	}
	hash.Write(rebateBytes)

	return hex.EncodeToString(hash.Sum(nil))
}

func ConvertBCSPackageToSuiObject(bcsObj *BCSObject) (*SuiObject, error) {
	if bcsObj.Data.Tag != 1 {
		return nil, fmt.Errorf("expected package, got tag: %d", bcsObj.Data.Tag)
	}

	pkg := bcsObj.Data.MovePackage
	if pkg == nil {
		return nil, fmt.Errorf("move package is nil")
	}

	owner, err := convertBCSOwner(&bcsObj.Owner)
	if err != nil {
		return nil, fmt.Errorf("failed to convert owner: %w", err)
	}

	digest := calculateObjectDigest(bcsObj)

	objData := &ObjectData{
		ObjectID:            pkg.ID.String(),
		Version:             pkg.Version,
		Digest:              digest,
		Type:                "package",
		Owner:               *owner,
		PreviousTransaction: bcsObj.PreviousTransaction.String(),
		StorageRebate:       bcsObj.StorageRebate,
	}

	return &SuiObject{
		Status: ObjectStatusExists,
		Data:   objData,
	}, nil
}

func DecodeBCSObjectToSuiObject(data []byte) (*SuiObject, error) {
	bcsObj, err := DecodeBCSObject(data)
	if err != nil {
		return nil, fmt.Errorf("failed to decode BCS object: %w", err)
	}

	switch bcsObj.Data.Tag {
	case 0:
		return ConvertBCSObjectToSuiObject(bcsObj)
	case 1:
		return ConvertBCSPackageToSuiObject(bcsObj)
	}

	return nil, fmt.Errorf("unknown data tag: %d", bcsObj.Data.Tag)
}
