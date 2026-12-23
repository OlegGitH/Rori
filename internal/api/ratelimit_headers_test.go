package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OlegGitH/Rori/internal/ratelimit"
	"github.com/OlegGitH/Rori/internal/state"
)

// The RateLimit headers must describe the policy that will throttle first, or a
// client pacing itself sees the organization's 1200/min budget while its own
// 120/min budget is nearly spent.
func TestRateLimitHeadersDescribeTheTightestPolicy(t *testing.T) {
	remaining := map[string]ratelimit.Result{}
	server := &Server{Limiter: batchLimiterFunc(func(_ context.Context, _ string, p ratelimit.Policy) (ratelimit.Result, error) {
		return remaining[p.Name], nil
	})}
	request := func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/v1/projects", nil)
		return r.WithContext(context.WithValue(r.Context(), principalKey{}, principalFor(state.User{ID: "owner", OrganizationID: "org-test", Role: "admin"}, "personal_token", "token")))
	}
	cases := []struct {
		name         string
		user, org    ratelimit.Result
		allowed      bool
		limit, count string
	}{
		{"user budget nearly spent", ratelimit.Result{Allowed: true, Limit: 120, Remaining: 7}, ratelimit.Result{Allowed: true, Limit: 1200, Remaining: 1100}, true, "120", "7"},
		{"organization budget tighter", ratelimit.Result{Allowed: true, Limit: 120, Remaining: 90}, ratelimit.Result{Allowed: true, Limit: 1200, Remaining: 30}, true, "1200", "30"},
		{"user rejected", ratelimit.Result{Allowed: false, Limit: 120, Remaining: 0}, ratelimit.Result{Allowed: true, Limit: 1200, Remaining: 1100}, false, "120", "0"},
		{"organization rejected", ratelimit.Result{Allowed: true, Limit: 120, Remaining: 50}, ratelimit.Result{Allowed: false, Limit: 1200, Remaining: 0}, false, "1200", "0"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			remaining["read-user"], remaining["read-org"] = tt.user, tt.org
			response := httptest.NewRecorder()
			if allowed := server.allowRequest(response, request()); allowed != tt.allowed {
				t.Fatalf("allowed=%v", allowed)
			}
			if !tt.allowed && response.Code != http.StatusTooManyRequests {
				t.Fatalf("status=%d", response.Code)
			}
			if got := [2]string{response.Header().Get("RateLimit-Limit"), response.Header().Get("RateLimit-Remaining")}; got != [2]string{tt.limit, tt.count} {
				t.Fatalf("headers=%v, want limit %s remaining %s", got, tt.limit, tt.count)
			}
		})
	}
}
