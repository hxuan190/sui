package dto

import (
	"testing"

	"github.com/bytedance/sonic"
)

func BenchmarkSuiObject_Marshal(b *testing.B) {
	obj := &SuiObject{
		Status: ObjectStatusExists,
		Data: &ObjectData{
			ObjectID: "0x8f365c890a1aabc391a85c3b972b2f3e6b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9",
			Version:  12345,
			Digest:   "digest123",
			Type:     "0x2::coin::Coin<0x2::sui::SUI>",
			Owner:    NewAddressOwner("0x1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef"),
			Content: map[string]interface{}{
				"balance": "1000000000",
				"id":      "0x8f365c890a1aabc391a85c3b972b2f3e6b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9",
			},
		},
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_, err := sonic.Marshal(obj)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSuiObject_Unmarshal(b *testing.B) {
	data := []byte(`{
		"status": "Exists",
		"data": {
			"objectId": "0x8f365c890a1aabc391a85c3b972b2f3e6b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9",
			"version": 12345,
			"digest": "digest123",
			"type": "0x2::coin::Coin<0x2::sui::SUI>",
			"owner": {
				"AddressOwner": "0x1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef"
			},
			"content": {
				"balance": "1000000000",
				"id": "0x8f365c890a1aabc391a85c3b972b2f3e6b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9"
			}
		}
	}`)

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		var obj SuiObject
		err := sonic.Unmarshal(data, &obj)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOwner_Marshal(b *testing.B) {
	owners := []Owner{
		NewAddressOwner("0x1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef"),
		NewObjectOwner("0xabcdef1234567890abcdef1234567890abcdef1234567890abcdef1234567890"),
		NewSharedOwner(100),
		NewImmutableOwner(),
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		owner := owners[i%len(owners)]
		_, err := sonic.Marshal(owner)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOwner_Unmarshal(b *testing.B) {
	testCases := [][]byte{
		[]byte(`{"AddressOwner": "0x1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef"}`),
		[]byte(`{"ObjectOwner": "0xabcdef1234567890abcdef1234567890abcdef1234567890abcdef1234567890"}`),
		[]byte(`{"Shared": {"initial_shared_version": 100}}`),
		[]byte(`"Immutable"`),
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		data := testCases[i%len(testCases)]
		var owner Owner
		err := sonic.Unmarshal(data, &owner)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSuiObject_Validate(b *testing.B) {
	obj := &SuiObject{
		Status: ObjectStatusExists,
		Data: &ObjectData{
			ObjectID: "0x8f365c890a1aabc391a85c3b972b2f3e6b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9",
			Version:  12345,
			Digest:   "digest123",
			Type:     "0x2::coin::Coin<0x2::sui::SUI>",
			Owner:    NewAddressOwner("0x1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef"),
		},
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_ = obj.Validate()
	}
}

func BenchmarkSuiObjectDataOptions_Marshal(b *testing.B) {
	opts := &SuiObjectDataOptions{
		ShowType:                true,
		ShowOwner:               true,
		ShowPreviousTransaction: true,
		ShowDisplay:             true,
		ShowContent:             true,
		ShowBcs:                 true,
		ShowStorageRebate:       true,
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_, err := sonic.Marshal(opts)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkObjectRef_Marshal(b *testing.B) {
	ref := &ObjectRef{
		ObjectID: "0x8f365c890a1aabc391a85c3b972b2f3e6b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9",
		Version:  12345,
		Digest:   "digest123",
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_, err := sonic.Marshal(ref)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSuiObject_GetObjectRef(b *testing.B) {
	obj := &SuiObject{
		Status: ObjectStatusExists,
		Data: &ObjectData{
			ObjectID: "0x8f365c890a1aabc391a85c3b972b2f3e6b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9",
			Version:  12345,
			Digest:   "digest123",
		},
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_ = obj.GetObjectRef()
	}
}

func BenchmarkObjectData_IsOwnedByAddress(b *testing.B) {
	obj := &ObjectData{
		ObjectID: "0x8f365c890a1aabc391a85c3b972b2f3e6b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9",
		Version:  12345,
		Owner:    NewAddressOwner("0x1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef"),
	}

	address := "0x1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef"

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_ = obj.IsOwnedByAddress(address)
	}
}
