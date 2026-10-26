package state

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	rp "paro/internal/runtimeprotocol"
	"sync"
	"testing"
)

func mobileWriteWorker(t *testing.T, s *Store, ctx context.Context, project string) (AlienIdentity, rp.Registration) {
	t.Helper()
	a := testAlienAgent()
	a.Provider = "google-gemini"
	a.ProjectIDs = []string{project}
	id, err := s.CreateAlienAgent(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.IssueAlienToken(ctx, id, 24)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := s.AuthenticateAlien(ctx, token.Token)
	if err != nil {
		t.Fatal(err)
	}
	r := rp.Registration{ID: ID(), Runtime: "gemini", Version: "fixture", Model: "fixture-gemini", HostRef: "same-host", AccountRef: ID(), WorkspaceRef: ID(), RequestedMode: "workspace-write", Hours: 1, MaxTasks: 3, MaxChunks: 3, ChunkMinutes: 15, Instance: ID(), AuthState: "ready"}
	if _, err = s.RegisterRuntime(ctx, identity, r); err != nil {
		t.Fatal(err)
	}
	if err = s.ControlRuntime(ctx, r.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	return identity, r
}
func TestIntegrationMobileLifecycleIsolationAndRecovery(t *testing.T) {
	admin, s, ctx, other, p, _ := alienIntegration(t)
	in := mobileFixture()
	idea, err := s.CreateMobileIdea(ctx, p, in)
	if err != nil {
		t.Fatal(err)
	}
	same, err := s.CreateMobileIdea(ctx, p, in)
	if err != nil || same.ID != idea.ID {
		t.Fatal("duplicate idea", err)
	}
	changed := in
	changed.Title = "changed"
	if _, err = s.CreateMobileIdea(ctx, p, changed); !errors.Is(err, ErrConflict) {
		t.Fatal("key content mismatch", err)
	}
	if _, err = s.CreateMobileIdea(other, p, in); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign idea", err)
	}
	if _, err = s.MobileBoard(other, p); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign board", err)
	}
	identity, worker := fallbackWorker(t, s, ctx, p, "claude")
	input := MobileWorkerInput{WorkerID: worker.ID, Key: "scan-one"}
	scan, err := s.RequestMobileScan(ctx, p, input)
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.RequestMobileScan(ctx, p, input)
	if err != nil || again.ID != scan.ID {
		t.Fatal("scan redelivery", err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.RequestMobileScan(ctx, p, MobileWorkerInput{WorkerID: worker.ID, Key: ID()}); !errors.Is(err, ErrConflict) {
				t.Error("parallel scan accepted", err)
			}
		}()
	}
	wg.Wait()
	var binding string
	if err = admin.Pool.QueryRow(ctx, "SELECT bound_worker_id FROM alien_runtime_task_budgets WHERE task_id=$1", scan.TaskID).Scan(&binding); err != nil || binding != worker.ID {
		t.Fatal("task not bound", binding, err)
	}
	alt := worker
	alt.ID = ID()
	alt.Instance = ID()
	if _, err = s.RegisterRuntime(ctx, identity, alt); err != nil {
		t.Fatal(err)
	}
	if err = s.ControlRuntime(ctx, alt.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ClaimRuntimeTask(ctx, identity, alt.ID, runtimeClaimInput(alt, scan.TaskID)); !errors.Is(err, ErrConflict) {
		t.Fatal("unselected worker admitted", err)
	}
	claim, err := s.ClaimRuntimeTask(ctx, identity, worker.ID, runtimeClaimInput(worker, scan.TaskID))
	if err != nil {
		t.Fatal(err)
	}
	var snapshot []MobileIdea
	var hash string
	var raw []byte
	if err = admin.Pool.QueryRow(ctx, "SELECT snapshot,snapshot_hash FROM mobile_scans WHERE id=$1", scan.ID).Scan(&raw, &hash); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatal(err)
	}
	result := mobileResult(idea)
	result.SnapshotHash = hash
	b, _ := json.Marshal(result)
	m := runtimeManifestFor(worker, claim)
	m.Phase = "completed"
	progress := AlienProgress{Key: ID(), Lease: claim.Claim.Lease, Summary: string(b), Tests: []string{"Not run: assessment only"}, Manifest: &m}
	report, err := s.SaveAlienProgress(ctx, identity, scan.TaskID, "report", progress)
	if err != nil {
		t.Fatal(err)
	}
	if duplicate, err := s.SaveAlienProgress(ctx, identity, scan.TaskID, "report", progress); err != nil || duplicate != report {
		t.Fatal("report duplicate", err)
	}
	if err = s.TickMobileStudio(ctx); err != nil {
		t.Fatal(err)
	}
	if err = s.TickMobileStudio(ctx); err != nil {
		t.Fatal(err)
	}
	board, err := s.MobileBoard(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	scans := board["scans"].([]map[string]any)
	saved := scans[0]["scan"].(MobileScan)
	if saved.Status != "proposed" || saved.ReportID != report {
		t.Fatal("report not imported", saved)
	}
	hash = scans[0]["result_hash"].(string)
	if _, err = s.ImplementMobileIdea(ctx, p, idea.ID, input); !errors.Is(err, ErrConflict) {
		t.Fatal("implemented unapproved idea", err)
	}
	decision := MobileDecisionInput{ScanID: scan.ID, Decision: "approve", ResultHash: "wrong"}
	if err = s.DecideMobileIdea(ctx, p, idea.ID, decision); !errors.Is(err, ErrConflict) {
		t.Fatal("proposal hash bypass", err)
	}
	decision.ResultHash = hash
	if err = s.DecideMobileIdea(other, p, idea.ID, decision); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign approval", err)
	}
	if err = s.DecideMobileIdea(ctx, p, idea.ID, decision); err != nil {
		t.Fatal("JSONB canonical hash approval", err)
	}
	if err = s.DecideMobileIdea(ctx, p, idea.ID, decision); err != nil {
		t.Fatal("decision redelivery", err)
	}
	decision.Decision = "reject"
	if err = s.DecideMobileIdea(ctx, p, idea.ID, decision); !errors.Is(err, ErrConflict) {
		t.Fatal("decision revised", err)
	}
	if _, err = s.ImplementMobileIdea(ctx, p, idea.ID, input); !errors.Is(err, ErrConflict) {
		t.Fatal("read-only worker wrote", err)
	}
	_, writer := mobileWriteWorker(t, s, ctx, p)
	write := MobileWorkerInput{WorkerID: writer.ID, Key: "implementation"}
	if _, err = s.ImplementMobileIdea(ctx, p, idea.ID, write); !errors.Is(err, ErrConflict) {
		t.Fatal("write not explicitly allowed", err)
	}
	if err = s.ControlRuntime(ctx, writer.ID, "allow-edits"); err != nil {
		t.Fatal(err)
	}
	task, err := s.ImplementMobileIdea(ctx, p, idea.ID, write)
	if err != nil {
		t.Fatal(err)
	}
	if duplicate, err := s.ImplementMobileIdea(ctx, p, idea.ID, write); err != nil || task != duplicate {
		t.Fatal("duplicate implementation", err)
	}
	reopened, err := Open(ctx, s.Pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	board, err = reopened.MobileBoard(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	ideas := board["ideas"].([]MobileIdea)
	if ideas[0].Status != "approved" || ideas[0].ImplementationTaskID != task {
		t.Fatal("restart lost approved work", ideas)
	}
	var proposals, decisions, implementations int
	if err = admin.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM events WHERE type='mobile.proposal_ready' AND record_id=$1),(SELECT count(*) FROM events WHERE type='mobile.idea_approved' AND record_id=$2),(SELECT count(*) FROM events WHERE type='mobile.implementation_queued' AND record_id=$2)`, scan.ID, idea.ID).Scan(&proposals, &decisions, &implementations); err != nil {
		t.Fatal(err)
	}
	if proposals != 1 || decisions != 1 || implementations != 1 {
		t.Fatal("duplicate/missing audit events", proposals, decisions, implementations)
	}
	if err = s.tx(other, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(other, "SELECT count(*) FROM mobile_ideas WHERE id=$1", idea.ID).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			t.Fatal("forced RLS leak")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
func TestIntegrationMobileInvalidReportAndCancellation(t *testing.T) {
	_, s, ctx, _, p, _ := alienIntegration(t)
	in := mobileFixture()
	if _, err := s.CreateMobileIdea(ctx, p, in); err != nil {
		t.Fatal(err)
	}
	identity, w := fallbackWorker(t, s, ctx, p, "codex")
	scan, err := s.RequestMobileScan(ctx, p, MobileWorkerInput{WorkerID: w.ID, Key: ID()})
	if err != nil {
		t.Fatal(err)
	}
	claim, err := s.ClaimRuntimeTask(ctx, identity, w.ID, runtimeClaimInput(w, scan.TaskID))
	if err != nil {
		t.Fatal(err)
	}
	m := runtimeManifestFor(w, claim)
	m.Phase = "completed"
	if _, err = s.SaveAlienProgress(ctx, identity, scan.TaskID, "report", AlienProgress{Key: ID(), Lease: claim.Claim.Lease, Summary: "Unsupported free-text report", Manifest: &m}); err != nil {
		t.Fatal(err)
	}
	if err = s.TickMobileStudio(ctx); err != nil {
		t.Fatal(err)
	}
	board, err := s.MobileBoard(ctx, p)
	if err != nil || board["scans"].([]map[string]any)[0]["scan"].(MobileScan).Status != "invalid" {
		t.Fatal("invalid report presented as proposal", err)
	}
	next, err := s.RequestMobileScan(ctx, p, MobileWorkerInput{WorkerID: w.ID, Key: ID()})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.CancelAlienTask(ctx, next.TaskID); err != nil {
		t.Fatal(err)
	}
	if err = s.TickMobileStudio(ctx); err != nil {
		t.Fatal(err)
	}
	board, err = s.MobileBoard(ctx, p)
	if err != nil || board["scans"].([]map[string]any)[0]["scan"].(MobileScan).Status != "canceled" {
		t.Fatal("cancellation lost", err)
	}
}
func TestIntegrationMobileBoundTaskFallback(t *testing.T) {
	_, s, ctx, _, p, _ := alienIntegration(t)
	if _, err := s.CreateMobileIdea(ctx, p, mobileFixture()); err != nil {
		t.Fatal(err)
	}
	si, source := fallbackWorker(t, s, ctx, p, "codex")
	ti, target := fallbackWorker(t, s, ctx, p, "claude")
	scan, err := s.RequestMobileScan(ctx, p, MobileWorkerInput{WorkerID: source.ID, Key: ID()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveRuntimeFallback(ctx, source.ID, RuntimeFallbackInput{TargetWorkerID: target.ID, Enabled: true, Hours: 1, MaxTransfers: 1, Key: ID()}); err != nil {
		t.Fatal(err)
	}
	claim, err := s.ClaimRuntimeTask(ctx, si, source.ID, runtimeClaimInput(source, scan.TaskID))
	if err != nil {
		t.Fatal(err)
	}
	m := runtimeManifestFor(source, claim)
	m.Phase = "quota"
	if _, err = s.SaveAlienProgress(ctx, si, scan.TaskID, "checkpoint", AlienProgress{Key: ID(), Lease: claim.Claim.Lease, Summary: "Saved work before quota", Manifest: &m}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.PulseRuntime(ctx, si, source.ID, rp.Pulse{Instance: source.Instance, State: "waiting_quota", Reason: "quota", AttemptID: claim.AttemptID, TaskLease: claim.Claim.Lease, Release: true}); err != nil {
		t.Fatal(err)
	}
	if err = s.TickRuntimeFallbacks(ctx); err != nil {
		t.Fatal(err)
	}
	saved, err := s.AlienTaskContext(ctx, scan.TaskID, "")
	if err != nil || saved.Task.AgentID != ti.AgentID {
		t.Fatal("prebound source task did not transfer", err)
	}
	if _, err = s.ClaimRuntimeTask(ctx, ti, target.ID, runtimeClaimInput(target, scan.TaskID)); err != nil {
		t.Fatal("target could not claim transferred budget", err)
	}
}
