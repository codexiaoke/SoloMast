package crypto_test

import (
	"testing"

	"solomast/internal/platform/crypto"
)

func TestHashAndVerifyPassword(t *testing.T) {
	t.Parallel()

	encoded, err := crypto.HashPassword("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	ok, err := crypto.VerifyPassword("correct-horse-battery-staple", encoded)
	if err != nil || !ok {
		t.Fatalf("VerifyPassword valid password: ok=%v err=%v", ok, err)
	}

	ok, err = crypto.VerifyPassword("wrong-password", encoded)
	if err != nil || ok {
		t.Fatalf("VerifyPassword wrong password: ok=%v err=%v", ok, err)
	}
}
