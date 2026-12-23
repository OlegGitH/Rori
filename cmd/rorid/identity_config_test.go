package main

import (
	"github.com/OlegGitH/Rori/internal/identity"
	"testing"
)

func TestProductionIdentityRequiresExplicitSecureSigningKeys(t *testing.T) {
	called := false
	deps := serviceDependencies{newIdentity: func(c identity.WorkOSConfig) (identity.Verifier, error) { called = true; return testVerifier{}, nil }}
	for _, endpoint := range []string{"", "http://api.workos.com/sso/jwks/client_test", "https://user:secret@api.workos.com/keys", "https://api.workos.com/keys#fragment"} {
		if _, err := loadIdentity(identity.WorkOSConfig{Issuer: "https://api.workos.com", Audience: "client_test", JWKSURL: endpoint}, "production", deps); err == nil {
			t.Fatal("unsafe production key discovery accepted")
		}
	}
	if called {
		t.Fatal("invalid config reached verifier constructor")
	}
	if _, err := loadIdentity(identity.WorkOSConfig{Issuer: "https://api.workos.com", Audience: "client_test", JWKSURL: "https://api.workos.com/sso/jwks/client_test"}, "production", deps); err != nil || !called {
		t.Fatal("explicit signing-key contract rejected", err)
	}
}
