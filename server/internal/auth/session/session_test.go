package session

import (
	"bytes"
	"testing"
)

func TestGenerateStoresOnlyHash(t *testing.T) {
	plain, hash, err := generate(bytes.NewReader(bytes.Repeat([]byte{0x7f}, tokenLength)))
	if err != nil {
		t.Fatal(err)
	}
	if len(plain) < 40 || len(hash) != 32 {
		t.Fatalf("plain length=%d hash length=%d", len(plain), len(hash))
	}
	if bytes.Contains(hash, []byte(plain)) {
		t.Fatal("stored refresh hash contains plaintext")
	}
	if !bytes.Equal(hash, Hash(plain)) {
		t.Fatal("refresh-token hash is not deterministic")
	}
}
