package crypto_test

import (
	"strings"
	"testing"

	"solomast/internal/platform/crypto"
)

func TestEnvelopeCipherRoundTripAndAADBinding(t *testing.T) {
	t.Parallel()

	c, err := crypto.DeriveEnvelopeCipher("test-master-key-for-unit-tests-0123456789")
	if err != nil {
		t.Fatalf("DeriveEnvelopeCipher: %v", err)
	}

	aad := "usr_01j9abc0000000000000000000:totp"
	secret := "JBSWY3DPEHPK3PXP"

	env1, err := c.Encrypt(secret, aad)
	if err != nil {
		t.Fatalf("Encrypt #1: %v", err)
	}
	env2, err := c.Encrypt(secret, aad)
	if err != nil {
		t.Fatalf("Encrypt #2: %v", err)
	}
	if !strings.HasPrefix(env1, "v1:") {
		t.Fatalf("expected v1: prefix, got %q", env1)
	}
	if env1 == env2 {
		t.Fatalf("expected distinct nonces for identical plaintext")
	}
	if strings.Contains(env1, secret) {
		t.Fatalf("ciphertext must not contain plaintext secret")
	}

	got, err := c.Decrypt(env1, aad)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if got != secret {
		t.Fatalf("got %q, want %q", got, secret)
	}

	// Transplanting a ciphertext to a different user AAD must fail authentication.
	if _, err := c.Decrypt(env1, "usr_other:totp"); err == nil {
		t.Fatalf("expected AAD mismatch decryption to fail")
	}
}

func TestRandomTokenAndHashToken(t *testing.T) {
	t.Parallel()

	tok1, err := crypto.RandomToken(32)
	if err != nil {
		t.Fatalf("RandomToken #1: %v", err)
	}
	tok2, err := crypto.RandomToken(32)
	if err != nil {
		t.Fatalf("RandomToken #2: %v", err)
	}
	if tok1 == tok2 {
		t.Fatalf("expected unique random tokens")
	}

	h1 := crypto.HashToken(tok1)
	if len(h1) != 64 || h1 == tok1 {
		t.Fatalf("unexpected token hash %q", h1)
	}
	if crypto.HashToken(tok1) != h1 {
		t.Fatalf("HashToken is not deterministic")
	}
}
