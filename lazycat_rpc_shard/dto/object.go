package dto

import (
	"fmt"

	"github.com/bytedance/sonic"
)

type ObjectStatus string

const (
	ObjectStatusExists         ObjectStatus = "Exists"
	ObjectStatusNotExists      ObjectStatus = "NotExists"
	ObjectStatusDeleted        ObjectStatus = "Deleted"
	ObjectStatusObjectNotFound ObjectStatus = "ObjectNotFound"
)

type ObjectData struct {
	ObjectID            string                 `json:"objectId"`
	Version             uint64                 `json:"version"`
	Digest              string                 `json:"digest"`
	Type                string                 `json:"type,omitempty"`
	Owner               Owner                  `json:"owner"`
	PreviousTransaction string                 `json:"previousTransaction,omitempty"`
	StorageRebate       uint64                 `json:"storageRebate,omitempty"`
	Content             map[string]interface{} `json:"content,omitempty"`
	BcsBytes            []byte                 `json:"bcs,omitempty"`
}

type SuiObject struct {
	Data   *ObjectData  `json:"data,omitempty"`
	Status ObjectStatus `json:"status"`
	Error  string       `json:"error,omitempty"`
}

func NewSuiObject(objectID string, version uint64, digest string, objectType string, owner Owner) *SuiObject {
	return &SuiObject{
		Status: ObjectStatusExists,
		Data: &ObjectData{
			ObjectID: objectID,
			Version:  version,
			Digest:   digest,
			Type:     objectType,
			Owner:    owner,
		},
	}
}

func NewNotFoundObject() *SuiObject {
	return &SuiObject{
		Status: ObjectStatusObjectNotFound,
	}
}

func NewDeletedObject(objectID string, version uint64, digest string) *SuiObject {
	return &SuiObject{
		Status: ObjectStatusDeleted,
		Data: &ObjectData{
			ObjectID: objectID,
			Version:  version,
			Digest:   digest,
		},
	}
}

func (o *SuiObject) GetObjectID() string {
	if o.Data != nil {
		return o.Data.ObjectID
	}
	return ""
}

func (o *SuiObject) GetVersion() uint64 {
	if o.Data != nil {
		return o.Data.Version
	}
	return 0
}

func (o *SuiObject) GetDigest() string {
	if o.Data != nil {
		return o.Data.Digest
	}
	return ""
}

func (o *SuiObject) GetType() string {
	if o.Data != nil {
		return o.Data.Type
	}
	return ""
}

func (o *SuiObject) GetOwner() Owner {
	if o.Data != nil {
		return o.Data.Owner
	}
	return Owner{}
}

func (o *SuiObject) GetObjectRef() ObjectRef {
	if o.Data != nil {
		return ObjectRef{
			ObjectID: o.Data.ObjectID,
			Version:  o.Data.Version,
			Digest:   o.Data.Digest,
		}
	}
	return ObjectRef{}
}

func (o *SuiObject) Exists() bool {
	return o.Status == ObjectStatusExists
}

func (o *SuiObject) IsDeleted() bool {
	return o.Status == ObjectStatusDeleted
}

func (o *SuiObject) NotFound() bool {
	return o.Status == ObjectStatusObjectNotFound
}

func (o *SuiObject) HasError() bool {
	return o.Error != ""
}

func (o *SuiObject) SetContent(content map[string]interface{}) {
	if o.Data != nil {
		o.Data.Content = content
	}
}

func (o *SuiObject) SetBcsBytes(bcs []byte) {
	if o.Data != nil {
		o.Data.BcsBytes = bcs
	}
}

func (o *SuiObject) SetPreviousTransaction(txDigest string) {
	if o.Data != nil {
		o.Data.PreviousTransaction = txDigest
	}
}

func (o *SuiObject) SetStorageRebate(rebate uint64) {
	if o.Data != nil {
		o.Data.StorageRebate = rebate
	}
}

func (o *SuiObject) Validate() error {
	if o.Status == ObjectStatusExists && o.Data == nil {
		return fmt.Errorf("object with status Exists must have data")
	}

	if o.Data != nil {
		if o.Data.ObjectID == "" {
			return fmt.Errorf("objectId is required")
		}
		if o.Data.Version == 0 {
			return fmt.Errorf("version must be greater than 0")
		}
		if o.Data.Digest == "" {
			return fmt.Errorf("digest is required")
		}

		if o.Status == ObjectStatusExists {
			if err := o.Data.Owner.Validate(); err != nil {
				return fmt.Errorf("invalid owner: %w", err)
			}
		}
	}

	return nil
}

func (o *SuiObject) ToJSON() ([]byte, error) {
	return sonic.Marshal(o)
}

func (o *SuiObject) FromJSON(data []byte) error {
	return sonic.Unmarshal(data, o)
}

func (d *ObjectData) GetRef() ObjectRef {
	return ObjectRef{
		ObjectID: d.ObjectID,
		Version:  d.Version,
		Digest:   d.Digest,
	}
}

func (d *ObjectData) IsOwnedByAddress(address string) bool {
	return d.Owner.IsAddressOwner() && d.Owner.GetAddress() == address
}

func (d *ObjectData) IsShared() bool {
	return d.Owner.IsShared()
}

func (d *ObjectData) IsImmutable() bool {
	return d.Owner.IsImmutable()
}

func (d *ObjectData) GetOwnerAddress() string {
	return d.Owner.GetAddress()
}

type SuiObjectResponse struct {
	Data  *SuiObject `json:"data,omitempty"`
	Error string     `json:"error,omitempty"`
}

type SuiObjectDataOptions struct {
	ShowType                bool `json:"showType,omitempty"`
	ShowOwner               bool `json:"showOwner,omitempty"`
	ShowPreviousTransaction bool `json:"showPreviousTransaction,omitempty"`
	ShowDisplay             bool `json:"showDisplay,omitempty"`
	ShowContent             bool `json:"showContent,omitempty"`
	ShowBcs                 bool `json:"showBcs,omitempty"`
	ShowStorageRebate       bool `json:"showStorageRebate,omitempty"`
}

func DefaultSuiObjectDataOptions() *SuiObjectDataOptions {
	return &SuiObjectDataOptions{
		ShowType:                true,
		ShowOwner:               true,
		ShowPreviousTransaction: false,
		ShowDisplay:             false,
		ShowContent:             false,
		ShowBcs:                 false,
		ShowStorageRebate:       false,
	}
}

func FullSuiObjectDataOptions() *SuiObjectDataOptions {
	return &SuiObjectDataOptions{
		ShowType:                true,
		ShowOwner:               true,
		ShowPreviousTransaction: true,
		ShowDisplay:             true,
		ShowContent:             true,
		ShowBcs:                 true,
		ShowStorageRebate:       true,
	}
}
