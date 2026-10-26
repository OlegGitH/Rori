package state

import (
	"errors"
	"sync"
	"testing"
)

func TestIntegrationInvestmentPersistenceIsolationAndIdempotency(t *testing.T) {
	admin, app, ctx, other, p1, p2 := alienIntegration(t)
	in := testInvestmentIdea()
	first, err := app.CreateInvestmentIdea(ctx, p1, in)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	fail := make(chan error, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			idea, err := app.CreateInvestmentIdea(ctx, p1, in)
			if err != nil {
				fail <- err
			} else if idea.ID != first.ID {
				fail <- ErrConflict
			}
		}()
	}
	wg.Wait()
	close(fail)
	for err := range fail {
		t.Fatal(err)
	}
	in.Content.Hypothesis = "Changed request"
	if _, err = app.CreateInvestmentIdea(ctx, p1, in); !errors.Is(err, ErrConflict) {
		t.Fatal("mismatched key", err)
	}
	if _, err = app.InvestmentIdea(other, first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-org read", err)
	}
	if _, err = app.InvestmentIdeaTracking(other, first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-org tracking", err)
	}
	tracking, err := app.InvestmentIdeaTracking(ctx, first.ID)
	if err != nil || tracking.LastSyncedAt != nil || tracking.UpsideProbability != nil || tracking.Model != nil || tracking.DataState != "not_connected" || tracking.StatusCheckedAt.IsZero() {
		t.Fatal("invented telemetry", tracking, err)
	}
	if _, err = app.InvestmentIdeas(other, p1); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-org list", err)
	}
	in = testInvestmentIdea()
	in.Key = "foreign-parent"
	if _, err = app.CreateInvestmentIdea(ctx, p2, in); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-org write", err)
	}
	in.Key = testInvestmentIdea().Key
	if _, err = app.CreateInvestmentIdea(other, p2, in); err != nil {
		t.Fatal("org-scoped key", err)
	}
	fresh, err := Open(t.Context(), app.Pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	read, err := fresh.InvestmentIdea(ctx, first.ID)
	if err != nil || read.Content.Hypothesis != first.Content.Hypothesis {
		t.Fatal("process recovery", read, err)
	}
	rows, err := fresh.InvestmentIdeas(ctx, p1)
	if err != nil || len(rows) != 1 {
		t.Fatal("list", rows, err)
	}
	var n int
	if err = admin.Pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE record_id=$1 AND type='work.created'`, first.ID).Scan(&n); err != nil || n != 1 {
		t.Fatal("audit duplicate", n, err)
	}
}
