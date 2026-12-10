package password

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestHashAndVerify(t *testing.T) {
	hasher, err := New(bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := hasher.Hash("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(encoded, "correct horse") {
		t.Fatal("password hash contains plaintext")
	}
	match, err := hasher.Verify(encoded, "correct horse battery staple")
	if err != nil || !match {
		t.Fatalf("verify current hash: match=%v err=%v", match, err)
	}
	match, err = hasher.Verify(encoded, "wrong")
	if err != nil || match {
		t.Fatalf("wrong password: match=%v err=%v", match, err)
	}
}

func TestVerifyRejectsMalformedHashes(t *testing.T) {
	hasher, err := New(bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for _, encoded := range []string{"", "not-a-hash", "$2a$99$invalid"} {
		_, err := hasher.Verify(encoded, "password")
		if !errors.Is(err, ErrInvalidHash) {
			t.Fatalf("Verify(%q) error = %v", encoded, err)
		}
	}
}
