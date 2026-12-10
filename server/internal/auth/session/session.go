// Package session creates opaque refresh tokens and their SHA-256 digests.
package session

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
)

const tokenLength = 32

// Generate creates a high-entropy bearer value and its SHA-256 digest for storage.
func Generate() (string, []byte, error) {
	return generate(rand.Reader)
}

func generate(random io.Reader) (string, []byte, error) {
	value := make([]byte, tokenLength)
	if _, err := io.ReadFull(random, value); err != nil {
		return "", nil, fmt.Errorf("generate refresh token: %w", err)
	}
	plain := base64.RawURLEncoding.EncodeToString(value)
	return plain, Hash(plain), nil
}

// Hash returns the fixed-size SHA-256 digest stored in refresh_tokens.token_hash.
func Hash(plain string) []byte {
	sum := sha256.Sum256([]byte(plain))
	return append([]byte(nil), sum[:]...)
}
