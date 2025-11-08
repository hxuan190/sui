package services

import (
	"fmt"
	"regexp"
	"strings"
)

// ValidateAddress validates a Sui address format
func ValidateAddress(address string) error {
	if address == "" {
		return fmt.Errorf("address cannot be empty")
	}

	// Remove 0x prefix if present
	address = strings.TrimPrefix(address, "0x")

	// Check length (Sui addresses are 64 hex characters)
	if len(address) != 64 {
		return fmt.Errorf("address must be 64 hex characters (got %d)", len(address))
	}

	// Check if it's valid hex
	matched, err := regexp.MatchString("^[0-9a-fA-F]{64}$", address)
	if err != nil {
		return fmt.Errorf("failed to validate address format: %w", err)
	}
	if !matched {
		return fmt.Errorf("address must contain only hexadecimal characters")
	}

	return nil
}

// ValidateCoinType validates a Sui coin type format
func ValidateCoinType(coinType string) error {
	if coinType == "" {
		return fmt.Errorf("coin type cannot be empty")
	}

	// Coin types should follow the format: address::module::type
	// Example: 0x2::sui::SUI
	parts := strings.Split(coinType, "::")
	if len(parts) != 3 {
		return fmt.Errorf("coin type must follow format: address::module::type")
	}

	// Validate address part
	address := strings.TrimPrefix(parts[0], "0x")
	if len(address) == 0 {
		return fmt.Errorf("coin type address cannot be empty")
	}

	// Address can be shortened (e.g., 0x2) or full length
	matched, err := regexp.MatchString("^[0-9a-fA-F]+$", address)
	if err != nil {
		return fmt.Errorf("failed to validate coin type address: %w", err)
	}
	if !matched {
		return fmt.Errorf("coin type address must be hexadecimal")
	}

	// Validate module name
	if parts[1] == "" {
		return fmt.Errorf("coin type module cannot be empty")
	}
	matched, err = regexp.MatchString("^[a-z_][a-z0-9_]*$", parts[1])
	if err != nil {
		return fmt.Errorf("failed to validate module name: %w", err)
	}
	if !matched {
		return fmt.Errorf("invalid module name format")
	}

	// Validate type name
	if parts[2] == "" {
		return fmt.Errorf("coin type name cannot be empty")
	}
	matched, err = regexp.MatchString("^[A-Z][a-zA-Z0-9_]*$", parts[2])
	if err != nil {
		return fmt.Errorf("failed to validate type name: %w", err)
	}
	if !matched {
		return fmt.Errorf("invalid type name format")
	}

	return nil
}

// ValidateLimit validates query limit parameters
func ValidateLimit(limit int, min, max int) error {
	if limit < min {
		return fmt.Errorf("limit must be at least %d", min)
	}
	if limit > max {
		return fmt.Errorf("limit cannot exceed %d", max)
	}
	return nil
}

// NormalizeCoinType normalizes a coin type to a consistent format
func NormalizeCoinType(coinType string) string {
	// Ensure consistent formatting
	return strings.ToLower(strings.TrimSpace(coinType))
}

// NormalizeAddress normalizes an address to a consistent format
func NormalizeAddress(address string) string {
	// Remove 0x prefix and convert to lowercase
	address = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(address)), "0x")

	// Pad to 64 characters if needed
	if len(address) < 64 {
		address = strings.Repeat("0", 64-len(address)) + address
	}

	return "0x" + address
}
