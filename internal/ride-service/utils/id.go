package utils

import (
	"crypto/rand"
	"fmt"
)

// GenerateID generates a random ID in UUID v4 format
func GenerateID() string {
	b := make([]byte, 16)
	_, err := rand.Read(b)
	if err != nil {
		panic(fmt.Errorf("failed to generate random ID: %v", err))
	}

	// Set version (4) and variant (2) bits
	b[6] = (b[6] & 0x0f) | 0x40 // Version 4
	b[8] = (b[8] & 0x3f) | 0x80 // Variant 2

	// Format: 8-4-4-4-12 (UUID standard)
	return fmt.Sprintf("%x-%x-%x-%x-%x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
