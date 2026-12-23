package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OlegGitH/Rori/internal/state"
)

func TestDecodeStrictJSON(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
		err  bool
	}{
		{name: "valid", body: `{"name":"Rori"}`, want: "Rori"},
		{name: "unknown field", body: `{"name":"Rori","authority":"root"}`, err: true},
		{name: "trailing value", body: `{"name":"Rori"}{}`, err: true},
		{name: "malformed", body: `{"name":`, err: true},
		{name: "oversized", body: `{"name":"` + strings.Repeat("a", 256<<10) + `"}`, err: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.body))
			response := httptest.NewRecorder()
			var value struct {
				Name string `json:"name"`
			}
			err := decode(response, req, &value)
			if tt.err && !errors.Is(err, state.ErrInvalid) {
				t.Fatalf("decode error = %v", err)
			}
			if !tt.err && (err != nil || value.Name != tt.want) {
				t.Fatalf("decode = %#v, %v", value, err)
			}
		})
	}
}

func TestNumber(t *testing.T) {
	for _, tt := range []struct {
		raw                string
		defaultValue, want int
		err                bool
	}{
		{raw: "", defaultValue: 20, want: 20},
		{raw: "0", defaultValue: 20, want: 0},
		{raw: "50", defaultValue: 20, want: 50},
		{raw: "-1", defaultValue: 20, err: true},
		{raw: "many", defaultValue: 20, err: true},
	} {
		req := httptest.NewRequest(http.MethodGet, "/?limit="+tt.raw, nil)
		got, err := number(req, "limit", tt.defaultValue)
		if tt.err && !errors.Is(err, state.ErrInvalid) {
			t.Fatalf("number(%q) error = %v", tt.raw, err)
		}
		if !tt.err && (err != nil || got != tt.want) {
			t.Fatalf("number(%q) = %d, %v; want %d", tt.raw, got, err, tt.want)
		}
	}
}

func TestAuthorizedRoleBoundaries(t *testing.T) {
	tests := []struct {
		role, method, path string
		want               bool
	}{
		{"admin", http.MethodDelete, "/v1/vault/credentials/id", true},
		{"viewer", http.MethodGet, "/v1/runs", true},
		{"viewer", http.MethodPost, "/v1/runs", false},
		{"viewer", http.MethodGet, "/v1/vault/credentials", false},
		{"operator", http.MethodPost, "/v1/runs", true},
		{"operator", http.MethodPost, "/v1/users", false},
		{"operator", http.MethodPost, "/v1/device-enrollments", false},
		{"operator", http.MethodPost, "/v1/devices", false},
		{"operator", http.MethodPatch, "/v1/devices/device-1", false},
		{"unknown", http.MethodGet, "/v1/runs", false},
		{"viewer", http.MethodGet, "/v1/settings", true},
		{"operator", http.MethodPut, "/v1/settings", false},
		{"admin", http.MethodPut, "/v1/settings", true},
		{"operator", http.MethodPost, "/v1/network/rules", false},
		{"operator", http.MethodPost, "/v1/integrations/webhooks", false},
		{"operator", http.MethodPost, "/v1/mcp/servers", false},
		{"operator", http.MethodPut, "/v1/tools/mcp:server:tool/policy", false},
		{"admin", http.MethodPut, "/v1/tools/mcp:server:tool/policy", true},
		{"operator", http.MethodGet, "/v1/tools", true},
		{"operator", http.MethodGet, "/v1/data/export", false},
		{"admin", http.MethodGet, "/v1/data/export", true},
		{"operator", http.MethodPost, "/v1/quarantines", true},
		{"operator", http.MethodPost, "/v1/chaos/drills", true},
		{"viewer", http.MethodPost, "/v1/red-team", false},
		{"viewer", http.MethodGet, "/v1/project-scans", true},
		{"viewer", http.MethodPost, "/v1/project-scans/id/scan", false},
		{"operator", http.MethodGet, "/v1/project-scans/reports", true},
		{"operator", http.MethodPost, "/v1/project-scans/id/scan", true},
		{"operator", http.MethodPost, "/v1/project-scans", false},
		{"operator", http.MethodPut, "/v1/project-scans/id", false},
		{"operator", http.MethodDelete, "/v1/project-scans/id", false},
		{"admin", http.MethodPut, "/v1/project-scans/id", true},
	}
	for _, tt := range tests {
		req := httptest.NewRequest(tt.method, tt.path, nil)
		got := authorized(principal{User: state.User{Role: tt.role}}, req)
		if got != tt.want {
			t.Errorf("authorized(%s %s as %s) = %v; want %v", tt.method, tt.path, tt.role, got, tt.want)
		}
	}
}

func TestTokenScopesCanOnlyReduceRoleAuthority(t *testing.T) {
	admin := state.User{Role: "admin", Scopes: []string{"read"}}
	p := principalFor(admin, "service_token", "token-1")
	if !authorized(p, httptest.NewRequest(http.MethodGet, "/v1/runs", nil)) {
		t.Fatal("read-scoped token lost read access")
	}
	if authorized(p, httptest.NewRequest(http.MethodPost, "/v1/runs", nil)) {
		t.Fatal("read-scoped admin token retained mutation access")
	}
	if got := permissionIntersection([]string{"read", "write"}, []string{"write", "root"}); len(got) != 1 || got[0] != "write" {
		t.Fatalf("permission intersection = %v", got)
	}
}
