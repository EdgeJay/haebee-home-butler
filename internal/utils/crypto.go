package utils

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// RandomHex32 generates a cryptographically secure random 64-character
// lowercase hex string (32 random bytes), equivalent to `openssl rand -hex 32`.
func RandomHex32() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("crypto/rand: %w", err)
	}
	return hex.EncodeToString(b), nil
}
