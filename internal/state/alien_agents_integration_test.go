package state

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"sync"
	"testing"
)

func alienIntegration(t *testing.T) (*Store, *Store, context.Context, context.Context, string, string) {
	t.Helper()
	admin := integrationStore(t)
	if _, err := admin.Pool.Exec(t.Context(), `GRANT USAGE ON SCHEMA public TO jarvis; GRANT SELECT,INSERT,UPDATE ON ALL TABLES IN SCHEMA public TO jarvis; GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO jarvis; GRANT EXECUTE ON FUNCTION jarvis_authenticate_alien(bytea),jarvis_has_run_capacity(text,text) TO jarvis; REVOKE UPDATE,DELETE,TRUNCATE ON events,alien_entries FROM jarvis`); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("jarvis", os.Getenv("JARVIS_DB_PASSWORD"))
	app, err := Open(t.Context(), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	org1, org2 := integrationOrganization(t, admin), integrationOrganization(t, admin)
	for _, org := range []string{org1, org2} {
		if _, err := admin.Pool.Exec(t.Context(), "INSERT INTO organization_memberships(organization_id,user_id,role,status) VALUES($1,'owner','admin','active') ON CONFLICT DO NOTHING", org); err != nil {
			t.Fatal(err)
		}
	}
	ctx := WithActor(WithOrganization(t.Context(), org1), "user:owner")
	other := WithActor(WithOrganization(t.Context(), org2), "user:owner")
	project := func(ctx context.Context) string {
		title := "Alien fixture"
		raw, err := app.CreateProject(ctx, ProjectInput{Title: &title})
		if err != nil {
			t.Fatal(err)
		}
		var out struct{ ID string }
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out.ID
	}
	return admin, app, ctx, other, project(ctx), project(other)
}
func mustAlien(t *testing.T, app *Store, ctx context.Context, project string) (string, AlienIdentity, AlienToken) {
	t.Helper()
	in := testAlienAgent()
	in.ProjectIDs = []string{project}
	id, err := app.CreateAlienAgent(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	token, err := app.IssueAlienToken(ctx, id, 24)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := app.AuthenticateAlien(t.Context(), token.Token)
	if err != nil {
		t.Fatal(err)
	}
	if identity.AgentID != id || identity.OrganizationID != OrganizationID(ctx) {
		t.Fatal("wrong identity")
	}
	return id, identity, token
}
func TestIntegrationAlienIsolationRevocationAndRLS(t *testing.T) {
	admin, app, ctx, other, p1, p2 := alienIntegration(t)
	bad := testAlienAgent()
	bad.ProjectIDs = []string{p2}
	if _, err := app.CreateAlienAgent(ctx, bad); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign project: %v", err)
	}
	agent, identity, token := mustAlien(t, app, ctx, p1)
	if list, err := app.AlienAgents(other); err != nil || len(list) != 0 {
		t.Fatal("agent leaked", err)
	}
	input := testAlienTask(agent, p1)
	id, err := app.CreateAlienTask(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.AlienTaskContext(other, id, ""); !errors.Is(err, ErrNotFound) {
		t.Fatal("task leaked", err)
	}
	input.ProjectID = p2
	input.Key = ID()
	if _, err := app.CreateAlienTask(ctx, input); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign task accepted", err)
	}
	if _, err := app.IssueAlienToken(other, agent, 24); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign token accepted", err)
	}
	claim, err := app.ClaimAlienTask(ctx, identity, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.RevokeAlienToken(ctx, agent, token.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.AuthenticateAlien(t.Context(), token.Token); !errors.Is(err, ErrNotFound) {
		t.Fatal("revoked token accepted", err)
	}
	if err := app.RenewAlienLease(ctx, identity, id, claim.Lease, false); !errors.Is(err, ErrNotFound) {
		t.Fatal("revocation race allowed heartbeat", err)
	}
	task, err := app.AlienTaskContext(ctx, id, "")
	if err != nil || task.Task.Status != "queued" {
		t.Fatal("revocation failed to release", err)
	}
	token2, err := app.IssueAlienToken(ctx, agent, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Pool.Exec(t.Context(), "UPDATE alien_tokens SET expires_at=now()-interval '1 second' WHERE id=$1", token2.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.AuthenticateAlien(t.Context(), token2.Token); !errors.Is(err, ErrNotFound) {
		t.Fatal("expired token accepted", err)
	}
	var n int
	if err := admin.Pool.QueryRow(t.Context(), "SELECT count(*) FROM pg_class WHERE relname=ANY($1) AND relrowsecurity AND relforcerowsecurity", []string{"alien_agents", "alien_agent_projects", "alien_tokens", "alien_tasks", "alien_entries"}).Scan(&n); err != nil || n != 5 {
		t.Fatalf("forced RLS %d %v", n, err)
	}
}
func TestIntegrationAlienConcurrentResumeAndReviewedMemory(t *testing.T) {
	admin, app, ctx, _, project, _ := alienIntegration(t)
	agent, identity, _ := mustAlien(t, app, ctx, project)
	input := testAlienTask(agent, project)
	id, err := app.CreateAlienTask(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if same, err := app.CreateAlienTask(ctx, input); err != nil || same != id {
		t.Fatal("duplicate submission", err)
	}
	changed := input
	changed.Title = "Different"
	if _, err := app.CreateAlienTask(ctx, changed); !errors.Is(err, ErrConflict) {
		t.Fatal("key reused with different task", err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	claims := []AlienClaim{}
	failures := []error{}
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, e := app.ClaimAlienTask(ctx, identity, id)
			mu.Lock()
			defer mu.Unlock()
			if e == nil {
				claims = append(claims, c)
			} else {
				failures = append(failures, e)
			}
		}()
	}
	wg.Wait()
	if len(claims) != 1 || len(failures) != 1 || !errors.Is(failures[0], ErrConflict) {
		t.Fatalf("claims=%d failures=%v", len(claims), failures)
	}
	progress := AlienProgress{Key: "parser", Lease: claims[0].Lease, Summary: "Parser saved", NextSteps: "Run tests", Tokens: 42}
	saved, err := app.SaveAlienProgress(ctx, identity, id, "checkpoint", progress)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := app.SaveAlienProgress(ctx, identity, id, "checkpoint", progress); err != nil || again != saved {
		t.Fatal("redelivery duplicated checkpoint", err)
	}
	progress.Summary = "changed"
	if _, err := app.SaveAlienProgress(ctx, identity, id, "checkpoint", progress); !errors.Is(err, ErrConflict) {
		t.Fatal("conflicting checkpoint accepted", err)
	}
	progress.Summary = "Parser saved"
	if _, err := admin.Pool.Exec(t.Context(), "UPDATE alien_tasks SET lease_until=now()-interval '1 second' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	resumed, err := app.ClaimAlienTask(ctx, identity, id)
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Lease == claims[0].Lease || len(resumed.Entries) != 1 {
		t.Fatal("progress or fence lost")
	}
	progress.Key = "stale"
	if _, err := app.SaveAlienProgress(ctx, identity, id, "checkpoint", progress); !errors.Is(err, ErrConflict) {
		t.Fatal("stale worker wrote", err)
	}
	progress.Lease = resumed.Lease
	progress.Key = "final"
	progress.Summary = "Completed parser; tests passed"
	progress.Tests = []string{"go test: passed"}
	report, err := app.SaveAlienProgress(ctx, identity, id, "report", progress)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := app.SaveAlienProgress(ctx, identity, id, "report", progress); err != nil || again != report {
		t.Fatal("duplicate report", err)
	}
	if handoffs, err := app.AlienHandoffs(ctx, project); err != nil || len(handoffs) != 0 {
		t.Fatal("unreviewed work entered memory", err)
	}
	review := AlienReview{Key: "review-1", ReportID: report, Decision: "accept", Note: "Inspected actual tests"}
	if err := app.ReviewAlienTask(ctx, id, review); err != nil {
		t.Fatal(err)
	}
	if err := app.ReviewAlienTask(ctx, id, review); err != nil {
		t.Fatal("review redelivery", err)
	}
	if handoffs, err := app.AlienHandoffs(ctx, project); err != nil || len(handoffs) != 1 {
		t.Fatal("accepted handoff missing", err)
	}
	// A new process recovers the same context and immutable entries.
	reopened, err := Open(t.Context(), os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	recovered, err := reopened.AlienTaskContext(ctx, id, "")
	if err != nil || recovered.Task.Status != "accepted" || len(recovered.Entries) != 3 {
		t.Fatal("restart lost state", err)
	}
	if _, err := admin.Pool.Exec(t.Context(), "UPDATE alien_entries SET payload='{}' WHERE id=$1", saved); err == nil {
		t.Fatal("history mutable even through admin role")
	}
	var count int
	if err := admin.Pool.QueryRow(t.Context(), "SELECT count(*) FROM events WHERE record_id=$1 AND type='alien.report_saved'", id).Scan(&count); err != nil || count != 1 {
		t.Fatalf("duplicate audit: %d %v", count, err)
	}
}
func TestIntegrationAlienConcurrencyCancellationAndChanges(t *testing.T) {
	_, app, ctx, _, project, _ := alienIntegration(t)
	in := testAlienAgent()
	in.ProjectIDs = []string{project}
	in.MaxConcurrency = 1
	agent, err := app.CreateAlienAgent(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	token, err := app.IssueAlienToken(ctx, agent, 1)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := app.AuthenticateAlien(t.Context(), token.Token)
	if err != nil {
		t.Fatal(err)
	}
	first, err := app.CreateAlienTask(ctx, testAlienTask(agent, project))
	if err != nil {
		t.Fatal(err)
	}
	second, err := app.CreateAlienTask(ctx, testAlienTask(agent, project))
	if err != nil {
		t.Fatal(err)
	}
	claim, err := app.ClaimAlienTask(ctx, identity, first)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.ClaimAlienTask(ctx, identity, second); !errors.Is(err, ErrConflict) {
		t.Fatal("capacity exceeded", err)
	}
	report, err := app.SaveAlienProgress(ctx, identity, first, "report", AlienProgress{Lease: claim.Lease, Key: "one", Summary: "Needs review"})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.ReviewAlienTask(ctx, first, AlienReview{ReportID: "wrong-report", Key: "bad", Decision: "accept"}); !errors.Is(err, ErrConflict) {
		t.Fatal("review not bound", err)
	}
	if err := app.ReviewAlienTask(ctx, first, AlienReview{ReportID: report, Key: "changes", Decision: "request_changes", Note: "Add a failing-input test"}); err != nil {
		t.Fatal(err)
	}
	next, err := app.ClaimAlienTask(ctx, identity, first)
	if err != nil || len(next.Entries) != 2 {
		t.Fatal("review notes not recoverable", err)
	}
	if err := app.CancelAlienTask(ctx, first); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SaveAlienProgress(ctx, identity, first, "report", AlienProgress{Lease: next.Lease, Key: "after-cancel", Summary: "Stale report"}); !errors.Is(err, ErrConflict) {
		t.Fatal("canceled work saved", err)
	}
	if _, err := app.ClaimAlienTask(ctx, identity, second); err != nil {
		t.Fatal("cancellation didn't release capacity", err)
	}
}

func TestIntegrationAlienContinuationSnapshot(t *testing.T) {
	_, app, ctx, _, project, otherProject := alienIntegration(t)
	agent, _, _ := mustAlien(t, app, ctx, project)
	raw, err := app.CreateWork(ctx, WorkInput{Kind: "task", Title: "Saved parser work", ProjectID: project, Key: ID(), Brief: WorkBrief{Outcome: "Implement parser", Criteria: []string{"Reject malformed input"}, Deliverable: "Parser patch", Priority: "normal", Sensitivity: "internal", Uncertainty: "report_blockers"}})
	if err != nil {
		t.Fatal(err)
	}
	var work struct{ ID string }
	if err := json.Unmarshal(raw, &work); err != nil {
		t.Fatal(err)
	}
	run, err := app.Submit(ctx, Submit{WorkID: work.ID, Key: ID()}, integrationConfig())
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Finish(ctx, run.ID, "failed", "", "Interrupted fixture"); err != nil {
		t.Fatal(err)
	}
	in := testAlienTask(agent, project)
	in.WorkID = work.ID
	id, err := app.CreateAlienTask(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := app.AlienTaskContext(ctx, id, "")
	if err != nil {
		t.Fatal(err)
	}
	var snapshot map[string]json.RawMessage
	if err := json.Unmarshal(packet.Task.Context, &snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot["saved_work"]) == 0 || len(snapshot["previous_run"]) == 0 {
		t.Fatal("continuation lost saved work or previous run")
	}
	in.Key = ID()
	in.ProjectID = otherProject
	if _, err := app.CreateAlienTask(ctx, in); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-project continuation accepted", err)
	}
}
