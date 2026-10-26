package state

import (
	"errors"
	"sync"
	"testing"
)

func TestIntegrationAPINexIsolationDefaultAndConcurrency(t *testing.T) {
	admin, app, ctx, other, _, _ := alienIntegration(t)
	initial, e := app.APINexIntegration(ctx)
	if e != nil || initial.Enabled || !initial.FreeOnly || initial.Version != 0 {
		t.Fatal(initial, e)
	}
	if app.CheckAPINex(ctx, "free/kimi-k3") == nil {
		t.Fatal("default allowed provider")
	}
	on, e := app.SetAPINexIntegration(ctx, true, true, 0)
	if e != nil || !on.Enabled || on.Version != 1 {
		t.Fatal(on, e)
	}
	if app.CheckAPINex(ctx, "free/kimi-k3") != nil {
		t.Fatal("free model blocked")
	}
	if app.CheckAPINex(ctx, "paid/model") == nil {
		t.Fatal("paid route bypass")
	}
	if _, e = app.SetAPINexIntegration(ctx, false, true, 0); !errors.Is(e, ErrConflict) {
		t.Fatal("stale write", e)
	}
	foreign, e := app.APINexIntegration(other)
	if e != nil || foreign.Enabled || foreign.Version != 0 {
		t.Fatal("tenant leakage", foreign, e)
	}
	if _, e = app.SetAPINexIntegration(other, true, false, 0); e != nil {
		t.Fatal(e)
	}
	if _, e = app.SetAPINexIntegration(ctx, false, true, on.Version); e != nil {
		t.Fatal(e)
	}
	if app.CheckAPINex(ctx, "free/kimi-k3") == nil {
		t.Fatal("disable ignored")
	}
	fresh, e := Open(t.Context(), app.Pool.Config().ConnString())
	if e != nil {
		t.Fatal(e)
	}
	defer fresh.Close()
	persisted, e := fresh.APINexIntegration(ctx)
	if e != nil || persisted.Enabled || persisted.Version != 2 {
		t.Fatal("lost switch", persisted, e)
	}
	var group sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		group.Add(1)
		go func() { defer group.Done(); _, e := app.SetAPINexIntegration(ctx, true, true, 2); results <- e }()
	}
	group.Wait()
	close(results)
	success, conflicts := 0, 0
	for e := range results {
		if e == nil {
			success++
		} else if errors.Is(e, ErrConflict) {
			conflicts++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatal("concurrent write", success, conflicts)
	}
	var enabled, forced bool
	if e = admin.Pool.QueryRow(ctx, "SELECT relrowsecurity,relforcerowsecurity FROM pg_class WHERE relname='provider_integrations'").Scan(&enabled, &forced); e != nil || !enabled || !forced {
		t.Fatal("RLS missing", e)
	}
}
