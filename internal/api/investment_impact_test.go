package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"paro/internal/agents"
	"paro/internal/durable"
	"paro/internal/market"
	"paro/internal/state"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestInvestmentImpactFreezesNoExecutionOrDeviceAuthority(t *testing.T) {
	c := durable.WithResumableSpecialists(durable.DefaultConfig("openai::test"), nil)
	c = newsImpactConfig(c)
	for _, tools := range c.SpecialistTools {
		for _, tool := range tools {
			if tool.Name != agents.SubmitReport {
				t.Fatal("external authority leaked", tool.Name)
			}
		}
	}
	for _, tool := range c.Tools {
		if tool.Name == "delegate_engineering" || tool.Name == "propose_decision" {
			t.Fatal("unnecessary authority", tool.Name)
		}
	}
	if len(c.RoleTools) > 0 || c.RoleFormats["critic"] == nil {
		t.Fatal("provider tool granted or missing critic schema")
	}
}

func TestInvestmentImpactSubmissionUsesExecutionQuota(t *testing.T) {
	r := httptest.NewRequest("POST", "/v1/projects/project/investment-workspace/impact", nil)
	r = r.WithContext(context.WithValue(r.Context(), principalKey{}, principal{User: state.User{ID: "user"}, OrganizationID: "org"}))
	limits := requestPolicies(r)
	found := false
	for _, p := range limits {
		if strings.Contains(p.key, "submit") || p.policy.Limit == 5 {
			found = true
		}
	}
	if !found {
		t.Fatal("impact submissions bypass run quota", limits)
	}
}
func TestIntegrationInvestmentNewsImpactAPI(t *testing.T) {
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
	var fetches atomic.Int32
	client := &http.Client{Transport: marketTransport(func(r *http.Request) (*http.Response, error) {
		fetches.Add(1)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("<main>" + strings.Repeat("Captured official economic evidence. ", 80) + "</main>")), Header: http.Header{}}, nil
	})}
	client, egressPolicy := guardedMarketTestClient(t, client.Transport)
	token := "integration-token-with-at-least-thirty-two-bytes"
	server := httptest.NewServer((&Server{Store: store, Token: token, Model: "mock", LegacySpecialists: true, HTTPClient: client, EgressOptions: egressPolicy}).Handler())
	defer server.Close()
	status, project := call(t, server.URL, token, "POST", "/v1/projects", map[string]string{"title": "News impact API " + state.ID()}, nil)
	if status != 201 {
		t.Fatal(status, project)
	}
	id := project["id"].(string)
	path := "/v1/projects/" + id + "/investment-workspace"
	_, err = store.SaveMarketNews(context.Background(), id, state.ID(), market.News{RetrievedAt: time.Now().UTC(), Items: []market.NewsItem{{ID: "news1", Title: "Policy outlook", URL: "https://www.ecb.europa.eu/press/test.html"}, {ID: "news2", Title: "Second policy release", URL: "https://www.federalreserve.gov/newsevents/test.htm"}}, Feeds: []market.FeedState{{}, {}, {}}})
	if err != nil {
		t.Fatal(err)
	}
	header := map[string]string{"Idempotency-Key": state.ID()}
	body := map[string]any{"news_ids": []string{"news1"}}
	status, first := call(t, server.URL, token, "POST", path+"/impact", body, header)
	if status != 202 {
		t.Fatal(status, first)
	}
	fixtureRunID := first["run"].(map[string]any)["id"].(string)
	defer func() {
		if err := store.Finish(context.Background(), fixtureRunID, "failed", "", "Isolated mock test fixture closed"); err != nil {
			t.Error("close mock fixture before database pool shutdown:", err)
		}
	}()
	status, second := call(t, server.URL, token, "POST", path+"/impact", body, header)
	if status != 202 || first["run"].(map[string]any)["id"] != second["run"].(map[string]any)["id"] || fetches.Load() != 1 {
		t.Fatal("duplicate generation", status, second, fetches.Load())
	}
	status, _ = call(t, server.URL, token, "POST", path+"/impact", map[string]any{"news_ids": []string{"news2"}}, header)
	if status != 409 {
		t.Fatal("reused key changed source", status)
	}
	status, _ = call(t, server.URL, token, "POST", path+"/impact", map[string]any{"news_ids": []string{"news1", "news1"}}, map[string]string{"Idempotency-Key": state.ID()})
	if status != 400 {
		t.Fatal("duplicate sources", status)
	}
	status, _ = call(t, server.URL, token, "POST", path+"/impact", map[string]any{"news_ids": []string{"foreign"}}, map[string]string{"Idempotency-Key": state.ID()})
	if status != 404 {
		t.Fatal("unknown source", status)
	}
	status, workspace := call(t, server.URL, token, "GET", path, nil, nil)
	if status != 200 {
		t.Fatal(status, workspace)
	}
	impacts := workspace["impacts"].([]any)
	if len(impacts) != 1 || impacts[0].(map[string]any)["status"] != "queued" || len(impacts[0].(map[string]any)["items"].([]any)) != 0 {
		t.Fatal("fake score", impacts)
	}
	runID := first["run"].(map[string]any)["id"].(string)
	run, err := store.Run(context.Background(), runID)
	if err != nil || !strings.Contains(run.Message, "Captured official economic evidence") || !strings.Contains(run.Message, market.ImpactMethod) {
		t.Fatal("source not frozen", err)
	}
	if len(run.Config.RoleTools) > 0 || !strings.Contains(run.Config.PromptVersion, "news-impact-v1") {
		t.Fatal("impact authority not frozen")
	}
	// Retry must return the frozen run even after the selected headline leaves
	// the latest feed and implicit workspace settings change.
	_, err = store.SaveMarketNews(context.Background(), id, state.ID(), market.News{RetrievedAt: time.Now().UTC(), Items: []market.NewsItem{}, Feeds: []market.FeedState{{}, {}, {}}})
	if err != nil {
		t.Fatal(err)
	}
	config := state.DefaultMarketConfig()
	config.Watchlist = config.Watchlist[1:]
	if _, err = store.SaveMarketConfig(context.Background(), id, state.ID(), config); err != nil {
		t.Fatal(err)
	}
	status, recovered := call(t, server.URL, token, "POST", path+"/impact", body, header)
	if status != 202 || recovered["run"].(map[string]any)["id"] != runID || fetches.Load() != 1 {
		t.Fatal("feed rollover broke frozen delivery", status, recovered)
	}
}
