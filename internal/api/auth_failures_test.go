package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"paro/internal/ratelimit"
)

func TestAuthFailureBudgetsSpareSharedPrivateAddresses(t *testing.T) {
	keys := func(token, address string) []string {
		var out []string
		for _, k := range authFailureKeys(token, address) {
			out = append(out, k.policy.Name)
		}
		return out
	}
	if got := keys("jv_pat_x", "203.0.113.9"); len(got) != 2 {
		t.Fatal("a public address must have a token and an address budget:", got)
	}
	// The console and lab call the API from their own server; their users share it.
	for _, address := range []string{"127.0.0.1", "10.0.0.5", "192.168.1.2", "::1", "fd00::1", ""} {
		if got := keys("jv_pat_x", address); len(got) != 1 || got[0] != tokenFailures.Name {
			t.Errorf("%q got %v", address, got)
		}
	}
	if got := keys("", "203.0.113.9"); len(got) != 1 || got[0] != addressFailures.Name {
		t.Fatal("no token, public address:", got)
	}
	a, b := authFailureKeys("token-a", ""), authFailureKeys("token-b", "")
	if a[0].key == b[0].key || strings.Contains(a[0].key, "token-a") {
		t.Fatal("token keys must differ per token and not contain the token")
	}
}

func TestExpiringSetExpiresAndStaysBounded(t *testing.T) {
	var box expiringSet
	now := time.Unix(1000, 0)
	box.add("k", now.Add(3*time.Second), now)
	if wait, blocked := box.active("k", now.Add(time.Second)); !blocked || wait != 2*time.Second {
		t.Fatal("penalty not served", wait, blocked)
	}
	if _, blocked := box.active("k", now.Add(3*time.Second)); blocked {
		t.Fatal("penalty outlived its time")
	}
	for i := range expiringEntries {
		box.add("expired"+string(rune(i)), now, now)
	}
	box.add("fresh", now.Add(time.Minute), now.Add(time.Second))
	if _, blocked := box.active("fresh", now.Add(2*time.Second)); !blocked || len(box.until) > expiringEntries {
		t.Fatal("a full box of expired penalties was not pruned", len(box.until))
	}
}

func TestExhaustedFailureBudgetRefusesBeforeAuthenticating(t *testing.T) {
	allowed := true
	var asked []string
	s := &Server{Limiter: batchLimiterFunc(func(_ context.Context, key string, p ratelimit.Policy) (ratelimit.Result, error) {
		asked = append(asked, p.Name)
		return ratelimit.Result{Allowed: allowed, RetryAfter: 3 * time.Second}, nil
	})}
	request := func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/v1/projects", nil)
		r.Header.Set("Authorization", "Bearer jv_pat_revoked")
		r.RemoteAddr = "127.0.0.1:5000"
		return r
	}
	if s.countAuthFailure(request(), false) || len(asked) != 1 {
		t.Fatal("a failure within budget was refused", asked)
	}
	if s.refuseFailingCaller(httptest.NewRecorder(), request()) {
		t.Fatal("refused while within budget")
	}
	allowed = false
	if !s.countAuthFailure(request(), false) {
		t.Fatal("an exhausted budget was not reported")
	}
	w := httptest.NewRecorder()
	// Still 401, so the console sends the person to sign in again.
	if !s.refuseFailingCaller(w, request()) || w.Code != http.StatusUnauthorized || w.Header().Get("Retry-After") != "3" {
		t.Fatal("exhausted token was not refused as unauthorized", w.Code, w.Header())
	}
	flood := httptest.NewRequest(http.MethodGet, "/v1/projects", nil)
	flood.RemoteAddr = "203.0.113.9:1234"
	s.countAuthFailure(flood, false)
	w = httptest.NewRecorder()
	if !s.refuseFailingCaller(w, flood) || w.Code != http.StatusTooManyRequests {
		t.Fatal("a flooding public address was not throttled", w.Code)
	}
	other := request()
	other.Header.Set("Authorization", "Bearer jv_pat_valid")
	if s.refuseFailingCaller(httptest.NewRecorder(), other) {
		t.Fatal("another token from the same shared address was refused")
	}
}

func TestHoneytokensAndSignedInTokensPassTheirPenalties(t *testing.T) {
	s := &Server{Limiter: batchLimiterFunc(func(context.Context, string, ratelimit.Policy) (ratelimit.Result, error) {
		return ratelimit.Result{Allowed: false, RetryAfter: 5 * time.Second}, nil
	})}
	request := func(token string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/v1/projects", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		r.RemoteAddr = "203.0.113.9:1234" // a frontend reaching the API from a public address
		return r
	}
	// A honeytoken never spends its own token budget, so its next use is still
	// authenticated and recorded; only the flooding address is penalized.
	s.countAuthFailure(request("jv_pat_decoy"), true)
	if _, held := s.authPenalty.active(tokenKey("jv_pat_decoy"), time.Now()); held {
		t.Fatal("a honeytoken was penalized by its own budget")
	}
	if _, held := s.authPenalty.active("address:203.0.113.9", time.Now()); !held {
		t.Fatal("the flooding address was not penalized")
	}
	// A token that signed in recently passes the address penalty; others do not.
	s.noteSignIn(request("jv_pat_signed_in"))
	if s.refuseFailingCaller(httptest.NewRecorder(), request("jv_pat_signed_in")) {
		t.Fatal("a signed-in user behind a penalized address was refused")
	}
	w := httptest.NewRecorder()
	if !s.refuseFailingCaller(w, request("jv_pat_unknown")) || w.Code != http.StatusTooManyRequests {
		t.Fatal("an unknown token from a penalized address was let through", w.Code)
	}
}
