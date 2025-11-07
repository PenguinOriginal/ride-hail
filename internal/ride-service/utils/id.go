package utils

import (
    "crypto/rand"
    "encoding/hex"
    "fmt"
)

// GenerateID generates a random ID similar to UUID v4
func GenerateID() string {
    b := make([]byte, 16)
    _, err := rand.Read(b)
    if err != nil {
        panic(fmt.Errorf("failed to generate random ID: %v", err))
    }
    
    // Set version (4) and variant (2) bits
    b[6] = (b[6] & 0x0f) | 0x40 // Version 4
    b[8] = (b[8] & 0x3f) | 0x80 // Variant 2
    
    return hex.EncodeToString(b)
}