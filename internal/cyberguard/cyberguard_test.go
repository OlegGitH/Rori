package cyberguard

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

func signedSnapshot(t *testing.T, now time.Time) (EnforcementSnapshot, string, ed25519.PrivateKey) {
	t.Helper()
	public, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	pin := base64.RawStdEncoding.EncodeToString(public)
	s := EnforcementSnapshot{AssetID: "asset", Generation: "fixture", PublicKey: pin, IssuedAt: now, ValidUntil: now.Add(time.Minute), Policies: []EnforcementPolicy{{ID: "policy", AssetID: "asset", Hash: "proposal-hash", Action: "block_ip", Address: "192.0.2.10", Until: now.Add(30 * time.Second)}}}
	s.Signature = base64.RawStdEncoding.EncodeToString(ed25519.Sign(key, []byte(Digest(s.SigningContent()))))
	return s, pin, key
}
func TestCanonicalDigestSurvivesJSONStorage(t *testing.T) {
	a := json.RawMessage(`{"z":2,"a":{"c":1,"b":2}}`)
	b := json.RawMessage(`{"a":{"b":2,"c":1},"z":2}`)
	if Digest(a) != Digest(b) {
		t.Fatal("JSON key order changed integrity hash")
	}
}
func TestSignedAdmission(t *testing.T) {
	now := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	s, pin, key := signedSnapshot(t, now)
	var a Admission
	if !a.Load(s, pin) {
		t.Fatal("valid signature refused")
	}
	if v := a.Check("192.0.2.10", now); v.Status != 403 || v.RetryAfter != 31 {
		t.Fatal(v)
	}
	if v := a.Check("192.0.2.11", now); v.Status != 200 {
		t.Fatal(v)
	}
	if v := a.Check("192.0.2.10", now.Add(30*time.Second)); v.Status != 200 {
		t.Fatal("local expiry", v)
	}
	tampered := s
	tampered.AssetID = "other"
	if a.Load(tampered, pin) {
		t.Fatal("tampered snapshot loaded")
	}
	old := s
	old.IssuedAt = now.Add(-time.Second)
	old.Signature = base64.RawStdEncoding.EncodeToString(ed25519.Sign(key, []byte(Digest(old.SigningContent()))))
	if a.Load(old, pin) {
		t.Fatal("older snapshot replaced newer policy")
	}
}
func TestRateLimitAndSnapshotExpiry(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Minute)
	s, pin, key := signedSnapshot(t, now)
	s.Policies[0].Action = "rate_limit"
	s.Policies[0].LimitPerMinute = 2
	s.Policies[0].Until = now.Add(time.Hour)
	s.Signature = base64.RawStdEncoding.EncodeToString(ed25519.Sign(key, []byte(Digest(s.SigningContent()))))
	var a Admission
	if !a.Load(s, pin) {
		t.Fatal("load")
	}
	for i := 0; i < 2; i++ {
		if a.Check("192.0.2.10", now).Status != 200 {
			t.Fatal("premature restriction")
		}
	}
	if a.Check("192.0.2.10", now).Status != 429 {
		t.Fatal("not rate limited")
	}
	if a.Check("192.0.2.10", now.Add(time.Minute)).Status != 200 {
		t.Fatal("stale snapshot still restricted")
	}
}
func TestClientAddressRejectsSpoofedForwarding(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	for _, c := range []struct{ remote, header, want string }{{"192.0.2.1:42", "198.51.100.9", "192.0.2.1"}, {"10.0.0.1:42", "198.51.100.9, 10.0.0.2", "198.51.100.9"}, {"10.0.0.1:42", "192.0.2.9, 198.51.100.8", "198.51.100.8"}, {"10.0.0.1:42", "invalid", "10.0.0.1"}} {
		if got := ClientAddress(c.remote, c.header, trusted); got != c.want {
			t.Fatal(c, got)
		}
	}
	if _, e := ParseTrustedProxies("0.0.0.0/nonsense"); e == nil {
		t.Fatal("invalid CIDR accepted")
	}
}
func TestGatewayCannotRestrictAnotherAsset(t *testing.T) {
	now := time.Now().UTC()
	s, pin, _ := signedSnapshot(t, now)
	g := Gateway{AssetID: "other", PinnedKey: pin}
	if g.Load(s) == nil {
		t.Fatal("foreign snapshot loaded")
	}
}
func TestGatewayActualNetworkVerification(t *testing.T) {
	now := time.Now().UTC()
	s, pin, key := signedSnapshot(t, now)
	s.Policies[0].Address = "127.0.0.1"
	s.Signature = base64.RawStdEncoding.EncodeToString(ed25519.Sign(key, []byte(Digest(s.SigningContent()))))
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("probe reached application") }))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)
	g := Gateway{AssetID: "asset", PinnedKey: pin, Upstream: u}
	if e := g.Load(s); e != nil {
		t.Fatal(e)
	}
	target := httptest.NewServer(g.Handler())
	defer target.Close()
	r, e := VerifyTarget(t.Context(), target.URL, EnforcementReport{ProposalID: "policy", Hash: "proposal-hash", Synthetic: true}, 1)
	if e != nil || r.ResponseStatus != 403 || r.ClientAddress != "127.0.0.1" || r.RequestID == "" {
		t.Fatal(r, e)
	}
	s.Policies = []EnforcementPolicy{}
	s.IssuedAt = time.Now()
	s.ValidUntil = s.IssuedAt.Add(time.Minute)
	s.Signature = base64.RawStdEncoding.EncodeToString(ed25519.Sign(key, []byte(Digest(s.SigningContent()))))
	if e = g.Load(s); e != nil {
		t.Fatal(e)
	}
	r, e = VerifyTarget(t.Context(), target.URL, r, 1)
	if e != nil || r.ResponseStatus != 204 || r.Outcome != "allowed" {
		t.Fatal("restore", r, e)
	}
}
func TestProtocolDoesNotFollowCredentialRedirects(t *testing.T) {
	called := false
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	defer second.Close()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, second.URL, 307) }))
	defer first.Close()
	c := ProtocolClient{Origin: first.URL, Token: "jv_col_fixture"}
	if e := c.Call(context.Background(), "/v1/cyberguard/collector/identity", "GET", nil, nil); e == nil || called {
		t.Fatal("credential redirect followed", e)
	}
}
func TestVendorNormalizationAndSecretRedaction(t *testing.T) {
	now := time.Now().UTC()
	for _, vendor := range []string{"wazuh", "suricata", "crowdsec"} {
		raw := `{"timestamp":"` + now.Format(time.RFC3339Nano) + `","id":"example","event_type":"alert","flow_id":999999999999999999,"alert":{"signature":"fixture","signature_id":22},"rule":{"id":"1","description":"fixture","level":12},"scenario":"fixture","password":"never-forward-this"}`
		o, e := NormalizeVendor(vendor, []byte(raw), now)
		if e != nil {
			t.Fatal(vendor, e)
		}
		data, _ := json.Marshal(o)
		if strings.Contains(string(data), "never-forward-this") {
			t.Fatal("raw secret leaked")
		}
	}
	o := Sanitize(ObservationInput{Summary: "Bearer secret-secret-secret-secret", Attributes: map[string]string{"detail": "sk-abcdefghijklmnopabcdefghijklmnop"}})
	raw, _ := json.Marshal(o)
	if strings.Contains(string(raw), "secret-secret-secret") || strings.Contains(string(raw), "sk-abcdef") {
		t.Fatal("redaction", string(raw))
	}
}
func TestIntelligenceIsSignedBoundedAndStructural(t *testing.T) {
	public, key, _ := ed25519.GenerateKey(rand.Reader)
	pin := base64.RawStdEncoding.EncodeToString(public)
	now := time.Now().UTC()
	p := SignedIntelligence{PublicKey: pin, Content: Intelligence{Version: 1, ID: "fixture", Kind: "auth.failed", Threshold: 5, WindowSeconds: 60, Severity: "medium", IssuedAt: now, ExpiresAt: now.Add(time.Hour)}}
	p.Signature = base64.RawStdEncoding.EncodeToString(ed25519.Sign(key, []byte(Digest(p.Content))))
	if !p.Verify(pin, now) {
		t.Fatal("valid package rejected")
	}
	p.Content.Threshold = 1
	if p.Verify(pin, now) {
		t.Fatal("tampered package accepted")
	}
	if p.Verify(pin, now.Add(2*time.Hour)) {
		t.Fatal("expired package accepted")
	}
}
func TestReceiptIntegrity(t *testing.T) {
	public, key, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now().UTC().Truncate(time.Microsecond)
	content := ReceiptContent{ProposalID: "fixture", Operation: "verified", PreviousHash: "previous", Evidence: json.RawMessage(`{"synthetic":true}`), CreatedAt: now}
	hash := Digest(content)
	r := Receipt{ProposalID: content.ProposalID, Operation: content.Operation, PreviousHash: content.PreviousHash, Evidence: content.Evidence, CreatedAt: now, Hash: hash, PublicKey: base64.RawStdEncoding.EncodeToString(public), Signature: base64.RawStdEncoding.EncodeToString(ed25519.Sign(key, []byte(hash)))}
	if !VerifyReceipt(r) {
		t.Fatal("valid receipt rejected")
	}
	r.Operation = "restored"
	if VerifyReceipt(r) {
		t.Fatal("altered receipt accepted")
	}
}
func TestVendorOffsetsAndTrailingData(t *testing.T) {
	now := time.Now().UTC()
	raw := []byte(`{"timestamp":"` + now.Format("2006-01-02T15:04:05.999999-0700") + `","id":"fixture","rule":{"id":"1","description":"fixture"}}`)
	if _, e := NormalizeVendor("wazuh", raw, now); e != nil {
		t.Fatal("real exported offset rejected", e)
	}
	if _, e := NormalizeVendor("wazuh", append(raw, []byte(` {"extra":true}`)...), now); e == nil {
		t.Fatal("trailing JSON accepted")
	}
}
func TestVendorMissingTimestampIsExplicit(t *testing.T) {
	now := time.Now().UTC()
	o, e := NormalizeVendor("crowdsec", []byte(`{"id":"one","scenario":"fixture"}`), now)
	if e != nil || o.Attributes["timestamp_basis"] != "received_time; source occurrence time unavailable" {
		t.Fatal("receive time misrepresented as source time", o, e)
	}
	o, e = NormalizeVendor("crowdsec", []byte(`{"id":"one","scenario":"fixture","created_at":"`+now.Format(time.RFC3339Nano)+`"}`), now)
	if e != nil || o.Attributes["timestamp_basis"] != "source:created_at" {
		t.Fatal("source timestamp lost", o, e)
	}
}
