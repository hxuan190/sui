package dto

import (
	"fmt"

	"github.com/bytedance/sonic"
)

type OwnerType string

const (
	OwnerTypeAddress   OwnerType = "AddressOwner"
	OwnerTypeObject    OwnerType = "ObjectOwner"
	OwnerTypeShared    OwnerType = "Shared"
	OwnerTypeImmutable OwnerType = "Immutable"
)

type Owner struct {
	Type     OwnerType `json:"type"`
	Address  string    `json:"address,omitempty"`
	ObjectID string    `json:"objectId,omitempty"`
	Version  uint64    `json:"initialSharedVersion,omitempty"`
}

func NewAddressOwner(address string) Owner {
	return Owner{
		Type:    OwnerTypeAddress,
		Address: address,
	}
}

func NewObjectOwner(objectID string) Owner {
	return Owner{
		Type:     OwnerTypeObject,
		ObjectID: objectID,
	}
}

func NewSharedOwner(initialSharedVersion uint64) Owner {
	return Owner{
		Type:    OwnerTypeShared,
		Version: initialSharedVersion,
	}
}

func NewImmutableOwner() Owner {
	return Owner{
		Type: OwnerTypeImmutable,
	}
}

func (o Owner) IsAddressOwner() bool {
	return o.Type == OwnerTypeAddress
}

func (o Owner) IsObjectOwner() bool {
	return o.Type == OwnerTypeObject
}

func (o Owner) IsShared() bool {
	return o.Type == OwnerTypeShared
}

func (o Owner) IsImmutable() bool {
	return o.Type == OwnerTypeImmutable
}

func (o Owner) GetAddress() string {
	if o.IsAddressOwner() {
		return o.Address
	}
	return ""
}

func (o Owner) GetObjectID() string {
	if o.IsObjectOwner() {
		return o.ObjectID
	}
	return ""
}

func (o Owner) GetInitialSharedVersion() uint64 {
	if o.IsShared() {
		return o.Version
	}
	return 0
}

func (o Owner) Validate() error {
	switch o.Type {
	case OwnerTypeAddress:
		if o.Address == "" {
			return fmt.Errorf("address owner requires address")
		}
	case OwnerTypeObject:
		if o.ObjectID == "" {
			return fmt.Errorf("object owner requires objectId")
		}
	case OwnerTypeShared:
		if o.Version == 0 {
			return fmt.Errorf("shared owner requires initialSharedVersion")
		}
	case OwnerTypeImmutable:
	default:
		return fmt.Errorf("invalid owner type: %s", o.Type)
	}
	return nil
}

func (o Owner) String() string {
	switch o.Type {
	case OwnerTypeAddress:
		return fmt.Sprintf("AddressOwner(%s)", o.Address)
	case OwnerTypeObject:
		return fmt.Sprintf("ObjectOwner(%s)", o.ObjectID)
	case OwnerTypeShared:
		return fmt.Sprintf("Shared(v%d)", o.Version)
	case OwnerTypeImmutable:
		return "Immutable"
	default:
		return "Unknown"
	}
}

func (o Owner) MarshalJSON() ([]byte, error) {
	switch o.Type {
	case OwnerTypeAddress:
		return sonic.Marshal(map[string]string{
			"AddressOwner": o.Address,
		})
	case OwnerTypeObject:
		return sonic.Marshal(map[string]string{
			"ObjectOwner": o.ObjectID,
		})
	case OwnerTypeShared:
		return sonic.Marshal(map[string]interface{}{
			"Shared": map[string]uint64{
				"initial_shared_version": o.Version,
			},
		})
	case OwnerTypeImmutable:
		return sonic.Marshal("Immutable")
	default:
		return nil, fmt.Errorf("invalid owner type: %s", o.Type)
	}
}

func (o *Owner) UnmarshalJSON(data []byte) error {
	var str string
	if err := sonic.Unmarshal(data, &str); err == nil {
		if str == "Immutable" {
			*o = NewImmutableOwner()
			return nil
		}
		return fmt.Errorf("unknown owner string: %s", str)
	}

	var obj map[string]interface{}
	if err := sonic.Unmarshal(data, &obj); err != nil {
		return err
	}

	if address, ok := obj["AddressOwner"].(string); ok {
		*o = NewAddressOwner(address)
		return nil
	}

	if objectID, ok := obj["ObjectOwner"].(string); ok {
		*o = NewObjectOwner(objectID)
		return nil
	}

	if shared, ok := obj["Shared"].(map[string]interface{}); ok {
		if version, ok := shared["initial_shared_version"].(float64); ok {
			*o = NewSharedOwner(uint64(version))
			return nil
		}
	}

	return fmt.Errorf("unable to unmarshal owner from: %s", string(data))
}
