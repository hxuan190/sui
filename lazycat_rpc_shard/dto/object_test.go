package dto

import (
	"testing"

	"github.com/bytedance/sonic"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOwner_AddressOwner(t *testing.T) {
	owner := NewAddressOwner("0x123456")

	assert.True(t, owner.IsAddressOwner())
	assert.False(t, owner.IsObjectOwner())
	assert.False(t, owner.IsShared())
	assert.False(t, owner.IsImmutable())
	assert.Equal(t, "0x123456", owner.GetAddress())
	assert.Equal(t, "", owner.GetObjectID())
	assert.Equal(t, uint64(0), owner.GetInitialSharedVersion())

	assert.NoError(t, owner.Validate())
	assert.Contains(t, owner.String(), "AddressOwner(0x123456)")
}

func TestOwner_ObjectOwner(t *testing.T) {
	owner := NewObjectOwner("0xabcdef")

	assert.False(t, owner.IsAddressOwner())
	assert.True(t, owner.IsObjectOwner())
	assert.False(t, owner.IsShared())
	assert.False(t, owner.IsImmutable())
	assert.Equal(t, "", owner.GetAddress())
	assert.Equal(t, "0xabcdef", owner.GetObjectID())

	assert.NoError(t, owner.Validate())
	assert.Contains(t, owner.String(), "ObjectOwner(0xabcdef)")
}

func TestOwner_SharedOwner(t *testing.T) {
	owner := NewSharedOwner(12345)

	assert.False(t, owner.IsAddressOwner())
	assert.False(t, owner.IsObjectOwner())
	assert.True(t, owner.IsShared())
	assert.False(t, owner.IsImmutable())
	assert.Equal(t, uint64(12345), owner.GetInitialSharedVersion())

	assert.NoError(t, owner.Validate())
	assert.Contains(t, owner.String(), "Shared(v12345)")
}

func TestOwner_ImmutableOwner(t *testing.T) {
	owner := NewImmutableOwner()

	assert.False(t, owner.IsAddressOwner())
	assert.False(t, owner.IsObjectOwner())
	assert.False(t, owner.IsShared())
	assert.True(t, owner.IsImmutable())

	assert.NoError(t, owner.Validate())
	assert.Equal(t, "Immutable", owner.String())
}

func TestOwner_Validate(t *testing.T) {
	tests := []struct {
		name    string
		owner   Owner
		wantErr bool
	}{
		{
			name:    "valid address owner",
			owner:   NewAddressOwner("0x123"),
			wantErr: false,
		},
		{
			name:    "invalid address owner - empty address",
			owner:   Owner{Type: OwnerTypeAddress, Address: ""},
			wantErr: true,
		},
		{
			name:    "valid object owner",
			owner:   NewObjectOwner("0xabc"),
			wantErr: false,
		},
		{
			name:    "invalid object owner - empty objectID",
			owner:   Owner{Type: OwnerTypeObject, ObjectID: ""},
			wantErr: true,
		},
		{
			name:    "valid shared owner",
			owner:   NewSharedOwner(100),
			wantErr: false,
		},
		{
			name:    "invalid shared owner - zero version",
			owner:   Owner{Type: OwnerTypeShared, Version: 0},
			wantErr: true,
		},
		{
			name:    "valid immutable owner",
			owner:   NewImmutableOwner(),
			wantErr: false,
		},
		{
			name:    "invalid owner type",
			owner:   Owner{Type: "InvalidType"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.owner.Validate()
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestOwner_JSON(t *testing.T) {
	tests := []struct {
		name  string
		owner Owner
	}{
		{
			name:  "address owner",
			owner: NewAddressOwner("0x123456"),
		},
		{
			name:  "object owner",
			owner: NewObjectOwner("0xabcdef"),
		},
		{
			name:  "shared owner",
			owner: NewSharedOwner(12345),
		},
		{
			name:  "immutable owner",
			owner: NewImmutableOwner(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := sonic.Marshal(tt.owner)
			require.NoError(t, err)

			var decoded Owner
			err = sonic.Unmarshal(data, &decoded)
			require.NoError(t, err)

			assert.Equal(t, tt.owner.Type, decoded.Type)
			assert.Equal(t, tt.owner.Address, decoded.Address)
			assert.Equal(t, tt.owner.ObjectID, decoded.ObjectID)
			assert.Equal(t, tt.owner.Version, decoded.Version)
		})
	}
}

func TestObjectRef(t *testing.T) {
	ref := NewObjectRef("0x123", 100, "digest123")

	assert.Equal(t, "0x123", ref.ObjectID)
	assert.Equal(t, uint64(100), ref.Version)
	assert.Equal(t, "digest123", ref.Digest)

	assert.NoError(t, ref.Validate())
	assert.Contains(t, ref.String(), "0x123@v100(digest123)")
}

func TestObjectRef_Equal(t *testing.T) {
	ref1 := NewObjectRef("0x123", 100, "digest")
	ref2 := NewObjectRef("0x123", 100, "digest")
	ref3 := NewObjectRef("0x124", 100, "digest")

	assert.True(t, ref1.Equal(ref2))
	assert.False(t, ref1.Equal(ref3))
}

func TestObjectRef_Validate(t *testing.T) {
	tests := []struct {
		name    string
		ref     ObjectRef
		wantErr bool
	}{
		{
			name:    "valid",
			ref:     NewObjectRef("0x123", 1, "digest"),
			wantErr: false,
		},
		{
			name:    "empty objectID",
			ref:     ObjectRef{ObjectID: "", Version: 1, Digest: "digest"},
			wantErr: true,
		},
		{
			name:    "zero version",
			ref:     ObjectRef{ObjectID: "0x123", Version: 0, Digest: "digest"},
			wantErr: true,
		},
		{
			name:    "empty digest",
			ref:     ObjectRef{ObjectID: "0x123", Version: 1, Digest: ""},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.ref.Validate()
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestNewSuiObject(t *testing.T) {
	owner := NewAddressOwner("0x123")
	obj := NewSuiObject("0xabc", 1, "digest", "0x2::coin::Coin", owner)

	assert.Equal(t, ObjectStatusExists, obj.Status)
	assert.NotNil(t, obj.Data)
	assert.Equal(t, "0xabc", obj.GetObjectID())
	assert.Equal(t, uint64(1), obj.GetVersion())
	assert.Equal(t, "digest", obj.GetDigest())
	assert.Equal(t, "0x2::coin::Coin", obj.GetType())
	assert.True(t, obj.Exists())
	assert.False(t, obj.IsDeleted())
	assert.False(t, obj.NotFound())
	assert.NoError(t, obj.Validate())
}

func TestNewNotFoundObject(t *testing.T) {
	obj := NewNotFoundObject()

	assert.Equal(t, ObjectStatusObjectNotFound, obj.Status)
	assert.Nil(t, obj.Data)
	assert.True(t, obj.NotFound())
	assert.False(t, obj.Exists())
	assert.False(t, obj.IsDeleted())
}

func TestNewDeletedObject(t *testing.T) {
	obj := NewDeletedObject("0xabc", 5, "digest5")

	assert.Equal(t, ObjectStatusDeleted, obj.Status)
	assert.NotNil(t, obj.Data)
	assert.Equal(t, "0xabc", obj.GetObjectID())
	assert.Equal(t, uint64(5), obj.GetVersion())
	assert.True(t, obj.IsDeleted())
	assert.False(t, obj.Exists())
	assert.False(t, obj.NotFound())
}

func TestSuiObject_GetObjectRef(t *testing.T) {
	owner := NewAddressOwner("0x123")
	obj := NewSuiObject("0xabc", 10, "digest10", "type", owner)

	ref := obj.GetObjectRef()
	assert.Equal(t, "0xabc", ref.ObjectID)
	assert.Equal(t, uint64(10), ref.Version)
	assert.Equal(t, "digest10", ref.Digest)
}

func TestSuiObject_SetContent(t *testing.T) {
	owner := NewAddressOwner("0x123")
	obj := NewSuiObject("0xabc", 1, "digest", "type", owner)

	content := map[string]interface{}{
		"field1": "value1",
		"field2": 42,
	}
	obj.SetContent(content)

	assert.Equal(t, content, obj.Data.Content)
}

func TestSuiObject_SetBcsBytes(t *testing.T) {
	owner := NewAddressOwner("0x123")
	obj := NewSuiObject("0xabc", 1, "digest", "type", owner)

	bcs := []byte{0x01, 0x02, 0x03}
	obj.SetBcsBytes(bcs)

	assert.Equal(t, bcs, obj.Data.BcsBytes)
}

func TestSuiObject_SetPreviousTransaction(t *testing.T) {
	owner := NewAddressOwner("0x123")
	obj := NewSuiObject("0xabc", 1, "digest", "type", owner)

	txDigest := "tx123"
	obj.SetPreviousTransaction(txDigest)

	assert.Equal(t, txDigest, obj.Data.PreviousTransaction)
}

func TestSuiObject_SetStorageRebate(t *testing.T) {
	owner := NewAddressOwner("0x123")
	obj := NewSuiObject("0xabc", 1, "digest", "type", owner)

	rebate := uint64(1000)
	obj.SetStorageRebate(rebate)

	assert.Equal(t, rebate, obj.Data.StorageRebate)
}

func TestSuiObject_Validate(t *testing.T) {
	tests := []struct {
		name    string
		obj     *SuiObject
		wantErr bool
	}{
		{
			name: "valid object",
			obj: NewSuiObject("0xabc", 1, "digest", "type",
				NewAddressOwner("0x123")),
			wantErr: false,
		},
		{
			name: "exists status without data",
			obj: &SuiObject{
				Status: ObjectStatusExists,
				Data:   nil,
			},
			wantErr: true,
		},
		{
			name:    "not found is valid",
			obj:     NewNotFoundObject(),
			wantErr: false,
		},
		{
			name:    "deleted with data is valid",
			obj:     NewDeletedObject("0xabc", 1, "digest"),
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.obj.Validate()
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestSuiObject_JSON(t *testing.T) {
	owner := NewAddressOwner("0x123")
	obj := NewSuiObject("0xabc", 1, "digest", "0x2::coin::Coin", owner)
	obj.SetContent(map[string]interface{}{"balance": 1000})

	data, err := obj.ToJSON()
	require.NoError(t, err)

	var decoded SuiObject
	err = decoded.FromJSON(data)
	require.NoError(t, err)

	assert.Equal(t, obj.Status, decoded.Status)
	assert.Equal(t, obj.GetObjectID(), decoded.GetObjectID())
	assert.Equal(t, obj.GetVersion(), decoded.GetVersion())
	assert.Equal(t, obj.GetDigest(), decoded.GetDigest())
}

func TestObjectData_GetRef(t *testing.T) {
	data := &ObjectData{
		ObjectID: "0xabc",
		Version:  10,
		Digest:   "digest10",
	}

	ref := data.GetRef()
	assert.Equal(t, "0xabc", ref.ObjectID)
	assert.Equal(t, uint64(10), ref.Version)
	assert.Equal(t, "digest10", ref.Digest)
}

func TestObjectData_IsOwnedByAddress(t *testing.T) {
	data := &ObjectData{
		Owner: NewAddressOwner("0x123"),
	}

	assert.True(t, data.IsOwnedByAddress("0x123"))
	assert.False(t, data.IsOwnedByAddress("0x456"))
}

func TestObjectData_OwnerTypes(t *testing.T) {
	tests := []struct {
		name        string
		owner       Owner
		isShared    bool
		isImmutable bool
	}{
		{
			name:        "address owner",
			owner:       NewAddressOwner("0x123"),
			isShared:    false,
			isImmutable: false,
		},
		{
			name:        "shared owner",
			owner:       NewSharedOwner(100),
			isShared:    true,
			isImmutable: false,
		},
		{
			name:        "immutable owner",
			owner:       NewImmutableOwner(),
			isShared:    false,
			isImmutable: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := &ObjectData{Owner: tt.owner}
			assert.Equal(t, tt.isShared, data.IsShared())
			assert.Equal(t, tt.isImmutable, data.IsImmutable())
		})
	}
}

func TestObjectData_GetOwnerAddress(t *testing.T) {
	data := &ObjectData{
		Owner: NewAddressOwner("0x123456"),
	}

	assert.Equal(t, "0x123456", data.GetOwnerAddress())
}

func TestSuiObjectDataOptions(t *testing.T) {
	defaultOpts := DefaultSuiObjectDataOptions()
	assert.True(t, defaultOpts.ShowType)
	assert.True(t, defaultOpts.ShowOwner)
	assert.False(t, defaultOpts.ShowContent)
	assert.False(t, defaultOpts.ShowBcs)

	fullOpts := FullSuiObjectDataOptions()
	assert.True(t, fullOpts.ShowType)
	assert.True(t, fullOpts.ShowOwner)
	assert.True(t, fullOpts.ShowContent)
	assert.True(t, fullOpts.ShowBcs)
	assert.True(t, fullOpts.ShowPreviousTransaction)
	assert.True(t, fullOpts.ShowDisplay)
	assert.True(t, fullOpts.ShowStorageRebate)
}

func TestSuiObject_NilData(t *testing.T) {
	obj := &SuiObject{
		Status: ObjectStatusNotExists,
		Data:   nil,
	}

	assert.Equal(t, "", obj.GetObjectID())
	assert.Equal(t, uint64(0), obj.GetVersion())
	assert.Equal(t, "", obj.GetDigest())
	assert.Equal(t, "", obj.GetType())
	assert.Equal(t, Owner{}, obj.GetOwner())

	ref := obj.GetObjectRef()
	assert.Equal(t, "", ref.ObjectID)
	assert.Equal(t, uint64(0), ref.Version)
	assert.Equal(t, "", ref.Digest)
}

func TestSuiObject_HasError(t *testing.T) {
	obj1 := NewSuiObject("0xabc", 1, "digest", "type", NewAddressOwner("0x123"))
	assert.False(t, obj1.HasError())

	obj2 := &SuiObject{
		Status: ObjectStatusNotExists,
		Error:  "object not found",
	}
	assert.True(t, obj2.HasError())
}
