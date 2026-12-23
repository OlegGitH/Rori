package api

import (
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestClientAddressTrustsForwardedHeaderOnlyBehindAProxy(t *testing.T) {
	r := httptest.NewRequest("GET", "/v1/projects", nil)
	r.RemoteAddr = "10.0.0.5:4433"
	r.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.1")
	s := &Server{}
	if got := s.clientAddress(r); got != "10.0.0.5" {
		t.Fatalf("without TrustProxy the socket address must win, got %s", got)
	}
	s.TrustProxy = true
	if got := s.clientAddress(r); got != "10.0.0.5" {
		t.Fatal("Legacy boolean must not trust arbitrary forwarding", got)
	}
	s.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	if got := s.clientAddress(r); got != "203.0.113.7" {
		t.Fatalf("behind a proxy the first forwarded address must win, got %s", got)
	}
	r.Header.Set("X-Forwarded-For", "not-an-ip")
	if got := s.clientAddress(r); got != "10.0.0.5" {
		t.Fatalf("a malformed forwarded header is ignored, got %s", got)
	}
	if bearerToken(httptest.NewRequest("GET", "/", nil)) != "" || authMethodOf(httptest.NewRequest("GET", "/", nil)) != "none" {
		t.Fatal("no credential must classify as none")
	}
	withToken := httptest.NewRequest("GET", "/", nil)
	withToken.Header.Set("Authorization", "Bearer jv_pat_abc")
	if authMethodOf(withToken) != "bearer" {
		t.Fatal("a personal token must classify as bearer")
	}
}
