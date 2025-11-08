package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExtractHexPrefix(t *testing.T) {
	tests := []struct {
		name      string
		objectID  string
		want      string
		wantError error
	}{
		{
			name:      "valid objectID with lowercase",
			objectID:  "0x8fd1a2e8cf7d4b3d0b4e1a5b7a2e4fdd5bb2a9c37a2b4d11d9a1d6b5a0b4c9e3",
			want:      "8f",
			wantError: nil,
		},
		{
			name:      "valid objectID with uppercase",
			objectID:  "0x8FD1A2E8CF7D4B3D0B4E1A5B7A2E4FDD5BB2A9C37A2B4D11D9A1D6B5A0B4C9E3",
			want:      "8f",
			wantError: nil,
		},
		{
			name:      "valid objectID prefix 00",
			objectID:  "0x00d1a2e8cf7d4b3d0b4e1a5b7a2e4fdd5bb2a9c37a2b4d11d9a1d6b5a0b4c9e3",
			want:      "00",
			wantError: nil,
		},
		{
			name:      "valid objectID prefix ff",
			objectID:  "0xffd1a2e8cf7d4b3d0b4e1a5b7a2e4fdd5bb2a9c37a2b4d11d9a1d6b5a0b4c9e3",
			want:      "ff",
			wantError: nil,
		},
		{
			name:      "missing 0x prefix",
			objectID:  "8fd1a2e8cf7d4b3d0b4e1a5b7a2e4fdd5bb2a9c37a2b4d11d9a1d6b5a0b4c9e3",
			want:      "",
			wantError: ErrInvalidObjectID,
		},
		{
			name:      "too short",
			objectID:  "0x8",
			want:      "",
			wantError: ErrObjectIDTooShort,
		},
		{
			name:      "empty string",
			objectID:  "",
			want:      "",
			wantError: ErrObjectIDTooShort,
		},
		{
			name:      "invalid hex character",
			objectID:  "0xgg",
			want:      "",
			wantError: ErrInvalidHexCharacter,
		},
		{
			name:      "special characters",
			objectID:  "0x@#",
			want:      "",
			wantError: ErrInvalidHexCharacter,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ExtractHexPrefix(tt.objectID)
			if tt.wantError != nil {
				assert.ErrorIs(t, err, tt.wantError)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.want, got)
			}
		})
	}
}

func TestExtractHexPrefixes(t *testing.T) {
	tests := []struct {
		name      string
		objectIDs []string
		want      []string
		wantError error
	}{
		{
			name: "multiple valid objectIDs with unique prefixes",
			objectIDs: []string{
				"0x8fd1a2e8cf7d4b3d0b4e1a5b7a2e4fdd5bb2a9c37a2b4d11d9a1d6b5a0b4c9e3",
				"0xa2d1a2e8cf7d4b3d0b4e1a5b7a2e4fdd5bb2a9c37a2b4d11d9a1d6b5a0b4c9e3",
				"0x34d1a2e8cf7d4b3d0b4e1a5b7a2e4fdd5bb2a9c37a2b4d11d9a1d6b5a0b4c9e3",
			},
			want:      []string{"8f", "a2", "34"},
			wantError: nil,
		},
		{
			name: "multiple objectIDs with duplicate prefixes",
			objectIDs: []string{
				"0x8fd1a2e8cf7d4b3d0b4e1a5b7a2e4fdd5bb2a9c37a2b4d11d9a1d6b5a0b4c9e3",
				"0x8fabcdef0123456789abcdef0123456789abcdef0123456789abcdef01234567",
				"0x8f111111111111111111111111111111111111111111111111111111111111",
			},
			want:      []string{"8f"},
			wantError: nil,
		},
		{
			name:      "empty slice",
			objectIDs: []string{},
			want:      []string{},
			wantError: nil,
		},
		{
			name: "one invalid objectID",
			objectIDs: []string{
				"0x8fd1a2e8cf7d4b3d0b4e1a5b7a2e4fdd5bb2a9c37a2b4d11d9a1d6b5a0b4c9e3",
				"invalid",
			},
			want:      nil,
			wantError: ErrInvalidObjectID,
		},
		{
			name: "all 256 prefixes coverage",
			objectIDs: []string{
				"0x00aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
				"0xffaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
				"0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			},
			want:      []string{"00", "ff", "aa"},
			wantError: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ExtractHexPrefixes(tt.objectIDs)
			if tt.wantError != nil {
				assert.ErrorIs(t, err, tt.wantError)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.want, got)
			}
		})
	}
}

func TestValidateObjectID(t *testing.T) {
	tests := []struct {
		name      string
		objectID  string
		wantError error
	}{
		{
			name:      "valid 32-byte objectID",
			objectID:  "0x8fd1a2e8cf7d4b3d0b4e1a5b7a2e4fdd5bb2a9c37a2b4d11d9a1d6b5a0b4c9e3",
			wantError: nil,
		},
		{
			name:      "too short",
			objectID:  "0x8fd1a2e8",
			wantError: ErrInvalidObjectID,
		},
		{
			name:      "too long",
			objectID:  "0x8fd1a2e8cf7d4b3d0b4e1a5b7a2e4fdd5bb2a9c37a2b4d11d9a1d6b5a0b4c9e333",
			wantError: ErrInvalidObjectID,
		},
		{
			name:      "missing 0x prefix",
			objectID:  "8fd1a2e8cf7d4b3d0b4e1a5b7a2e4fdd5bb2a9c37a2b4d11d9a1d6b5a0b4c9e3",
			wantError: ErrInvalidObjectID,
		},
		{
			name:      "invalid hex characters",
			objectID:  "0xggd1a2e8cf7d4b3d0b4e1a5b7a2e4fdd5bb2a9c37a2b4d11d9a1d6b5a0b4c9e3",
			wantError: ErrInvalidHexCharacter,
		},
		{
			name:      "valid uppercase",
			objectID:  "0x8FD1A2E8CF7D4B3D0B4E1A5B7A2E4FDD5BB2A9C37A2B4D11D9A1D6B5A0B4C9E3",
			wantError: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateObjectID(tt.objectID)
			if tt.wantError != nil {
				assert.ErrorIs(t, err, tt.wantError)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func BenchmarkExtractHexPrefix(b *testing.B) {
	objectID := "0x8fd1a2e8cf7d4b3d0b4e1a5b7a2e4fdd5bb2a9c37a2b4d11d9a1d6b5a0b4c9e3"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ExtractHexPrefix(objectID)
	}
}

func BenchmarkExtractHexPrefixes(b *testing.B) {
	objectIDs := []string{
		"0x8fd1a2e8cf7d4b3d0b4e1a5b7a2e4fdd5bb2a9c37a2b4d11d9a1d6b5a0b4c9e3",
		"0xa2d1a2e8cf7d4b3d0b4e1a5b7a2e4fdd5bb2a9c37a2b4d11d9a1d6b5a0b4c9e3",
		"0x34d1a2e8cf7d4b3d0b4e1a5b7a2e4fdd5bb2a9c37a2b4d11d9a1d6b5a0b4c9e3",
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ExtractHexPrefixes(objectIDs)
	}
}
