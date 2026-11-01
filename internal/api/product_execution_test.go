package api

import (
	"net/http"
	"net/http/httptest"
	"paro/internal/state"
	"testing"
)

func TestProductExecutionAuthorityAndPublicLimits(t *testing.T) {
	for _, role := range []string{"admin", "operator", "viewer"} {
		p := principalFor(state.User{Role: role}, "personal_token", "test")
		for _, path := range []string{"/v1/projects/p/income/products/x/publish", "/v1/projects/p/science/records/x/measure", "/v1/radar/articles/x/review"} {
			if authorized(p, httptest.NewRequest("POST", path, nil)) != (role != "viewer") {
				t.Fatal(role, path)
			}
		}
	}
	for _, path := range []string{"/v1/storefront/abc", "/v1/storefront/abc/checkout", "/v1/storefront/abc/webhook"} {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		if path == "/v1/storefront/abc" {
			r.Method = "GET"
		}
		r.RemoteAddr = "127.0.0.1:123"
		policies := requestPolicies(r)
		if len(policies) != 1 || policies[0].policy.Limit <= 0 {
			t.Fatal("public commerce is unmetered", path)
		}
		if authorized(principal{AuthMethod: "alien_token", Permissions: []string{"alien:tasks"}}, r) {
			t.Fatal("guest got merchant authority")
		}
	}
}

func TestScienceMeasurementConcurrencyIsBounded(t *testing.T) {
	release, ok := acquireScienceMeasurement()
	if !ok {
		t.Fatal("first slot denied")
	}
	defer release()
	release2, ok := acquireScienceMeasurement()
	if !ok {
		t.Fatal("second slot denied")
	}
	if _, ok = acquireScienceMeasurement(); ok {
		t.Fatal("unbounded measured child processes")
	}
	release2()
	release3, ok := acquireScienceMeasurement()
	if !ok {
		t.Fatal("released slot lost")
	}
	release3()
}

func TestFinancialAndEditorialHumanAuthority(t *testing.T) {
	for _, method := range []string{"bootstrap_token", "personal_token", "workos_session", "service_token", "alien_token", "unknown", ""} {
		p := principalFor(state.User{Role: "admin"}, method, "test")
		want := method == "bootstrap_token" || method == "personal_token" || method == "workos_session"
		if humanProductOperator(p) != want {
			t.Fatal("human approval boundary", method)
		}
	}
}
