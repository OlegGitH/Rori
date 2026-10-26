// Package vault encrypts provider credentials before they reach PostgreSQL.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
)

const KeyVersion = 1

type Cipher struct{ aead cipher.AEAD }

func New(key []byte) (*Cipher, error) {
	if len(key) != 32 {
		return nil, errors.New("vault key must contain exactly 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Cipher{aead: aead}, nil
}

func Load() (*Cipher, error) {
	value := strings.TrimSpace(os.Getenv("JARVIS_VAULT_KEY"))
	if path := os.Getenv("JARVIS_VAULT_KEY_FILE"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read vault key: %w", err)
		}
		value = strings.TrimSpace(string(data))
	}
	if value == "" {
		return nil, errors.New("JARVIS_VAULT_KEY_FILE or JARVIS_VAULT_KEY is required")
	}
	key, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil, errors.New("vault key must be standard base64")
	}
	return New(key)
}

func aad(id, provider string) []byte { return []byte(id + "\x00" + provider) }

func (c *Cipher) Seal(id, provider, secret string) (ciphertext, nonce []byte, err error) {
	if c == nil || c.aead == nil {
		return nil, nil, errors.New("vault is unavailable")
	}
	nonce = make([]byte, c.aead.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return nil, nil, fmt.Errorf("create vault nonce: %w", err)
	}
	ciphertext = c.aead.Seal(nil, nonce, []byte(secret), aad(id, provider))
	return ciphertext, nonce, nil
}

func (c *Cipher) Open(id, provider string, ciphertext, nonce []byte) (string, error) {
	if c == nil || c.aead == nil {
		return "", errors.New("vault is unavailable")
	}
	plain, err := c.aead.Open(nil, nonce, ciphertext, aad(id, provider))
	if err != nil {
		return "", errors.New("credential authentication failed")
	}
	return string(plain), nil
}
