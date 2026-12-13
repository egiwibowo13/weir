// Package crypto provides encryption, hashing and random tokens.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
)

const (
	keyBytes = 32
	// formatV1 is the first byte of a sealed value: version | nonce | ciphertext.
	formatV1 = 1
)

// ErrDecrypt is returned when a value cannot be authenticated and decrypted.
var ErrDecrypt = errors.New("crypto: cannot decrypt value")

// Cipher encrypts secrets with the master key using AES 256 GCM.
type Cipher struct {
	aead cipher.AEAD
}

// NewCipher builds a Cipher from a 32 byte key.
func NewCipher(key []byte) (*Cipher, error) {
	if len(key) != keyBytes {
		return nil, fmt.Errorf("crypto: key must be %d bytes", keyBytes)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("crypto: new cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("crypto: new gcm: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// Encrypt seals plaintext with a random nonce.
func (c *Cipher) Encrypt(plaintext []byte) []byte {
	out := make([]byte, 1+c.aead.NonceSize(), 1+c.aead.NonceSize()+len(plaintext)+c.aead.Overhead())
	out[0] = formatV1
	nonce := out[1:]
	_, _ = rand.Read(nonce) // never fails, it crashes the program instead
	return c.aead.Seal(out, nonce, plaintext, out[:1])
}

// Decrypt opens a value made by Encrypt.
func (c *Cipher) Decrypt(sealed []byte) ([]byte, error) {
	header := 1 + c.aead.NonceSize()
	if len(sealed) < header+c.aead.Overhead() || sealed[0] != formatV1 {
		return nil, ErrDecrypt
	}
	plaintext, err := c.aead.Open(nil, sealed[1:header], sealed[header:], sealed[:1])
	if err != nil {
		return nil, ErrDecrypt
	}
	return plaintext, nil
}

// HMAC returns HMAC SHA256 of data under key.
func HMAC(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}
