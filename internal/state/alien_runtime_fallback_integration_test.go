package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	rp "github.com/OlegGitH/Rori/internal/runtimeprotocol"
)

func fallbackWorker(t *testing.T, s *Store, ctx context.Context, project, kind string) (AlienIdentity, rp.Registration) {
	t.Helper()
	in := testAlienAgent()
	in.Provider = rp.Provider(kind)
	in.ProjectIDs = []string{project}
	agent, err := s.CreateAlienAgent(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.IssueAlienToken(ctx, agent, 24)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := s.AuthenticateAlien(ctx, token.Token)
	if err != nil {
		t.Fatal(err)
	}
	r := rp.Registration{ID: ID(), Runtime: kind, Version: "fixture", Model: "fixture-" + kind, HostRef: "same-host", AccountRef: "owner-" + kind, WorkspaceRef: "same-workspace", RequestedMode: "read-only", Hours: 1, MaxTasks: 3, MaxChunks: 3, ChunkMinutes: 15, Instance: ID(), AuthState: "ready"}
	if _, err = s.RegisterRuntime(ctx, identity, r); err != nil {
		t.Fatal(err)
	}
	if err = s.ControlRuntime(ctx, r.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	return identity, r
}

type fallbackTest struct {
	s              *Store
	ctx            context.Context
	source, target rp.Registration
	si, ti         AlienIdentity
	task           string
	claim          RuntimeClaim
	policy         RuntimeFallbackInput
}

func newFallbackTest(t *testing.T, s *Store, ctx context.Context, project string) fallbackTest {
	t.Helper()
	si, source := fallbackWorker(t, s, ctx, project, "codex")
	ti, target := fallbackWorker(t, s, ctx, project, "claude")
	task, err := s.CreateAlienTask(ctx, testAlienTask(si.AgentID, project))
	if err != nil {
		t.Fatal(err)
	}
	claim, err := s.ClaimRuntimeTask(ctx, si, source.ID, runtimeClaimInput(source, task))
	if err != nil {
		t.Fatal(err)
	}
	m := runtimeManifestFor(source, claim)
	m.Phase = "quota"
	if _, err = s.SaveAlienProgress(ctx, si, task, "checkpoint", AlienProgress{Key: ID(), Lease: claim.Claim.Lease, Summary: "Step 1 implemented; continue with verification", NextSteps: "Test the saved change", Manifest: &m}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.PulseRuntime(ctx, si, source.ID, rp.Pulse{Instance: source.Instance, State: "waiting_quota", Reason: "quota", AttemptID: claim.AttemptID, TaskLease: claim.Claim.Lease, Release: true}); err != nil {
		t.Fatal(err)
	}
	policy := RuntimeFallbackInput{TargetWorkerID: target.ID, Enabled: true, Hours: 1, MaxTransfers: 3, Key: ID()}
	if _, err = s.SaveRuntimeFallback(ctx, source.ID, policy); err != nil {
		t.Fatal(err)
	}
	return fallbackTest{s, ctx, source, target, si, ti, task, claim, policy}
}
func TestIntegrationRuntimeFallbackQuotaAtomicContextAndNoBudgetReset(t *testing.T) {
	admin, s, ctx, other, project, _ := alienIntegration(t)
	f := newFallbackTest(t, s, ctx, project)
	if p, err := s.SaveRuntimeFallback(ctx, f.source.ID, f.policy); err != nil || p.Version != 1 {
		t.Fatal("idempotent save", p, err)
	}
	changed := f.policy
	changed.Hours = 2
	if _, err := s.SaveRuntimeFallback(ctx, f.source.ID, changed); !errors.Is(err, ErrConflict) {
		t.Fatal("changed key payload", err)
	}
	if list, err := s.RuntimeFallbacks(other); err != nil || len(list) != 0 {
		t.Fatal("RLS leak", err)
	}
	if _, err := s.SaveRuntimeFallback(other, f.source.ID, f.policy); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-org control", err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for range 6 {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- s.TickRuntimeFallbacks(ctx) }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	saved, err := s.AlienTaskContext(ctx, f.task, "")
	if err != nil || saved.Task.AgentID != f.ti.AgentID || saved.Task.Status != "queued" {
		t.Fatal("handover", err)
	}
	var entries, events, attempts int
	if err = admin.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM alien_entries WHERE task_id=$1 AND kind='handover'),(SELECT count(*) FROM events WHERE record_id=$1 AND type='alien.fallback_transferred'),(SELECT count(*) FROM alien_runtime_attempts WHERE task_id=$1)`, f.task).Scan(&entries, &events, &attempts); err != nil {
		t.Fatal(err)
	}
	if entries != 1 || events != 1 || attempts != 1 {
		t.Fatal("duplicate work", entries, events, attempts)
	}
	m := runtimeManifestFor(f.source, f.claim)
	if _, err = s.SaveAlienProgress(ctx, f.si, f.task, "checkpoint", AlienProgress{Key: ID(), Lease: f.claim.Claim.Lease, Summary: "stale", Manifest: &m}); !errors.Is(err, ErrNotFound) {
		t.Fatal("old worker wrote after handover", err)
	}
	next, err := s.ClaimRuntimeTask(ctx, f.ti, f.target.ID, runtimeClaimInput(f.target, f.task))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range next.Claim.Entries {
		var payload AlienProgress
		_ = json.Unmarshal(entry.Payload, &payload)
		if payload.Summary == "Step 1 implemented; continue with verification" {
			found = true
		}
	}
	if !found {
		t.Fatal("portable context lost")
	}
	// Higher target budgets cannot create more chunks or extend the original task.
	if _, err = admin.Pool.Exec(ctx, `UPDATE alien_runtime_task_budgets SET deadline_at=now()-interval '1 second' WHERE task_id=$1`, f.task); err != nil {
		t.Fatal(err)
	}
	if _, err = s.PulseRuntime(ctx, f.ti, f.target.ID, rp.Pulse{Instance: f.target.Instance, State: "ready", AttemptID: next.AttemptID, TaskLease: next.Claim.Lease, Release: true}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ClaimRuntimeTask(ctx, f.ti, f.target.ID, runtimeClaimInput(f.target, f.task)); !errors.Is(err, ErrConflict) {
		t.Fatal("original deadline reset", err)
	}
	for _, table := range []string{"alien_runtime_fallbacks", "alien_runtime_task_budgets"} {
		var forced bool
		if err = admin.Pool.QueryRow(ctx, `SELECT relrowsecurity AND relforcerowsecurity FROM pg_class WHERE relname=$1`, table).Scan(&forced); err != nil || !forced {
			t.Fatal("missing forced RLS", table, err)
		}
	}
}
func TestIntegrationRuntimeFallbackDenials(t *testing.T) {
	cases := []string{"disabled", "expired", "target_paused", "target_offline", "target_quota", "target_budget", "target_revoked", "source_stopped", "source_revoked", "task_canceled", "permission_expansion", "no_checkpoint", "chunk_budget", "one_transfer", "policy_limit"}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			admin, s, ctx, _, project, _ := alienIntegration(t)
			f := newFallbackTest(t, s, ctx, project)
			queries := map[string]string{
				"disabled":             `UPDATE alien_runtime_fallbacks SET enabled=false WHERE source_worker_id=$1`,
				"expired":              `UPDATE alien_runtime_fallbacks SET expires_at=now()-interval '1 second' WHERE source_worker_id=$1`,
				"target_paused":        `UPDATE alien_runtime_workers SET desired_state='paused' WHERE id=$2`,
				"target_offline":       `UPDATE alien_runtime_workers SET last_seen=now()-interval '1 minute',instance_until=now()-interval '1 second' WHERE id=$2`,
				"target_quota":         `UPDATE alien_runtime_workers SET quota_blocked=true WHERE id=$2`,
				"target_budget":        `UPDATE alien_runtime_workers SET deadline_at=now()-interval '1 second' WHERE id=$2`,
				"target_revoked":       `UPDATE alien_tokens SET revoked_at=now() WHERE id=(SELECT credential_id FROM alien_runtime_workers WHERE id=$2)`,
				"source_stopped":       `UPDATE alien_runtime_workers SET desired_state='stopped' WHERE id=$1`,
				"source_revoked":       `UPDATE alien_tokens SET revoked_at=now() WHERE id=(SELECT credential_id FROM alien_runtime_workers WHERE id=$1)`,
				"permission_expansion": `UPDATE alien_runtime_workers SET requested_mode='workspace-write',allowed_mode='workspace-write' WHERE id=$2`,
				"chunk_budget":         `UPDATE alien_runtime_task_budgets SET max_chunks=1 WHERE task_id=$3`,
				"one_transfer":         `UPDATE alien_runtime_task_budgets SET fallback_used=true WHERE task_id=$3`,
				"policy_limit":         `UPDATE alien_runtime_fallbacks SET transfers=max_transfers WHERE source_worker_id=$1`,
			}
			if name == "task_canceled" {
				if err := s.CancelAlienTask(ctx, f.task); err != nil {
					t.Fatal(err)
				}
			} else if name == "no_checkpoint" {
				// Keep append-only entries intact; use another attempt with no entry.
				if _, err := admin.Pool.Exec(ctx, `INSERT INTO alien_runtime_attempts(id,worker_id,task_id,operation_key,status,started_at,organization_id) VALUES($1,$2,$3,$4,'quota',now()+interval '1 second',$5)`, ID(), f.source.ID, f.task, ID(), OrganizationID(ctx)); err != nil {
					t.Fatal(err)
				}
			} else {
				q := queries[name] // Explicit numbered parameters need casts for unused placeholders.
				q = `WITH parameters AS (SELECT $1::text,$2::text,$3::text) ` + q
				if _, err := admin.Pool.Exec(ctx, q, f.source.ID, f.target.ID, f.task); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.TickRuntimeFallbacks(ctx); err != nil {
				t.Fatal(err)
			}
			saved, err := s.AlienTaskContext(ctx, f.task, "")
			if err != nil || saved.Task.AgentID != f.si.AgentID {
				t.Fatal("unsafe transfer", err)
			}
		})
	}
}
func TestIntegrationRuntimeFallbackCrashWaitsForBothLeases(t *testing.T) {
	admin, s, ctx, _, project, _ := alienIntegration(t)
	f := newFallbackTest(t, s, ctx, project)
	// Resume the source for a second chunk, then simulate its process dying.
	if err := s.ControlRuntime(ctx, f.source.ID, "retry"); err != nil {
		t.Fatal(err)
	}
	c, err := s.ClaimRuntimeTask(ctx, f.si, f.source.ID, runtimeClaimInput(f.source, f.task))
	if err != nil {
		t.Fatal(err)
	}
	m := runtimeManifestFor(f.source, c)
	if _, err = s.SaveAlienProgress(ctx, f.si, f.task, "checkpoint", AlienProgress{Key: ID(), Lease: c.Claim.Lease, Summary: "Crash-safe checkpoint", Manifest: &m}); err != nil {
		t.Fatal(err)
	}
	f.policy.OnWorkerLoss = true
	f.policy.BaseVersion = 1
	f.policy.Key = ID()
	if _, err = s.SaveRuntimeFallback(ctx, f.source.ID, f.policy); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Pool.Exec(ctx, `UPDATE alien_runtime_workers SET instance_until=now()-interval '1 second' WHERE id=$1`, f.source.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.TickRuntimeFallbacks(ctx); err != nil {
		t.Fatal(err)
	}
	before, _ := s.AlienTaskContext(ctx, f.task, "")
	if before.Task.AgentID != f.si.AgentID {
		t.Fatal("live task lease stolen")
	}
	if _, err = admin.Pool.Exec(ctx, `UPDATE alien_tasks SET lease_until=now()-interval '1 second' WHERE id=$1`, f.task); err != nil {
		t.Fatal(err)
	}
	if err = s.TickRuntimeFallbacks(ctx); err != nil {
		t.Fatal(err)
	}
	after, _ := s.AlienTaskContext(ctx, f.task, "")
	if after.Task.AgentID != f.ti.AgentID {
		t.Fatal("expired worker not recovered")
	}
	if _, err = s.ClaimRuntimeTask(ctx, f.ti, f.target.ID, runtimeClaimInput(f.target, f.task)); err != nil {
		t.Fatal("budget lost on crash handover", err)
	}
}
func TestIntegrationRuntimeFallbackRejectsChainsAndFrozenModelChanges(t *testing.T) {
	_, s, ctx, _, project, _ := alienIntegration(t)
	f := newFallbackTest(t, s, ctx, project)
	_, third := fallbackWorker(t, s, ctx, project, "gemini")
	chain := f.policy
	chain.TargetWorkerID = third.ID
	chain.Key = ID()
	if _, err := s.SaveRuntimeFallback(ctx, f.target.ID, chain); !errors.Is(err, ErrConflict) {
		t.Fatal("fallback chain allowed", err)
	}
	cycle := f.policy
	cycle.TargetWorkerID = f.source.ID
	cycle.Key = ID()
	if _, err := s.SaveRuntimeFallback(ctx, f.target.ID, cycle); !errors.Is(err, ErrConflict) {
		t.Fatal("cycle allowed", err)
	}
	changed := f.source
	changed.Model = "different-model"
	if _, err := s.RegisterRuntime(ctx, f.si, changed); !errors.Is(err, ErrConflict) {
		t.Fatal("frozen model changed", err)
	}
}

func TestIntegrationRuntimeFallbackLargerTargetCannotResetChunkBudget(t *testing.T) {
	admin, s, ctx, _, project, _ := alienIntegration(t)
	f := newFallbackTest(t, s, ctx, project)
	if _, err := admin.Pool.Exec(ctx, `UPDATE alien_runtime_workers SET max_chunks=20 WHERE id=$1`, f.target.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.TickRuntimeFallbacks(ctx); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		c, err := s.ClaimRuntimeTask(ctx, f.ti, f.target.ID, runtimeClaimInput(f.target, f.task))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.PulseRuntime(ctx, f.ti, f.target.ID, rp.Pulse{Instance: f.target.Instance, State: "ready", AttemptID: c.AttemptID, TaskLease: c.Claim.Lease, Release: true}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.ClaimRuntimeTask(ctx, f.ti, f.target.ID, runtimeClaimInput(f.target, f.task)); !errors.Is(err, ErrConflict) {
		t.Fatal("target reset the original three-chunk allowance", err)
	}
}

func TestIntegrationRuntimeFallbackBindsSelectedWorkerAtAdmission(t *testing.T) {
	_, s, ctx, _, project, _ := alienIntegration(t)
	f := newFallbackTest(t, s, ctx, project)
	if err := s.TickRuntimeFallbacks(ctx); err != nil {
		t.Fatal(err)
	}
	other := f.target
	other.ID = ID()
	other.Instance = ID()
	other.HostRef = "other-host"
	other.WorkspaceRef = "other-workspace"
	other.Model = "other-model"
	other.AccountRef = "other-account"
	if _, err := s.RegisterRuntime(ctx, f.ti, other); err != nil {
		t.Fatal(err)
	}
	if err := s.ControlRuntime(ctx, other.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimRuntimeTask(ctx, f.ti, other.ID, runtimeClaimInput(other, f.task)); !errors.Is(err, ErrConflict) {
		t.Fatal("another worker bypassed the selected standby's host/workspace/model", err)
	}
	third, _, _ := mustAlien(t, s, ctx, project)
	if err := s.HandoverAlienTask(ctx, f.task, AlienHandover{AgentID: third, ExpectedAgentID: f.ti.AgentID, Key: ID()}); !errors.Is(err, ErrConflict) {
		t.Fatal("manual reassignment silently bypassed the continuation binding", err)
	}
	if _, err := s.ClaimRuntimeTask(ctx, f.ti, f.target.ID, runtimeClaimInput(f.target, f.task)); err != nil {
		t.Fatal("designated standby rejected", err)
	}
}

func TestIntegrationRuntimeFallbackSchedulerPassesFirstHundredPolicies(t *testing.T) {
	_, s, ctx, _, project, _ := alienIntegration(t)
	f := newFallbackTest(t, s, ctx, project)
	for i := 0; i < 105; i++ {
		r := f.source
		r.ID = fmt.Sprintf("00000000000000000000000000000000%03d", i)
		r.Instance = ID()
		if _, err := s.RegisterRuntime(ctx, f.si, r); err != nil {
			t.Fatal(err)
		}
		p := f.policy
		p.Key = ID()
		if _, err := s.SaveRuntimeFallback(ctx, r.ID, p); err != nil {
			t.Fatal(err)
		}
	}
	page, err := s.RuntimeFallbacks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 100 {
		t.Fatal("fixture did not reach the UI limit")
	}
	for _, p := range page {
		if p.SourceWorkerID == f.source.ID {
			t.Fatal("fixture did not put the runnable policy after the first page")
		}
	}
	if err = s.TickRuntimeFallbacks(ctx); err != nil {
		t.Fatal(err)
	}
	task, err := s.AlienTaskContext(ctx, f.task, "")
	if err != nil || task.Task.AgentID != f.ti.AgentID {
		t.Fatal("scheduler starved policy after the first hundred", err)
	}
}

func TestIntegrationRuntimeFallbackMigrationBackfillsAdmissionBinding(t *testing.T) {
	admin, s, ctx, _, project, _ := alienIntegration(t)
	f := newFallbackTest(t, s, ctx, project)
	if err := s.TickRuntimeFallbacks(ctx); err != nil {
		t.Fatal(err)
	}
	tx, err := admin.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if err = bindOrganization(ctx, tx); err != nil {
		t.Fatal(err)
	}
	// Reconstruct the pre-40 shape only inside a rolled-back test transaction,
	// then execute the actual embedded forward migration against real history.
	// No downgrade is committed, and application tables/fixtures are restored.
	if _, err = tx.Exec(ctx, `ALTER TABLE alien_runtime_task_budgets DROP COLUMN bound_worker_id`); err != nil {
		t.Fatal(err)
	}
	script, err := migrations.ReadFile("migrations/00040_runtime_fallback_binding.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, strings.Split(string(script), "-- +goose Down")[0]); err != nil {
		t.Fatal(err)
	}
	// Exercise admission as the application role. The migration administrator
	// bypasses RLS and would see other organizations' account/workspace aliases.
	if _, err = tx.Exec(ctx, `SET LOCAL ROLE jarvis`); err != nil {
		t.Fatal(err)
	}
	var bound string
	if err = tx.QueryRow(ctx, `SELECT bound_worker_id FROM alien_runtime_task_budgets WHERE task_id=$1`, f.task).Scan(&bound); err != nil || bound != f.target.ID {
		t.Fatal("existing handover lost its selected worker", bound, err)
	}
	selected, err := runtimeWorkerTx(ctx, tx, f.target.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = runtimeCapacity(ctx, tx, selected, f.task); err != nil {
		t.Fatal("backfilled worker could not continue", err)
	}
	substitute := selected
	substitute.ID = ID()
	if err = runtimeCapacity(ctx, tx, substitute, f.task); !errors.Is(err, ErrConflict) {
		t.Fatal("backfill did not enforce designated-worker admission", err)
	}
}
