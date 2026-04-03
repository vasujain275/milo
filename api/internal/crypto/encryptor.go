package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
)

var ErrDecryptionFailed = errors.New("decryption failed: data may be tampered")

// TokenEncryptor handles AES-256-GCM encryption for provider tokens
type TokenEncryptor struct {
	aead cipher.AEAD
}

// NewTokenEncryptor creates an encryptor from a secret key
func NewTokenEncryptor(secret string) (*TokenEncryptor, error) {
	if secret == "" {
		return nil, errors.New("encryption secret is required")
	}

	// Derive 32-byte key using SHA-256
	key := sha256.Sum256([]byte(secret))

	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, fmt.Errorf("create cipher: %w", err)
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create GCM: %w", err)
	}

	return &TokenEncryptor{aead: aead}, nil
}

// Encrypt returns base64(nonce || ciphertext || tag) and the base64 nonce
func (e *TokenEncryptor) Encrypt(plaintext string) (ciphertext string, nonce string, err error) {
	if plaintext == "" {
		return "", "", nil
	}

	nonceBytes := make([]byte, e.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonceBytes); err != nil {
		return "", "", fmt.Errorf("generate nonce: %w", err)
	}

	ciphertextBytes := e.aead.Seal(nil, nonceBytes, []byte(plaintext), nil)

	// Prepend nonce to ciphertext for storage
	combined := append(nonceBytes, ciphertextBytes...)

	return base64.StdEncoding.EncodeToString(combined),
		base64.StdEncoding.EncodeToString(nonceBytes),
		nil
}

// Decrypt expects base64(nonce || ciphertext || tag)
func (e *TokenEncryptor) Decrypt(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}

	combined, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("decode base64: %w", err)
	}

	nonceSize := e.aead.NonceSize()
	if len(combined) < nonceSize {
		return "", ErrDecryptionFailed
	}

	nonce := combined[:nonceSize]
	ciphertext := combined[nonceSize:]

	plaintext, err := e.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", ErrDecryptionFailed
	}

	return string(plaintext), nil
}

// EncryptWithNonce encrypts using a specific nonce (for token updates)
func (e *TokenEncryptor) EncryptWithNonce(plaintext string, nonceB64 string) (string, error) {
	if plaintext == "" {
		return "", nil
	}

	nonceBytes, err := base64.StdEncoding.DecodeString(nonceB64)
	if err != nil {
		return "", fmt.Errorf("decode nonce: %w", err)
	}

	if len(nonceBytes) != e.aead.NonceSize() {
		return "", errors.New("invalid nonce size")
	}

	ciphertextBytes := e.aead.Seal(nil, nonceBytes, []byte(plaintext), nil)
	combined := append(nonceBytes, ciphertextBytes...)

	return base64.StdEncoding.EncodeToString(combined), nil
}
