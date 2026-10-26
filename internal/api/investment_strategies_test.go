package api

import (
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"paro/internal/agents"
	"paro/internal/durable"
	"paro/internal/market"
	"paro/internal/state"
	"paro/internal/steward"
	"testing"
	"time"
)

func TestStrategyAgentCompatibilityAndBoundedAuthority(t *testing.T) {
	for _, tc := range []struct {
		role string
		p    *state.ModelProfile
		want error
	}{
		{"research", &state.ModelProfile{Provider: "anthropic", Mode: "auto"}, nil},
		{"critic", &state.ModelProfile{Provider: "google-gemini", Mode: "auto"}, nil},
		{"jarvis", &state.ModelProfile{Provider: "openai", FunctionTools: true, Mode: "auto"}, nil},
		{"jarvis", &state.ModelProfile{Provider: "anthropic", FunctionTools: true}, state.ErrInvalid},
		{"jarvis", &state.ModelProfile{Provider: "openai"}, state.ErrInvalid},
		{"research", &state.ModelProfile{Mode: "disabled"}, state.ErrInvalid},
		{"critic", &state.ModelProfile{Status: "exhausted"}, state.ErrConflict},
		{"research", &state.ModelProfile{Status: "unavailable"}, state.ErrConflict},
		{"other", &state.ModelProfile{}, state.ErrInvalid},
		{"research", nil, state.ErrInvalid},
	} {
		if err := eligibleStrategyModel(tc.role, tc.p); !errors.Is(err, tc.want) {
			t.Fatal(tc.role, err)
		}
	}
	request := &state.StrategyResearchRequest{Strategy: market.Strategy{ID: "rsi14"}}
	base := durable.WithResumableSpecialists(durable.DefaultConfig("openai::test"), nil)
	c := strategyResearchConfig(base, request)
	if c.InvestmentStrategy != request || c.RoleFormats["critic"] == nil || len(c.RoleTools) != 0 {
		t.Fatal("missing frozen strategy or critic")
	}
	for _, tool := range c.Tools {
		if tool.Name != "delegate_research" && tool.Name != "review_work" && tool.Name != "get_job" && tool.Name != "resume_job" {
			t.Fatal("excess executive authority", tool.Name)
		}
	}
	for _, tools := range c.SpecialistTools {
		for _, tool := range tools {
			if tool.Name != agents.SubmitReport {
				t.Fatal("excess specialist authority", tool.Name)
			}
		}
	}
}

func TestExplicitStrategyChoicesHaveNoHiddenFallback(t *testing.T) {
	name := "openai::old"
	roles := map[string]string{"research": "openai::old", "critic": "openai::default"}
	fallbacks := map[string][]string{"jarvis": {"openai::other"}, "research": {"openai::other"}, "critic": {"openai::other"}}
	applyStrategySelections(map[string]string{"jarvis": "openai::chosen", "research": "anthropic::chosen", "critic": ""}, &name, roles, fallbacks)
	if name != "openai::chosen" || roles["research"] != "anthropic::chosen" || roles["critic"] != "openai::default" || len(fallbacks["jarvis"]) != 0 || len(fallbacks["research"]) != 0 || len(fallbacks["critic"]) != 1 {
		t.Fatal("explicit or automatic routing changed", name, roles, fallbacks)
	}
}

