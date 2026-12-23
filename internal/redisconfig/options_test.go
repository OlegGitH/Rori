package redisconfig

import (
	"context"
	"crypto/tls"
	"encoding/pem"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagedTrustVerifiesServerIdentity(t *testing.T) {
	server := httptest.NewTLSServer(nil)
	defer server.Close()
	file := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	address := server.Listener.Addr().String()
	options, err := Load("rediss://"+address, file, "")
	if err != nil {
		t.Fatal(err)
	}
	if options.TLSConfig.MinVersion < tls.VersionTLS12 || options.TLSConfig.InsecureSkipVerify {
		t.Fatal("unsafe TLS settings")
	}
	connection, err := (&tls.Dialer{Config: options.TLSConfig}).DialContext(context.Background(), "tcp", address)
	if err != nil {
		t.Fatal("managed CA not trusted", err)
	}
	connection.Close()
	wrong, _ := Load("rediss://"+address, file, "wrong.example")
	if connection, err := (&tls.Dialer{Config: wrong.TLSConfig}).DialContext(context.Background(), "tcp", address); err == nil {
		connection.Close()
		t.Fatal("server name mismatch accepted")
	}
}

func TestRedisConfigurationFailsClosed(t *testing.T) {
	invalid := filepath.Join(t.TempDir(), "invalid.pem")
	os.WriteFile(invalid, []byte("not a certificate"), 0600)
	for _, input := range []struct{ url, ca, name string }{
		{"rediss://example:6379?skip_verify=true", "", ""},
		{"redis://example:6379", invalid, ""},
		{"redis://example:6379", "", "example"},
		{"rediss://example:6379", invalid, ""},
		{"rediss://example:6379", "/no/such/ca", ""},
		{"redis://user:DO_NOT_LEAK@example:invalid", "", ""},
	} {
		_, err := Load(input.url, input.ca, input.name)
		if err == nil || strings.Contains(err.Error(), "DO_NOT_LEAK") {
			t.Fatalf("unsafe configuration result: %v", err)
		}
	}
	if options, err := Load("redis://127.0.0.1:6379", "", ""); err != nil || options.TLSConfig != nil {
		t.Fatal("local development compatibility changed")
	}
}

func TestBothRuntimeConsumersCanUseEnvironmentTrust(t *testing.T) {
	t.Setenv("REDIS_CA_CERT_FILE", "/no/such/ca")
	if _, err := FromEnvironment("rediss://example:6379"); err == nil {
		t.Fatal("configured trust silently ignored")
	}
}
