package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"paro/internal/state"
	"testing"
)

func TestIncomeRoleAndSubmissionLimits(t *testing.T) {
	paths := []string{"/v1/projects/p/income", "/v1/projects/p/income/opportunities", "/v1/projects/p/income/research", "/v1/projects/p/income/opportunities/i/implement", "/v1/projects/p/income/work/w/start"}
	for _, role := range []string{"admin", "operator", "viewer"} {
		p := principal{Role: role, Permissions: []string{"read"}}
		if role != "viewer" {
			p.Permissions = append(p.Permissions, "write", "execute")
		}
		if role == "admin" {
			p.Permissions = append(p.Permissions, "admin")
		}
		for _, path := range paths {
			if !authorized(p, httptest.NewRequest(http.MethodGet, path, nil)) {
				t.Fatal("read denied", role, path)
			}
			if authorized(p, httptest.NewRequest(http.MethodPost, path, nil)) != (role != "viewer") {
				t.Fatal("mutation authority", role, path)
			}
		}
	}
	for _, path := range paths {
		if authorized(principal{AuthMethod: "alien_token", Permissions: []string{"alien:tasks"}}, httptest.NewRequest(http.MethodPost, path, nil)) {
			t.Fatal("guest escaped scope")
		}
	}
	for _, path := range paths[2:] {
		request := httptest.NewRequest(http.MethodPost, path, nil)
		request = request.WithContext(context.WithValue(request.Context(), principalKey{}, principal{OrganizationID: "o"}))
		limits := requestPolicies(request)
		if len(limits) != 2 || limits[0].policy.Limit != 5 {
			t.Fatal("run submission limits", limits)
		}
	}
}

func TestIntegrationIncomeRetrySavedResearchAndFrozenRun(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL required")
	}
	if err := state.Migrate(t.Context(), databaseURL); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	token := "integration-token-with-at-least-thirty-two-bytes"
	s := &Server{Store: store, Token: token, Model: "mock", LegacySpecialists: true}
	server := httptest.NewServer(s.Handler())
	defer server.Close()
	status, project := call(t, server.URL, token, "POST", "/v1/projects", map[string]string{"title": "Income recovery " + state.ID()}, nil)
	if status != 201 {
		t.Fatal(status, project)
	}
	projectID := project["id"].(string)
	// Simulate the commit of research work followed by failed admission.
	workID, err := store.CreateIncomeResearch(t.Context(), projectID, state.ID(), state.IncomeResearchInput{WeeklyHours: 2, Focus: "Original saved constraints"})
	if err != nil {
		t.Fatal(err)
	}
	path := "/v1/projects/" + projectID + "/income/work/" + workID + "/start"
	status, started := call(t, server.URL, token, "POST", path, map[string]any{}, nil)
	if status != 202 || started["work_id"] != workID {
		t.Fatal("saved task did not start", status, started)
	}
	runID := started["run_id"].(string)
	defer func() { _ = store.Finish(t.Context(), runID, "failed", "", "Credential-free test closed") }()
	run, err := store.Run(t.Context(), runID)
	if err != nil {
		t.Fatal(err)
	}
	frozen, err := json.Marshal(run.Config)
	if err != nil {
		t.Fatal(err)
	}
	// Recovery must not need a currently valid model configuration, nor
	// construct a replacement run after the first request was acknowledged.
	broken := httptest.NewServer((&Server{Store: store, Token: token, LegacySpecialists: true}).Handler())
	defer broken.Close()
	status, recovered := call(t, broken.URL, token, "POST", path, map[string]any{}, nil)
	if status != 202 || recovered["run_id"] != runID || recovered["work_id"] != workID {
		t.Fatal("recovery attempted new admission", status, recovered)
	}
	again, err := store.Run(t.Context(), runID)
	if err != nil {
		t.Fatal(err)
	}
	current, _ := json.Marshal(again.Config)
	if string(current) != string(frozen) || again.Message != run.Message {
		t.Fatal("recovery changed frozen context")
	}
	status, _ = call(t, server.URL, token, "POST", "/v1/projects/missing/income/work/"+workID+"/start", map[string]any{}, nil)
	if status != 404 {
		t.Fatal("cross-project retry accepted", status)
	}
}
