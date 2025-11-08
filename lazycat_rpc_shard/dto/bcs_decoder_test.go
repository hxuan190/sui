package dto

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodeBCSObject_MoveObject(t *testing.T) {
	objectID := ObjectID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32}

	contents := make([]byte, 40)
	copy(contents[0:32], objectID[:])
	for i := 32; i < 40; i++ {
		contents[i] = byte(i)
	}

	moveObj := &MoveObject{
		Type: StructTag{
			Address:    SuiAddress{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2},
			Module:     "coin",
			Name:       "Coin",
			TypeParams: []TypeTag{},
		},
		HasPublicTransfer: true,
		Version:           123,
		Contents:          contents,
	}

	obj := &BCSObject{
		Data: Data{
			Tag:        0,
			MoveObject: moveObj,
		},
		Owner: BCSOwner{
			Tag:     0,
			Address: &SuiAddress{10, 20, 30, 40, 50, 60, 70, 80, 90, 100, 110, 120, 130, 140, 150, 160, 170, 180, 190, 200, 210, 220, 230, 240, 250, 255, 1, 2, 3, 4, 5, 6},
		},
		PreviousTransaction: TransactionDigest{},
		StorageRebate:       1000,
	}

	encoded := encodeBCSObjectForTest(t, obj)

	decoded, err := DecodeBCSObject(encoded)
	require.NoError(t, err)
	require.NotNil(t, decoded)

	assert.Equal(t, uint8(0), decoded.Data.Tag)
	assert.NotNil(t, decoded.Data.MoveObject)
	assert.Equal(t, "coin", decoded.Data.MoveObject.Type.Module)
	assert.Equal(t, "Coin", decoded.Data.MoveObject.Type.Name)
	assert.True(t, decoded.Data.MoveObject.HasPublicTransfer)
	assert.Equal(t, uint64(123), decoded.Data.MoveObject.Version)
	assert.Equal(t, 40, len(decoded.Data.MoveObject.Contents))

	assert.Equal(t, uint8(0), decoded.Owner.Tag)
	assert.NotNil(t, decoded.Owner.Address)

	assert.Equal(t, uint64(1000), decoded.StorageRebate)
}

func TestDecodeBCSObject_SharedOwner(t *testing.T) {
	objectID := ObjectID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32}

	contents := make([]byte, 32)
	copy(contents, objectID[:])

	sharedVersion := uint64(456)

	obj := &BCSObject{
		Data: Data{
			Tag: 0,
			MoveObject: &MoveObject{
				Type: StructTag{
					Address:    SuiAddress{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2},
					Module:     "test",
					Name:       "SharedObject",
					TypeParams: []TypeTag{},
				},
				HasPublicTransfer: false,
				Version:           789,
				Contents:          contents,
			},
		},
		Owner: BCSOwner{
			Tag:                  2,
			InitialSharedVersion: &sharedVersion,
		},
		PreviousTransaction: TransactionDigest{},
		StorageRebate:       2000,
	}

	encoded := encodeBCSObjectForTest(t, obj)

	decoded, err := DecodeBCSObject(encoded)
	require.NoError(t, err)
	require.NotNil(t, decoded)

	assert.Equal(t, uint8(2), decoded.Owner.Tag)
	assert.NotNil(t, decoded.Owner.InitialSharedVersion)
	assert.Equal(t, uint64(456), *decoded.Owner.InitialSharedVersion)
}

func TestDecodeBCSObject_ImmutableOwner(t *testing.T) {
	objectID := ObjectID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32}

	contents := make([]byte, 32)
	copy(contents, objectID[:])

	obj := &BCSObject{
		Data: Data{
			Tag: 0,
			MoveObject: &MoveObject{
				Type: StructTag{
					Address:    SuiAddress{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2},
					Module:     "test",
					Name:       "ImmutableObject",
					TypeParams: []TypeTag{},
				},
				HasPublicTransfer: true,
				Version:           1,
				Contents:          contents,
			},
		},
		Owner: BCSOwner{
			Tag: 3,
		},
		PreviousTransaction: TransactionDigest{},
		StorageRebate:       0,
	}

	encoded := encodeBCSObjectForTest(t, obj)

	decoded, err := DecodeBCSObject(encoded)
	require.NoError(t, err)
	require.NotNil(t, decoded)

	assert.Equal(t, uint8(3), decoded.Owner.Tag)
	assert.Nil(t, decoded.Owner.Address)
	assert.Nil(t, decoded.Owner.InitialSharedVersion)
}

func TestMoveObject_ID(t *testing.T) {
	objectID := ObjectID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32}

	contents := make([]byte, 40)
	copy(contents[0:32], objectID[:])

	moveObj := &MoveObject{
		Contents: contents,
	}

	extractedID := moveObj.ID()
	assert.Equal(t, objectID, extractedID)
}

