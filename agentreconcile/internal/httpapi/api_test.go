package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCredentialValidation(t *testing.T) {
	hash := sha256.Sum256([]byte("synthetic-long-service-token-123"))
	raw, _ := json.Marshal([]Credential{{TenantID: "tenant", SHA256: hex.EncodeToString(hash[:]), Scopes: []string{"read"}}})
	cs, e := Credentials(string(raw))
	if e != nil {
		t.Fatal(e)
	}
	api := API{Credentials: cs}
	for _, tc := range []struct {
		token, scope string
		want         bool
	}{{"synthetic-long-service-token-123", "read", true}, {"wrong-long-service-token-123", "read", false}, {"synthetic-long-service-token-123", "approve", false}, {"", "read", false}} {
		r := httptest.NewRequest("GET", "/v1/operations", nil)
		r.Header.Set("Authorization", "Bearer "+tc.token)
		_, ok := api.principal(r, tc.scope)
		if ok != tc.want {
			t.Fatal(tc)
		}
	}
	for _, raw := range []string{"", "[]", `[{"tenant_id":"x","token_sha256":"bad","scopes":["read"]}]`, `[{"tenant_id":"x","token_sha256":"` + hex.EncodeToString(hash[:]) + `","scopes":["root"]}]`} {
		if _, e = Credentials(raw); e == nil {
			t.Fatal("invalid credential config accepted")
		}
	}
}
func TestStrictDecoding(t *testing.T) {
	for _, tc := range []struct {
		body string
		want bool
	}{{`{"action":"recheck"}`, true}, {`{"action":"recheck"} {}`, false}, {`{"url":"http://169.254.169.254"}`, false}, {strings.Repeat("x", 40000), false}, {`{"action":`, false}} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
		w := httptest.NewRecorder()
		var v struct {
			Action string `json:"action"`
		}
		if got := strict(w, r, &v); got != tc.want {
			t.Fatal(got, tc)
		}
	}
}
func FuzzStrictDecode(f *testing.F) {
	f.Add(`{"action":"recheck"}`)
	f.Fuzz(func(t *testing.T, body string) {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		var v struct {
			Action string `json:"action"`
		}
		_ = strict(httptest.NewRecorder(), r, &v)
	})
}
func TestMetricsHandlerRequiresMetricsScope(t *testing.T) {
	metrics := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("agentreconcile_provider_requests_total 1\n"))
	})
	hash := func(token string) string { sum := sha256.Sum256([]byte(token)); return hex.EncodeToString(sum[:]) }
	handler := MetricsHandler([]Credential{{TenantID: "t", SHA256: hash("metrics-scoped-token-0123456789"), Scopes: []string{"metrics"}}, {TenantID: "t", SHA256: hash("write-scoped-token-0123456789ab"), Scopes: []string{"write"}}}, metrics)
	for _, tc := range []struct {
		path, token string
		want        int
	}{{"/metrics", "metrics-scoped-token-0123456789", 200}, {"/metrics", "write-scoped-token-0123456789ab", 401}, {"/metrics", "", 401}, {"/healthz", "", 200}, {"/v1/operations", "metrics-scoped-token-0123456789", 404}} {
		r := httptest.NewRequest("GET", tc.path, nil)
		if tc.token != "" {
			r.Header.Set("Authorization", "Bearer "+tc.token)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatal(tc, w.Code)
		}
	}
}

func TestOperationTypeRouting(t *testing.T) {
	api := API{Types: map[string][]string{"stripe": {"refund.create"}}}
	for _, tc := range []struct {
		provider, kind string
		want           bool
	}{{"stripe", "refund.create", true}, {"stripe", "ticket.create", false}, {"plain", "ticket.create", true}, {"plain", "refund.create", false}} {
		if got := api.accepts(tc.provider, tc.kind); got != tc.want {
			t.Fatal(tc)
		}
	}
}
