package providercheck

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBillingAndRequestFailuresDoNotInventWorkspaceRequirements(t *testing.T) {
	for name, tc := range map[string]struct {
		provider string
		status   int
		body     string
		category string
		retry    bool
	}{
		"anthropic billing": {"anthropic", 400, `{"type":"error","error":{"type":"invalid_request_error","message":"Your credit balance is too low to access the API. SECRET_ECHO"}}`, "billing", false},
		"anthropic request": {"anthropic", 400, `{"type":"error","error":{"type":"invalid_request_error","message":"Unsupported request parameter SECRET_ECHO"}}`, "request", false},
		"openai quota":      {"openai", 429, `{"error":{"code":"insufficient_quota","message":"SECRET_ECHO"}}`, "billing", false},
		"rate limit":        {"openai", 429, `{"error":{"code":"rate_limit_exceeded","message":"SECRET_ECHO"}}`, "rate_limit", true},
		"gateway payment":   {"apinex", 402, `{"error":{"message":"SECRET_ECHO"}}`, "billing", false},
		"unavailable":       {"google-gemini", 503, `{"error":{"message":"SECRET_ECHO"}}`, "unavailable", true},
		"unauthorized":      {"openai", 401, `{"error":{"message":"SECRET_ECHO"}}`, "authentication", false},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Retry-After", "9")
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.body))
			}))
			defer server.Close()
			got := Check(context.Background(), server.Client(), tc.provider, server.URL, "", "fixture-secret", "test-model")
			raw, _ := json.Marshal(got)
			if strings.Contains(string(raw), "SECRET_ECHO") || strings.Contains(string(raw), "fixture-secret") {
				t.Fatal("unsafe provider detail leaked")
			}
			if strings.Contains(got.Error, "workspace ID is required") {
				t.Fatal("invented workspace requirement", got.Error)
			}
			var fields map[string]any
			json.Unmarshal(raw, &fields)
			if fields["error_category"] != tc.category || fields["retryable"] != tc.retry || fields["http_status"] != float64(tc.status) {
				t.Fatalf("diagnostics=%s", raw)
			}
		})
	}
}