func TestMoveObject_HexPrefix(t *testing.T) {
	tests := []struct {
		name      string
		firstByte byte
		expected  string
	}{
		{"zero", 0x00, "00"},
		{"low", 0x0f, "0f"},
		{"mid", 0x8a, "8a"},
		{"high", 0xff, "ff"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			objectID := ObjectID{}
			objectID[0] = tt.firstByte

			contents := make([]byte, 32)
			copy(contents, objectID[:])

			moveObj := &MoveObject{
				Contents: contents,
			}

			prefix := moveObj.HexPrefix()
			assert.Equal(t, tt.expected, prefix)
		})
	}
}

func TestStructTag_FullName(t *testing.T) {
	tests := []struct {
		name     string
		tag      StructTag
		expected string
	}{
		{
			name: "simple",
			tag: StructTag{
				Address:    SuiAddress{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2},
				Module:     "coin",
				Name:       "Coin",
				TypeParams: []TypeTag{},
			},
			expected: "0x0000000000000000000000000000000000000000000000000000000000000002::coin::Coin",
		},
		{
			name: "with_type_param",
			tag: StructTag{
				Address: SuiAddress{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2},
				Module:  "coin",
				Name:    "Coin",
				TypeParams: []TypeTag{
					{Tag: 2},
				},
			},
			expected: "0x0000000000000000000000000000000000000000000000000000000000000002::coin::Coin<u64>",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fullName := tt.tag.FullName()
			assert.Equal(t, tt.expected, fullName)
		})
	}
}

func TestStructTag_IsCoin(t *testing.T) {
	coinTag := StructTag{
		Address:    SuiAddress{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2},
		Module:     "coin",
		Name:       "Coin",
		TypeParams: []TypeTag{},
	}
	assert.True(t, coinTag.IsCoin())

	notCoinTag := StructTag{
		Address:    SuiAddress{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2},
		Module:     "test",
		Name:       "NotCoin",
		TypeParams: []TypeTag{},
	}
	assert.False(t, notCoinTag.IsCoin())
}

func TestConvertBCSObjectToSuiObject(t *testing.T) {
	objectID := ObjectID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32}

	contents := make([]byte, 32)
	copy(contents, objectID[:])

	ownerAddr := SuiAddress{10, 20, 30, 40, 50, 60, 70, 80, 90, 100, 110, 120, 130, 140, 150, 160, 170, 180, 190, 200, 210, 220, 230, 240, 250, 255, 1, 2, 3, 4, 5, 6}

	bcsObj := &BCSObject{
		Data: Data{
			Tag: 0,
			MoveObject: &MoveObject{
				Type: StructTag{
					Address:    SuiAddress{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2},
					Module:     "coin",
					Name:       "Coin",
					TypeParams: []TypeTag{},
				},
				HasPublicTransfer: true,
				Version:           123,
				Contents:          contents,
			},
		},
		Owner: BCSOwner{
			Tag:     0,
			Address: &ownerAddr,
		},
		PreviousTransaction: TransactionDigest{},
		StorageRebate:       1000,
	}

	suiObj, err := ConvertBCSObjectToSuiObject(bcsObj)
	require.NoError(t, err)
	require.NotNil(t, suiObj)

	assert.Equal(t, ObjectStatusExists, suiObj.Status)
	assert.NotNil(t, suiObj.Data)
	assert.Equal(t, objectID.String(), suiObj.Data.ObjectID)
	assert.Equal(t, uint64(123), suiObj.Data.Version)
	assert.Equal(t, "0x0000000000000000000000000000000000000000000000000000000000000002::coin::Coin", suiObj.Data.Type)
	assert.Equal(t, OwnerTypeAddress, suiObj.Data.Owner.Type)
	assert.Equal(t, ownerAddr.String(), suiObj.Data.Owner.Address)
	assert.Equal(t, uint64(1000), suiObj.Data.StorageRebate)
}

