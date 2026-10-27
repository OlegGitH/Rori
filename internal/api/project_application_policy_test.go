package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProjectApplicationProductionDefaultsAndExplicitOptIn(t *testing.T) {
	production, err := ParseProjectApplications("", true)
	if err != nil || production == nil || len(production) != 0 {
		t.Fatal("production did not default closed", err)
	}
	development, err := ParseProjectApplications("", false)
	if err != nil || development != nil {
		t.Fatal("development compatibility changed", err)
	}
	explicit, err := ParseProjectApplications("radar, fly-brain", true)
	if err != nil || !explicit["radar"] || !explicit["fly-brain"] || explicit["investment"] {
		t.Fatal("application opt-in expanded authority", err)
	}
	if _, err = ParseProjectApplications("radra", true); err == nil {
		t.Fatal("misspelled application accepted")
	}
	closed, err := ParseProjectApplications("none", false)
	if err != nil || closed == nil || len(closed) != 0 {
		t.Fatal("development cannot rehearse a closed core", err)
	}
}

func TestDisabledProjectApplicationDoesNotReachAHandlerOrDatabase(t *testing.T) {
	reached := false
	handler := func(w http.ResponseWriter, _ *http.Request) { reached = true; w.WriteHeader(http.StatusOK) }
	server := &Server{ProjectApplications: map[string]bool{"radar": true}}
	response := httptest.NewRecorder()
	server.projectApplication("investment", handler)(response, httptest.NewRequest("POST", "/v1/projects/project/investment-workspace", nil))
	if reached || response.Code != http.StatusNotFound || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("disabled route reached side effects")
	}
	response = httptest.NewRecorder()
	server.projectApplication("radar", handler)(response, httptest.NewRequest("GET", "/v1/radar", nil))
	if !reached || response.Code != http.StatusOK {
		t.Fatal("explicit opt-in did not reach its existing enforcement path")
	}
}