func TestIntegrationStrategyTeamRoutingAndRetry(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL required")
	}
	if err := state.Migrate(t.Context(), url); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	for _, ref := range []string{"openai::gpt-4.1-mini", "anthropic::claude-test", "google-gemini::gemini-test"} {
		if _, err = store.UpdateModelProfile(ctx, state.ModelProfileUpdate{Reference: ref, Mode: "auto"}); err != nil {
			t.Fatal(err)
		}
	}
	token := "integration-token-with-at-least-thirty-two-bytes"
	s := &Server{Store: store, Token: token, Model: "openai::gpt-4.1-mini", LegacySpecialists: true, Steward: steward.Config{EnvironmentProviders: map[string]bool{"openai": true, "anthropic": true, "google-gemini": true}}}
	server := httptest.NewServer(s.Handler())
	defer server.Close()
	status, project := call(t, server.URL, token, "POST", "/v1/projects", map[string]string{"title": "Strategy routing " + state.ID()}, nil)
	if status != 201 {
		t.Fatal(status, project)
	}
	id := project["id"].(string)
	path := "/v1/projects/" + id + "/investment-workspace"
	config := state.DefaultMarketConfig()
	config.StrategyID = "bollinger"
	saved, err := store.SaveMarketConfig(ctx, id, state.ID(), config)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.SaveMarketSnapshot(ctx, id, state.ID(), market.Snapshot{ConfigID: saved.ID, Series: market.Series{Instrument: config.Watchlist[0], Provider: "twelvedata", Exchange: "NASDAQ", Currency: "USD", Interval: "1day", RetrievedAt: time.Now().UTC(), Candles: []market.Candle{{Date: "2026-10-08", Open: 100, High: 102, Low: 99, Close: 101}}}})
	if err != nil {
		t.Fatal(err)
	}
	team := state.StrategySetup{StrategyID: "bollinger", Models: map[string]string{"jarvis": "openai::gpt-4.1-mini", "research": "anthropic::claude-test", "critic": "google-gemini::gemini-test"}}
	headers := map[string]string{"Idempotency-Key": state.ID()}
	status, result := call(t, server.URL, token, "POST", path+"/strategies", team, headers)
	if status != 201 {
		t.Fatal(status, result)
	}
	setupID := result["id"].(string)
	headers["Idempotency-Key"] = state.ID()
	body := map[string]string{"symbol": "AAPL", "exchange": "NASDAQ"}
	status, submission := call(t, server.URL, token, "POST", path+"/research", body, headers)
	if status != 202 {
		t.Fatal(status, submission)
	}
	runID := submission["run"].(map[string]any)["id"].(string)
	defer func() {
		if err := store.Finish(ctx, runID, "failed", "", "Mock fixture closed"); err != nil {
			t.Error(err)
		}
	}()
	run, err := store.Run(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	if run.Config.Model != team.Models["jarvis"] || run.Config.RoleModels["research"] != team.Models["research"] || run.Config.RoleModels["critic"] != team.Models["critic"] || run.Config.InvestmentStrategy.Setup.ID != setupID {
		t.Fatal("team not used in actual frozen configuration", run.Config.RoleModels)
	}
	team.Models = map[string]string{}
	_, err = store.SaveStrategySetup(ctx, id, state.ID(), team)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.UpdateModelProfile(ctx, state.ModelProfileUpdate{Reference: "anthropic::claude-test", Mode: "disabled"})
	if err != nil {
		t.Fatal(err)
	}
	// An acknowledged submission remains retrievable despite changed settings.
	status, retry := call(t, server.URL, token, "POST", path+"/research", body, headers)
	if status != 202 || retry["run"].(map[string]any)["id"] != runID {
		t.Fatal("retry changed frozen run", status, retry)
	}
	status, _ = call(t, server.URL, token, "POST", path+"/research", map[string]string{"symbol": "MSFT", "exchange": "NASDAQ"}, headers)
	if status != 409 {
		t.Fatal("changed submission reused key", status)
	}
	team.Models = map[string]string{"research": "anthropic::claude-test"}
	status, _ = call(t, server.URL, token, "POST", path+"/strategies", team, map[string]string{"Idempotency-Key": state.ID()})
	if status != 400 {
		t.Fatal("disabled agent selected", status)
	}
	status, _ = call(t, server.URL, token, "POST", "/v1/work-items", state.WorkInput{Kind: "input", Title: "Forged setup", ProjectID: id, Brief: state.WorkBrief{Source: state.StrategyResearchSource, Content: "{}", Priority: "normal", Sensitivity: "internal"}}, map[string]string{"Idempotency-Key": state.ID()})
	if status != 400 {
		t.Fatal("reserved source forged", status)
	}
}
