package vault

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestSealOpenAndAuthentication(t *testing.T) {
	c, err := New(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	sealed, nonce, err := c.Seal("cred-1", "openai", "sk-secret-value")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("sk-secret-value")) {
		t.Fatal("ciphertext contains plaintext")
	}
	plain, err := c.Open("cred-1", "openai", sealed, nonce)
	if err != nil || plain != "sk-secret-value" {
		t.Fatalf("open = %q, %v", plain, err)
	}
	sealed[0] ^= 1
	if _, err = c.Open("cred-1", "openai", sealed, nonce); err == nil {
		t.Fatal("tampered credential decrypted")
	}
	sealed[0] ^= 1
	if _, err = c.Open("cred-1", "gemini", sealed, nonce); err == nil {
		t.Fatal("wrong provider decrypted")
	}
}

func TestKeyLength(t *testing.T) {
	if _, err := New(make([]byte, 31)); err == nil {
		t.Fatal("short key accepted")
	}
}

func TestLoadFromEnvironmentAndFilePrecedence(t *testing.T) {
	envKey := bytes.Repeat([]byte{1}, 32)
	fileKey := bytes.Repeat([]byte{2}, 32)
	t.Setenv("JARVIS_VAULT_KEY", base64.StdEncoding.EncodeToString(envKey))
	path := filepath.Join(t.TempDir(), "vault.key")
	if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(fileKey)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JARVIS_VAULT_KEY_FILE", path)
	cipher, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	sealed, nonce, err := cipher.Seal("cred", "openai", "secret")
	if err != nil {
		t.Fatal(err)
	}
	fileCipher, _ := New(fileKey)
	if plain, err := fileCipher.Open("cred", "openai", sealed, nonce); err != nil || plain != "secret" {
		t.Fatalf("file key did not take precedence: %q, %v", plain, err)
	}
}

func TestLoadRejectsMissingAndMalformedKeys(t *testing.T) {
	t.Setenv("JARVIS_VAULT_KEY", "")
	t.Setenv("JARVIS_VAULT_KEY_FILE", "")
	if _, err := Load(); err == nil {
		t.Fatal("missing key accepted")
	}
	t.Setenv("JARVIS_VAULT_KEY", "not-base64")
	if _, err := Load(); err == nil {
		t.Fatal("malformed key accepted")
	}
	t.Setenv("JARVIS_VAULT_KEY", base64.StdEncoding.EncodeToString(make([]byte, 31)))
	if _, err := Load(); err == nil {
		t.Fatal("wrong-length key accepted")
	}
}
