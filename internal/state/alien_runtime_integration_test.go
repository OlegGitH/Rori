package state

import (
	"context"
	"encoding/json"
	"errors"
	rp "github.com/OlegGitH/Rori/internal/runtimeprotocol"
	"sync"
	"testing"
)

func runtimeFixture(t *testing.T, app *Store, ctx context.Context, project, account, workspace string) (AlienIdentity, rp.Registration, string) {
	t.Helper()
	agent, identity, _ := mustAlien(t, app, ctx, project)
	task, err := app.CreateAlienTask(ctx, testAlienTask(agent, project))
	if err != nil {
		t.Fatal(err)
	}
	registration := rp.Registration{ID: ID(), Runtime: "claude", Version: "ClaudeCode-fixture", AccountRef: account, WorkspaceRef: workspace, RequestedMode: "workspace-write", Hours: 1, MaxTasks: 3, MaxChunks: 3, ChunkMinutes: 15, Instance: ID(), AuthState: "ready"}
	if _, err = app.RegisterRuntime(ctx, identity, registration); err != nil {
		t.Fatal(err)
	}
	return identity, registration, task
}
func runtimeClaimInput(in rp.Registration, task string) rp.ClaimInput {
	return rp.ClaimInput{Instance: in.Instance, TaskID: task, Key: ID()}
}
func runtimeManifestFor(in rp.Registration, c RuntimeClaim) rp.Manifest {
	return rp.Manifest{Schema: 1, Runtime: in.Runtime, WorkerID: in.ID, AttemptID: c.AttemptID, WorkspaceRef: in.WorkspaceRef, Mode: "read-only", PolicyVersion: c.Worker.PolicyVersion, Phase: "progress", SessionID: "session-one"}
}
func TestIntegrationRuntimeIsolationPolicyAndLegacyFencing(t *testing.T) {
	admin, app, ctx, other, project, _ := alienIntegration(t)
	identity, in, task := runtimeFixture(t, app, ctx, project, "owner-account", "workspace-one")
	workers, err := app.RuntimeWorkers(ctx)
	if err != nil || len(workers) != 1 || workers[0].DesiredState != "paused" || workers[0].AllowedMode != "read-only" {
		t.Fatal("unsafe default", workers, err)
	}
	if rows, err := app.RuntimeWorkers(other); err != nil || len(rows) != 0 {
		t.Fatal("tenant leak", err)
	}
	if err = app.ControlRuntime(other, in.ID, "resume"); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-tenant control", err)
	}
	if _, err = app.ClaimRuntimeTask(ctx, identity, in.ID, runtimeClaimInput(in, task)); err == nil {
		t.Fatal("paused worker executed")
	}
	if _, err = app.ClaimAlienTask(ctx, identity, task); err == nil {
		t.Fatal("legacy endpoint bypassed supervisor")
	}
	if err = app.ControlRuntime(ctx, in.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	request := runtimeClaimInput(in, task)
	claim, err := app.ClaimRuntimeTask(ctx, identity, in.ID, request)
	if err != nil {
		t.Fatal(err)
	}
	again, err := app.ClaimRuntimeTask(ctx, identity, in.ID, request)
	if err != nil || again.AttemptID != claim.AttemptID || again.Claim.Lease != claim.Claim.Lease {
		t.Fatal("claim redelivery duplicated", err)
	}
	if err = app.RenewAlienLease(ctx, identity, task, claim.Claim.Lease, false); err == nil {
		t.Fatal("legacy heartbeat bypassed process fence")
	}
	progress := AlienProgress{Key: ID(), Lease: claim.Claim.Lease, Summary: "Legacy write"}
	if _, err = app.SaveAlienProgress(ctx, identity, task, "checkpoint", progress); err == nil {
		t.Fatal("manifest omitted")
	}
	manifest := runtimeManifestFor(in, claim)
	progress.Manifest = &manifest
	progress.Key = ID()
	if _, err = app.SaveAlienProgress(ctx, identity, task, "checkpoint", progress); err != nil {
		t.Fatal(err)
	}
	manifest.Phase = "completed"
	progress.Key = ID()
	entry, err := app.SaveAlienProgress(ctx, identity, task, "report", progress)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := app.SaveAlienProgress(ctx, identity, task, "report", progress)
	if err != nil || entry != replay {
		t.Fatal("report redelivery", err)
	}
	saved, err := app.AlienTaskContext(ctx, task, "")
	if err != nil || saved.Task.Status != "awaiting_review" {
		t.Fatal("runtime self-approved", err)
	}
	pulse := rp.Pulse{Instance: in.Instance, State: "ready", AttemptID: claim.AttemptID, TaskLease: claim.Claim.Lease, Release: true}
	out, err := app.PulseRuntime(ctx, identity, in.ID, pulse)
	if err != nil || out.CurrentTaskID != nil {
		t.Fatal("release", err)
	}
	for _, table := range []string{"alien_runtime_workers", "alien_runtime_attempts"} {
		var forced bool
		if err = admin.Pool.QueryRow(ctx, "SELECT relrowsecurity AND relforcerowsecurity FROM pg_class WHERE relname=$1", table).Scan(&forced); err != nil || !forced {
			t.Fatal("RLS", err)
		}
	}
}
func TestIntegrationRuntimeAccountWorkspaceAndQuota(t *testing.T) {
	_, app, ctx, _, project, _ := alienIntegration(t)
	id1, one, task1 := runtimeFixture(t, app, ctx, project, "shared-account", "workspace-a")
	id2, two, task2 := runtimeFixture(t, app, ctx, project, "shared-account", "workspace-b")
	for _, in := range []rp.Registration{one, two} {
		if err := app.ControlRuntime(ctx, in.ID, "resume"); err != nil {
			t.Fatal(err)
		}
	}
	claim, err := app.ClaimRuntimeTask(ctx, id1, one.ID, runtimeClaimInput(one, task1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = app.ClaimRuntimeTask(ctx, id2, two.ID, runtimeClaimInput(two, task2)); err == nil {
		t.Fatal("shared account ran twice")
	}
	out, err := app.PulseRuntime(ctx, id1, one.ID, rp.Pulse{Instance: one.Instance, State: "waiting_quota", Reason: "quota", AttemptID: claim.AttemptID, TaskLease: claim.Claim.Lease, Release: true})
	if err != nil || !out.QuotaBlocked {
		t.Fatal("quota not saved", err)
	}
	// Restart/idle heartbeats cannot erase an unknown account-level reset.
	out, err = app.PulseRuntime(ctx, id1, one.ID, rp.Pulse{Instance: one.Instance, State: "ready", Release: true})
	if err != nil || !out.QuotaBlocked {
		t.Fatal("quota cleared without authority", err)
	}
	if _, err = app.ClaimRuntimeTask(ctx, id2, two.ID, runtimeClaimInput(two, task2)); err == nil {
		t.Fatal("quota not shared across workers")
	}
	if err = app.ControlRuntime(ctx, two.ID, "retry"); err != nil {
		t.Fatal(err)
	}
	c2, err := app.ClaimRuntimeTask(ctx, id2, two.ID, runtimeClaimInput(two, task2))
	if err != nil {
		t.Fatal("explicit retry", err)
	}
	_, third, t3 := runtimeFixture(t, app, ctx, project, "different-account", two.WorkspaceRef)
	if err = app.ControlRuntime(ctx, third.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	var identity3 AlienIdentity
	// Locate the third identity's agent and issue a scoped credential; no owner bypass.
	workers, _ := app.RuntimeWorkers(ctx)
	for _, w := range workers {
		if w.ID == third.ID {
			token, e := app.IssueAlienToken(ctx, w.AgentID, 1)
			if e != nil {
				t.Fatal(e)
			}
			identity3, e = app.AuthenticateAlien(ctx, token.Token)
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	// Re-registration with a rotated token binds the active process explicitly.
	if _, err = app.RegisterRuntime(ctx, identity3, third); err != nil {
		t.Fatal(err)
	}
	if _, err = app.ClaimRuntimeTask(ctx, identity3, third.ID, runtimeClaimInput(third, t3)); err == nil {
		t.Fatal("same workspace ran two writers")
	}
	_ = c2
}
func TestIntegrationRuntimeProcessExpiryContextAndFiniteBudgets(t *testing.T) {
	admin, app, ctx, _, project, _ := alienIntegration(t)
	identity, in, task := runtimeFixture(t, app, ctx, project, "account", "workspace")
	if err := app.ControlRuntime(ctx, in.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	claim, err := app.ClaimRuntimeTask(ctx, identity, in.ID, runtimeClaimInput(in, task))
	if err != nil {
		t.Fatal(err)
	}
	manifest := runtimeManifestFor(in, claim)
	if _, err = app.SaveAlienProgress(ctx, identity, task, "checkpoint", AlienProgress{Key: ID(), Lease: claim.Claim.Lease, Summary: "Step one saved", NextSteps: "Continue step two", Manifest: &manifest}); err != nil {
		t.Fatal(err)
	}
	replacement := in
	replacement.Instance = ID()
	if _, err = app.RegisterRuntime(ctx, identity, replacement); err == nil {
		t.Fatal("live process stolen")
	}
	if _, err = admin.Pool.Exec(ctx, "UPDATE alien_runtime_workers SET instance_until=now()-interval '1 second' WHERE id=$1", in.ID); err != nil {
		t.Fatal(err)
	}
	recovered, err := app.RegisterRuntime(ctx, identity, replacement)
	if err != nil || recovered.CurrentAttemptID != nil {
		t.Fatal("stale process not fenced", err)
	}
	if _, err = app.PulseRuntime(ctx, identity, in.ID, rp.Pulse{Instance: in.Instance, State: "working", AttemptID: claim.AttemptID, TaskLease: claim.Claim.Lease}); err == nil {
		t.Fatal("old process pulse accepted")
	}
	if _, err = app.SaveAlienProgress(ctx, identity, task, "checkpoint", AlienProgress{Key: ID(), Lease: claim.Claim.Lease, Summary: "stale", Manifest: &manifest}); err == nil {
		t.Fatal("stale progress accepted")
	}
	if _, err = admin.Pool.Exec(ctx, "UPDATE alien_tasks SET lease_until=now()-interval '1 second' WHERE id=$1", task); err != nil {
		t.Fatal(err)
	}
	next, err := app.ClaimRuntimeTask(ctx, identity, in.ID, runtimeClaimInput(replacement, task))
	if err != nil || next.Claim.Lease == claim.Claim.Lease {
		t.Fatal("recovery", err)
	}
	found := false
	for _, entry := range next.Claim.Entries {
		var payload AlienProgress
		if json.Unmarshal(entry.Payload, &payload) == nil && payload.Manifest != nil && payload.Summary == "Step one saved" {
			found = true
		}
	}
	if !found {
		t.Fatal("portable checkpoint lost")
	}
	_, err = app.PulseRuntime(ctx, identity, in.ID, rp.Pulse{Instance: replacement.Instance, State: "ready", AttemptID: next.AttemptID, TaskLease: next.Claim.Lease, Release: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Pool.Exec(ctx, "UPDATE alien_runtime_workers SET deadline_at=now()-interval '1 second' WHERE id=$1", in.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = app.ClaimRuntimeTask(ctx, identity, in.ID, runtimeClaimInput(replacement, task)); err == nil {
		t.Fatal("expired window admitted")
	}
	if err = app.ControlRuntime(ctx, in.ID, "resume"); err == nil {
		t.Fatal("resume reset deadline")
	}
}
func TestIntegrationRuntimeCompetingAccountAdmissions(t *testing.T) {
	_, app, ctx, _, project, _ := alienIntegration(t)
	one, a, ta := runtimeFixture(t, app, ctx, project, "same-account", "workspace-one")
	two, b, tb := runtimeFixture(t, app, ctx, project, "same-account", "workspace-two")
	for _, w := range []rp.Registration{a, b} {
		if err := app.ControlRuntime(ctx, w.ID, "resume"); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, work := range []struct {
		id   AlienIdentity
		reg  rp.Registration
		task string
	}{{one, a, ta}, {two, b, tb}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := app.ClaimRuntimeTask(ctx, work.id, work.reg.ID, runtimeClaimInput(work.reg, work.task))
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("account admission winners=%d", success)
	}
}

func TestIntegrationRuntimeSingleProjectAndChunkBudgets(t *testing.T) {
	_, app, ctx, _, project, _ := alienIntegration(t)
	title := "Second workspace project"
	raw, err := app.CreateProject(ctx, ProjectInput{Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	var second struct{ ID string }
	if err = json.Unmarshal(raw, &second); err != nil {
		t.Fatal(err)
	}
	multi := testAlienAgent()
	multi.ProjectIDs = []string{project, second.ID}
	agent, err := app.CreateAlienAgent(ctx, multi)
	if err != nil {
		t.Fatal(err)
	}
	token, err := app.IssueAlienToken(ctx, agent, 1)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := app.AuthenticateAlien(ctx, token.Token)
	if err != nil {
		t.Fatal(err)
	}
	registration := rp.Registration{ID: ID(), Runtime: "claude", Version: "fixture", AccountRef: "account", WorkspaceRef: "workspace", RequestedMode: "read-only", Hours: 1, MaxTasks: 1, MaxChunks: 1, ChunkMinutes: 1, Instance: ID(), AuthState: "ready"}
	if _, err = app.RegisterRuntime(ctx, identity, registration); err == nil {
		t.Fatal("multi-project guest ambiguously bound one directory")
	}
	identity, base, task := runtimeFixture(t, app, ctx, project, "bounded-account", "bounded-workspace")
	base.ID = ID()
	base.MaxChunks = 1
	base.MaxTasks = 1
	if _, err = app.RegisterRuntime(ctx, identity, base); err != nil {
		t.Fatal(err)
	}
	if err = app.ControlRuntime(ctx, base.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	claim, err := app.ClaimRuntimeTask(ctx, identity, base.ID, runtimeClaimInput(base, task))
	if err != nil {
		t.Fatal(err)
	}
	m := runtimeManifestFor(base, claim)
	if err = app.ControlRuntime(ctx, base.ID, "read-only"); err != nil {
		t.Fatal(err)
	}
	if _, err = app.SaveAlienProgress(ctx, identity, task, "checkpoint", AlienProgress{Key: ID(), Lease: claim.Claim.Lease, Summary: "old policy", Manifest: &m}); err == nil {
		t.Fatal("stale policy report accepted")
	}
	_, err = app.PulseRuntime(ctx, identity, base.ID, rp.Pulse{Instance: base.Instance, State: "ready", AttemptID: claim.AttemptID, TaskLease: claim.Claim.Lease, Release: true})
	if err != nil {
		t.Fatal(err)
	}
	if err = app.ControlRuntime(ctx, base.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	if _, err = app.ClaimRuntimeTask(ctx, identity, base.ID, runtimeClaimInput(base, task)); err == nil {
		t.Fatal("resume reset chunk budget")
	}
}
