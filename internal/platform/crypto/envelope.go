package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const (
	envelopeVersionPrefix = "v1:"
	minMasterKeyLen       = 16
	aes256KeyLen          = 32
)

// EnvelopeCipher encrypts and decrypts short secrets (such as TOTP seeds and
// external API keys) using AES-256-GCM with domain-bound associated data.
type EnvelopeCipher struct {
	aead cipher.AEAD
}

// NewEnvelopeCipher constructs an AES-256-GCM cipher from a 32-byte key.
func NewEnvelopeCipher(key []byte) (*EnvelopeCipher, error) {
	if len(key) != aes256KeyLen {
		return nil, fmt.Errorf("envelope key must be %d bytes", aes256KeyLen)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("init aes block: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("init gcm: %w", err)
	}
	return &EnvelopeCipher{aead: aead}, nil
}

// DeriveEnvelopeCipher derives a 32-byte AES-256 key from a raw master key string
// (hex, base64, or passphrase with at least 16 bytes) and returns an EnvelopeCipher.
func DeriveEnvelopeCipher(rawMasterKey string) (*EnvelopeCipher, error) {
	trimmed := strings.TrimSpace(rawMasterKey)
	if len(trimmed) < minMasterKeyLen {
		return nil, fmt.Errorf("master key must be at least %d characters", minMasterKeyLen)
	}
	// Hash with a domain separator so any valid master key encoding maps cleanly to 32 bytes.
	sum := sha256.Sum256([]byte("solomast:envelope:v1:" + trimmed))
	return NewEnvelopeCipher(sum[:])
}

// Encrypt seals plaintext under aad and returns a versioned base64url envelope string.
func (c *EnvelopeCipher) Encrypt(plaintext, aad string) (string, error) {
	if plaintext == "" {
		return "", errors.New("plaintext must not be empty")
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	sealed := c.aead.Seal(nonce, nonce, []byte(plaintext), []byte(aad))
	return envelopeVersionPrefix + base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Decrypt authenticates and opens a versioned envelope produced by Encrypt.
func (c *EnvelopeCipher) Decrypt(envelope, aad string) (string, error) {
	encoded, ok := strings.CutPrefix(envelope, envelopeVersionPrefix)
	if !ok {
		return "", errors.New("unsupported envelope version")
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("decode envelope: %w", err)
	}
	nonceSize := c.aead.NonceSize()
	if len(raw) <= nonceSize {
		return "", errors.New("truncated envelope ciphertext")
	}
	nonce, ciphertext := raw[:nonceSize], raw[nonceSize:]
	plain, err := c.aead.Open(nil, nonce, ciphertext, []byte(aad))
	if err != nil {
		return "", fmt.Errorf("decrypt envelope: %w", err)
	}
	return string(plain), nil
}

// HashToken returns the lowercase SHA-256 hex digest of a high-entropy bearer,
// session, challenge, or recovery token so raw secrets are never persisted.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// RandomToken returns a URL-safe base64 token containing numBytes of CSPRNG entropy.
func RandomToken(numBytes int) (string, error) {
	if numBytes <= 0 {
		return "", errors.New("token byte length must be positive")
	}
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
