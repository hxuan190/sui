package utils

import (
	"errors"
	"strings"
)

var (
	ErrInvalidObjectID     = errors.New("invalid ObjectID format")
	ErrInvalidHexCharacter = errors.New("invalid hex character")
	ErrObjectIDTooShort    = errors.New("ObjectID too short")
)

func ExtractHexPrefix(objectID string) (string, error) {
	if len(objectID) < 4 {
		return "", ErrObjectIDTooShort
	}

	if !strings.HasPrefix(objectID, "0x") {
		return "", ErrInvalidObjectID
	}

	prefix := strings.ToLower(objectID[2:4])

	if !isValidHex(prefix) {
		return "", ErrInvalidHexCharacter
	}

	return prefix, nil
}

func ExtractHexPrefixes(objectIDs []string) ([]string, error) {
	seen := make(map[string]bool)
	result := make([]string, 0, len(objectIDs))

	for _, objID := range objectIDs {
		prefix, err := ExtractHexPrefix(objID)
		if err != nil {
			return nil, err
		}

		if !seen[prefix] {
			seen[prefix] = true
			result = append(result, prefix)
		}
	}

	return result, nil
}

func ValidateObjectID(objectID string) error {
	if len(objectID) != 66 {
		return ErrInvalidObjectID
	}

	if !strings.HasPrefix(objectID, "0x") {
		return ErrInvalidObjectID
	}

	hexPart := objectID[2:]
	if !isValidHex(hexPart) {
		return ErrInvalidHexCharacter
	}

	return nil
}

func isValidHex(s string) bool {
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
