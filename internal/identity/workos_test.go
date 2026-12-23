package identity

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func jwtPart(value any) string {
	data, _ := json.Marshal(value)
	return base64.RawURLEncoding.EncodeToString(data)
}
func signedJWT(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	header := jwtPart(map[string]any{"alg": "RS256", "kid": "key-1", "typ": "JWT", "extra": "accepted"})
	payload := jwtPart(claims)
	digest := sha256.Sum256([]byte(header + "." + payload))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return header + "." + payload + "." + base64.RawURLEncoding.EncodeToString(signature)
}
func TestWorkOSVerifierStrictClaimsAndSignature(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{"kid": "key-1", "kty": "RSA", "use": "sig", "alg": "RS256", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": "AQAB"}}})
	}))
	defer server.Close()
	verifier, err := NewWorkOSVerifier(WorkOSConfig{Issuer: "https://issuer.test", Audience: "jarvis", JWKSURL: server.URL, CacheTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	claims := map[string]any{"iss": "https://issuer.test", "aud": "jarvis", "sub": "user_1", "org_id": "org_1", "sid": "session_1", "role": "admin", "permissions": []string{"read"}, "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "jti": "extra-is-allowed"}
	parsed, err := verifier.Verify(context.Background(), signedJWT(t, key, claims))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.UserID != "user_1" || parsed.OrganizationID != "org_1" || parsed.SessionID != "session_1" {
		t.Fatalf("claims=%+v", parsed)
	}
	claims["aud"] = []string{"another-service", "jarvis"}
	if _, err = verifier.Verify(context.Background(), signedJWT(t, key, claims)); err != nil {
		t.Fatalf("audience array was rejected: %v", err)
	}
	claims["aud"] = "jarvis"
	for name, mutate := range map[string]func(map[string]any){"issuer": func(c map[string]any) { c["iss"] = "bad" }, "audience": func(c map[string]any) { c["aud"] = "other" }, "organization": func(c map[string]any) { delete(c, "org_id") }, "session": func(c map[string]any) { delete(c, "sid") }, "expired": func(c map[string]any) { c["exp"] = now.Add(-time.Minute).Unix() }} {
		t.Run(name, func(t *testing.T) {
			copy := map[string]any{}
			for k, v := range claims {
				copy[k] = v
			}
			mutate(copy)
			if _, err := verifier.Verify(context.Background(), signedJWT(t, key, copy)); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}
	tampered := signedJWT(t, key, claims)
	position := len(tampered) - 10
	replacement := byte('A')
	if tampered[position] == replacement {
		replacement = 'B'
	}
	tampered = tampered[:position] + string(replacement) + tampered[position+1:]
	if _, err = verifier.Verify(context.Background(), tampered); err == nil {
		t.Fatal("tampered token accepted")
	}
}

func TestNewWorkOSVerifierRejectsIncompleteConfiguration(t *testing.T) {
	for _, config := range []WorkOSConfig{{}, {Issuer: "https://issuer.test"}, {Audience: "jarvis"}} {
		if _, err := NewWorkOSVerifier(config); err == nil {
			t.Fatalf("incomplete config accepted: %+v", config)
		}
	}
}

func TestWebhookSignatureAndFreshness(t *testing.T) {
	body := []byte(`{"id":"evt_1"}`)
	secret := "whsec_test"
	now := time.Now().UTC().Truncate(time.Second)
	mac := hmacForTest(secret, now.Unix(), body)
	header := "t=" + strconv.FormatInt(now.Unix(), 10) + ",v1=" + mac
	if err := VerifyWebhook(body, header, secret, now); err != nil {
		t.Fatal(err)
	}
	if err := VerifyWebhook(body, header, secret, now.Add(6*time.Minute)); err == nil {
		t.Fatal("stale signature accepted")
	}
	if err := VerifyWebhook([]byte(`{"id":"changed"}`), header, secret, now); err == nil {
		t.Fatal("tampered body accepted")
	}
}

func hmacForTest(secret string, timestamp int64, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(strconv.FormatInt(timestamp, 10)))
	m.Write([]byte("."))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}
