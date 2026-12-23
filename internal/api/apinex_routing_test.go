package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/OlegGitH/Rori/internal/apinex"
	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/steward"
)

func TestAPINexRoutingAuthorization(t *testing.T) {
	for _, role := range []string{"viewer", "operator", "admin"} {
		p := principalFor(state.User{Role: role}, "personal_token", "test")
		if authorized(p, httptest.NewRequest("PUT", "/v1/integrations/apinex/routing", nil)) != (role == "admin") {
			t.Fatal(role)
		}
		if !authorized(p, httptest.NewRequest("GET", "/v1/integrations/apinex/routing", nil)) {
			t.Fatal("read denied", role)
		}
	}
}
func TestIntegrationAPINexRoutingFrozenRunAndDisable(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	if err := state.Migrate(ctx, url); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	gate, err := store.APINexIntegration(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.SetAPINexIntegration(ctx, true, true, gate.Version)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		gate, _ := store.APINexIntegration(ctx)
		_, _ = store.SetAPINexIntegration(ctx, false, true, gate.Version)
	}()
	// Connected fixture metadata. No real provider request is made by this test.
	credential := state.ID()
	_, err = store.Pool.Exec(ctx, `INSERT INTO provider_credentials(id,organization_id,provider,label,ciphertext,nonce,last_four,status,last_test_status,key_version) VALUES($1,$2,'apinex',$1,'x','x','test','active','connected',1)`, credential, state.BootstrapOrganizationID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = store.Pool.Exec(ctx, `UPDATE provider_credentials SET status='revoked',ciphertext=NULL,nonce=NULL WHERE id=$1`, credential)
	}()
	current, _ := store.APINexRouting(ctx)
	rule := state.SuggestedAPINexRouting()
	rule.Enabled = true
	rule.Version = current.Version
	catalog := []apinex.Model{}
	for _, chain := range rule.Slots {
		for _, ref := range chain {
			catalog = append(catalog, apinex.Model{ID: ref[len("apinex::"):], Free: true})
		}
	}
	saved, err := store.SaveAPINexRouting(ctx, rule, catalog)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		latest, _ := store.APINexRouting(ctx)
		latest.Enabled = false
		_, _ = store.SaveAPINexRouting(ctx, latest, nil)
	}()
	server := &Server{Store: store, Model: "openai::gpt-4.1", RoleModels: map[string]string{"engineering": "openai::gpt-4.1"}, Steward: steward.Config{EnvironmentProviders: map[string]bool{"openai": true}}}
	session, err := store.CreateSession(ctx, "routing freeze")
	if err != nil {
		t.Fatal(err)
	}
	var sessionRecord struct {
		ID string `json:"id"`
	}
	if err = json.Unmarshal(session, &sessionRecord); err != nil {
		t.Fatal(err)
	}
	runKey := state.ID()
	run, err := server.submitRun(ctx, state.Submit{SessionID: sessionRecord.ID, Message: "hello", Key: runKey})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Finish(ctx, run.ID, "failed", "", "fixture closed")
	if run.Config.Routing == nil || run.Config.Routing.APINexRuleVersion != saved.Version || run.Config.RoleModels["research"] != "apinex::free/gemini-3.8-flash" || run.Config.RoleModels["critic"] != "apinex::free/gpt-6-luna" {
		t.Fatal("rule not frozen", run.Config.Routing, run.Config.RoleModels)
	}
	if run.Config.Model != "openai::gpt-4.1" || len(run.Config.SpecialistTools["engineering"]) == 0 || len(run.Config.SpecialistTools["research"]) != 0 {
		t.Fatal("tool compatibility changed", run.Config)
	}
	if len(run.Config.FallbackModels["research"]) != 1 {
		t.Fatal("cross-provider fallback leaked", run.Config.FallbackModels)
	}
	events, err := store.Events(ctx, run.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range events {
		if e.Type == "model.routing.selected" {
			found = true
		}
	}
	if !found {
		t.Fatal("selection audit missing")
	}
	feed, err := store.EventFeed(ctx, "owner", state.EventFeedFilter{Limit: 100, RunID: run.ID, NotificationsOnly: true})
	if err != nil {
		t.Fatal("event projection", err)
	}
	projected := false
	for _, item := range feed.Items {
		if item.Type == "model.routing.selected" {
			projected = item.Category == "providers" && len(item.RoutingRoutes["research"]) == 2
		}
	}
	if !projected {
		t.Fatal("selection is not visible in safe provider feed")
	}
	duplicate, err := server.submitRun(ctx, state.Submit{SessionID: sessionRecord.ID, Message: "hello", Key: runKey})
	if err != nil || duplicate.ID != run.ID {
		t.Fatal("duplicate submission", err)
	}
	events, err = store.Events(ctx, run.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	selectedCount := 0
	for _, item := range events {
		if item.Type == "model.routing.selected" {
			selectedCount++
		}
	}
	if selectedCount != 1 {
		t.Fatal("duplicate selection events", selectedCount)
	}
	_, err = store.Pool.Exec(ctx, `UPDATE provider_credentials SET last_test_status='failed' WHERE id=$1`, credential)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = server.applyAPINexRouting(ctx, "quick", map[string]string{}, map[string][]string{}, nil); !errors.Is(err, state.ErrConflict) {
		t.Fatal("disconnected active rule escaped to another provider", err)
	}
	gate, _ = store.APINexIntegration(ctx)
	_, err = store.SetAPINexIntegration(ctx, false, true, gate.Version)
	if err != nil {
		t.Fatal(err)
	}
	roles := map[string]string{"research": "openai::gpt-4.1"}
	fallbacks := map[string][]string{}
	decision, err := server.applyAPINexRouting(ctx, "quick", roles, fallbacks, nil)
	if err != nil || decision != nil || roles["research"] != "openai::gpt-4.1" {
		t.Fatal("disabled gateway selected", decision, err)
	}
	frozen, err := store.Run(ctx, run.ID)
	if err != nil || frozen.Config.RoleModels["research"] != run.Config.RoleModels["research"] {
		t.Fatal("existing run changed", err)
	}
}