func TestConvertBCSOwner(t *testing.T) {
	tests := []struct {
		name      string
		bcsOwner  BCSOwner
		expected  Owner
		expectErr bool
	}{
		{
			name: "address_owner",
			bcsOwner: BCSOwner{
				Tag:     0,
				Address: &SuiAddress{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32},
			},
			expected: Owner{
				Type:    OwnerTypeAddress,
				Address: "0x0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20",
			},
		},
		{
			name: "shared_owner",
			bcsOwner: BCSOwner{
				Tag:                  2,
				InitialSharedVersion: func() *uint64 { v := uint64(456); return &v }(),
			},
			expected: Owner{
				Type:    OwnerTypeShared,
				Version: 456,
			},
		},
		{
			name: "immutable_owner",
			bcsOwner: BCSOwner{
				Tag: 3,
			},
			expected: Owner{
				Type: OwnerTypeImmutable,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			owner, err := convertBCSOwner(&tt.bcsOwner)
			if tt.expectErr {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.expected.Type, owner.Type)
				if tt.expected.Type == OwnerTypeAddress || tt.expected.Type == OwnerTypeObject {
					assert.Equal(t, tt.expected.Address, owner.Address)
				}
				if tt.expected.Type == OwnerTypeShared {
					assert.Equal(t, tt.expected.Version, owner.Version)
				}
			}
		})
	}
}

func TestDecodeBCSObjectToSuiObject(t *testing.T) {
	objectID := ObjectID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32}

	contents := make([]byte, 32)
	copy(contents, objectID[:])

	bcsObj := &BCSObject{
		Data: Data{
			Tag: 0,
			MoveObject: &MoveObject{
				Type: StructTag{
					Address:    SuiAddress{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2},
					Module:     "coin",
					Name:       "Coin",
					TypeParams: []TypeTag{},
				},
				HasPublicTransfer: true,
				Version:           123,
				Contents:          contents,
			},
		},
		Owner: BCSOwner{
			Tag: 3,
		},
		PreviousTransaction: TransactionDigest{},
		StorageRebate:       1000,
	}

	encoded := encodeBCSObjectForTest(t, bcsObj)

	suiObj, err := DecodeBCSObjectToSuiObject(encoded)
	require.NoError(t, err)
	require.NotNil(t, suiObj)

	assert.Equal(t, ObjectStatusExists, suiObj.Status)
	assert.Equal(t, objectID.String(), suiObj.Data.ObjectID)
	assert.Equal(t, uint64(123), suiObj.Data.Version)
	assert.Equal(t, OwnerTypeImmutable, suiObj.Data.Owner.Type)
}

func encodeBCSObjectForTest(t *testing.T, obj *BCSObject) []byte {
	var buf bytes.Buffer

	buf.WriteByte(obj.Data.Tag)

	if obj.Data.Tag == 0 && obj.Data.MoveObject != nil {
		moveObj := obj.Data.MoveObject

		buf.Write(moveObj.Type.Address[:])
		writeStringBCS(&buf, moveObj.Type.Module)
		writeStringBCS(&buf, moveObj.Type.Name)
		writeULEB128BCS(&buf, uint64(len(moveObj.Type.TypeParams)))
		for _, param := range moveObj.Type.TypeParams {
			buf.WriteByte(param.Tag)
		}

		if moveObj.HasPublicTransfer {
			buf.WriteByte(1)
		} else {
			buf.WriteByte(0)
		}

		writeU64BCS(&buf, moveObj.Version)
		writeULEB128BCS(&buf, uint64(len(moveObj.Contents)))
		buf.Write(moveObj.Contents)
	}

	buf.WriteByte(obj.Owner.Tag)
	switch obj.Owner.Tag {
	case 0, 1:
		if obj.Owner.Address != nil {
			buf.Write(obj.Owner.Address[:])
		}
	case 2:
		if obj.Owner.InitialSharedVersion != nil {
			writeU64BCS(&buf, *obj.Owner.InitialSharedVersion)
		}
	case 3:
	case 4:
		if obj.Owner.ConsensusStart != nil {
			writeU64BCS(&buf, *obj.Owner.ConsensusStart)
		}
		if obj.Owner.ConsensusOwner != nil {
			buf.Write(obj.Owner.ConsensusOwner[:])
		}
	}

	buf.Write(obj.PreviousTransaction[:])
	writeU64BCS(&buf, obj.StorageRebate)

	return buf.Bytes()
}

func writeU64BCS(buf *bytes.Buffer, v uint64) {
	buf.WriteByte(byte(v))
	buf.WriteByte(byte(v >> 8))
	buf.WriteByte(byte(v >> 16))
	buf.WriteByte(byte(v >> 24))
	buf.WriteByte(byte(v >> 32))
	buf.WriteByte(byte(v >> 40))
	buf.WriteByte(byte(v >> 48))
	buf.WriteByte(byte(v >> 56))
}

func writeULEB128BCS(buf *bytes.Buffer, v uint64) {
	for {
		b := byte(v & 0x7f)
		v >>= 7
		if v != 0 {
			b |= 0x80
		}
		buf.WriteByte(b)
		if v == 0 {
			break
		}
	}
}

func writeStringBCS(buf *bytes.Buffer, s string) {
	writeULEB128BCS(buf, uint64(len(s)))
	buf.WriteString(s)
}
