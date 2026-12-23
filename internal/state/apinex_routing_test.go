package state

import (
	"errors"
	"sync"
	"testing"

	"github.com/OlegGitH/Rori/internal/apinex"
)

func TestAPINexRoutingValidation(t *testing.T) {
	if !ValidAPINexRouting(SuggestedAPINexRouting()) {
		t.Fatal("invalid preset")
	}
	for name, slots := range map[string]map[string][]string{
		"executive":       {"jarvis/quick": {"apinex::free/a"}},
		"unknown tier":    {"research/huge": {"apinex::free/a"}},
		"paid":            {"research/quick": {"apinex::paid/a"}},
		"direct fallback": {"research/quick": {"apinex::free/a", "openai::paid"}},
		"duplicate":       {"research/quick": {"apinex::free/a", "apinex::free/a"}},
		"empty":           {"research/quick": {}},
		"whitespace":      {"research/quick": {"apinex::free/a\nb"}},
	} {
		t.Run(name, func(t *testing.T) {
			if ValidAPINexRouting(APINexRoutingRule{Enabled: true, Slots: slots}) {
				t.Fatal("unsafe rule accepted")
			}
		})
	}
}
func TestIntegrationAPINexRoutingPersistenceIsolationAndCAS(t *testing.T) {
	admin, app, ctx, other, _, _ := alienIntegration(t)
	rule, err := app.APINexRouting(ctx)
	if err != nil || rule.Enabled || rule.Version != 0 {
		t.Fatal(rule, err)
	}
	_, err = app.SetAPINexIntegration(ctx, true, true, 0)
	if err != nil {
		t.Fatal(err)
	}
	rule.Enabled = true
	delete(rule.Slots, "research/hard")
	if _, err = app.SaveAPINexRouting(ctx, rule, nil); !errors.Is(err, ErrInvalid) {
		t.Fatal("unverified catalog accepted", err)
	}
	catalog := []apinex.Model{}
	for _, routes := range rule.Slots {
		for _, ref := range routes {
			catalog = append(catalog, apinex.Model{ID: ref[len("apinex::"):], Free: true})
		}
	}
	staleRef := "apinex::free/gemini-3.8-flash"
	if err = app.SaveModelObservations(ctx, []ModelObservation{{Reference: staleRef, Status: "unavailable", StatusReason: "no credential for this provider"}}); err != nil {
		t.Fatal(err)
	}
	saved, err := app.SaveAPINexRouting(ctx, rule, catalog)
	if err != nil || saved.Version != 1 {
		t.Fatal(saved, err)
	}
	profiles, err := app.ModelProfiles(ctx)
	if err != nil || len(profiles) < 6 {
		t.Fatal("profiles not registered", len(profiles), err)
	}
	for _, profile := range profiles {
		if profile.Reference == staleRef && profile.Status != "unknown" {
			t.Fatal("stale unavailable profile was not refreshed", profile.Status)
		}
	}
	foreign, err := app.APINexRouting(other)
	if err != nil || foreign.Version != 0 || foreign.Enabled {
		t.Fatal("tenant leak", foreign, err)
	}
	fresh, err := Open(t.Context(), app.Pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	restored, err := fresh.APINexRouting(ctx)
	if _, exists := restored.Slots["research/hard"]; exists {
		t.Fatal("removed slot reappeared")
	}
	if err != nil || restored.Version != 1 || restored.CatalogCheckedAt == nil {
		t.Fatal("not persisted", restored, err)
	}
	saved.Enabled = false
	var group sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		group.Add(1)
		go func() { defer group.Done(); _, e := app.SaveAPINexRouting(ctx, saved, nil); results <- e }()
	}
	group.Wait()
	close(results)
	success, conflict := 0, 0
	for e := range results {
		if e == nil {
			success++
		} else if errors.Is(e, ErrConflict) {
			conflict++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal(success, conflict)
	}
	var forced bool
	if err = admin.Pool.QueryRow(ctx, `SELECT relrowsecurity AND relforcerowsecurity FROM pg_class WHERE relname='apinex_routing_rules'`).Scan(&forced); err != nil || !forced {
		t.Fatal("RLS missing", err)
	}
	var count int
	if err = admin.Pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE organization_id=$1 AND type='model.routing_rule.updated'`, OrganizationID(ctx)).Scan(&count); err != nil || count != 2 {
		t.Fatal("non-atomic or duplicate events", count, err)
	}
}
