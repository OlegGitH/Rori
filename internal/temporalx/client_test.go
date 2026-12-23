package temporalx

import (
	"crypto/tls"
	"testing"
)

func TestDialOptionsValidationAndTLS(t *testing.T) {
	for _, config := range []Config{{}, {Address: "localhost:7233"}, {Namespace: "jarvis"}, {Address: "  ", Namespace: "jarvis"}} {
		if _, err := dialOptions(config); err == nil {
			t.Fatalf("config should fail: %#v", config)
		}
	}
	plain, err := dialOptions(Config{Address: "temporal:7233", Namespace: "jarvis"})
	if err != nil || plain.HostPort != "temporal:7233" || plain.Namespace != "jarvis" || plain.ConnectionOptions.TLS != nil || plain.Credentials != nil {
		t.Fatalf("plain options = %#v, %v", plain, err)
	}
	serverTLS, err := dialOptions(Config{Address: "cloud:7233", Namespace: "tenant", ServerName: "cloud.example"})
	if err != nil || serverTLS.ConnectionOptions.TLS == nil || serverTLS.ConnectionOptions.TLS.ServerName != "cloud.example" || serverTLS.ConnectionOptions.TLS.MinVersion != tls.VersionTLS12 {
		t.Fatalf("server TLS options = %#v, %v", serverTLS, err)
	}
	apiKey, err := dialOptions(Config{Address: "cloud:7233", Namespace: "tenant", APIKey: "secret", ServerName: "cloud.example"})
	if err != nil || apiKey.Credentials == nil || apiKey.ConnectionOptions.TLS == nil || apiKey.ConnectionOptions.TLS.ServerName != "cloud.example" {
		t.Fatalf("API key options = %#v, %v", apiKey, err)
	}
}
