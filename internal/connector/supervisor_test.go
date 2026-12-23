package connector

import (
	"context"
	"encoding/json"
	"errors"
	rp "github.com/OlegGitH/Rori/internal/runtimeprotocol"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestStandbySupervisorsCanShareAnIdleWorkspace(t *testing.T) {
	one, apiOne, _ := fakeSupervisor(t, Snapshot{}, false)
	two, apiTwo, _ := fakeSupervisor(t, Snapshot{}, false)
	one.Once = false
	two.Once = false
	two.Config.Workspace = one.Config.Workspace
	two.Config.Runtime = "claude"
	apiOne.task.Status = "awaiting_review"
	apiTwo.task.Status = "awaiting_review"
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	done := make(chan error, 2)
	go func() { done <- one.Run(ctx) }()
	go func() { done <- two.Run(ctx) }()
	registered := false
	for i := 0; i < 100; i++ {
		apiOne.mu.Lock()
		readyOne := apiOne.worker.ID != ""
		apiOne.mu.Unlock()
		apiTwo.mu.Lock()
		readyTwo := apiTwo.worker.ID != ""
		apiTwo.mu.Unlock()
		if readyOne && readyTwo {
			registered = true
			break
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if !registered {
		t.Fatal("idle standby was blocked by the primary workspace lock")
	}
}
func TestWorkspaceLockPreventsAdmissionBeforeAnotherChunkStops(t *testing.T) {
	s, api, runner := fakeSupervisor(t, Snapshot{}, true)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, ".rori", "connector-locks")
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockFile(filepath.Join(dir, Digest("workspace/"+s.Config.Workspace)+".lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	if err = s.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if runner.starts != 0 || api.claim.AttemptID != "" {
		t.Fatal("busy local workspace consumed an attempt or started another writer")
	}
}

type fakeRuntimeAPI struct {
	mu            sync.Mutex
	worker        rp.Worker
	task          rp.Task
	claim         rp.RuntimeClaim
	entries       []rp.Entry
	reports       int
	failHeartbeat bool
	states        []string
	lastProgress  rp.Progress
}

func (f *fakeRuntimeAPI) Call(_ context.Context, method, path string, body, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	set := func(value any) error {
		if out == nil {
			return nil
		}
		raw, _ := json.Marshal(value)
		return json.Unmarshal(raw, out)
	}
	switch {
	case strings.HasSuffix(path, "/register"):
		in := body.(rp.Registration)
		f.worker = rp.Worker{ID: in.ID, Runtime: in.Runtime, WorkspaceRef: in.WorkspaceRef, RequestedMode: in.RequestedMode, AllowedMode: "read-only", PolicyVersion: 1, DesiredState: "running", ObservedState: "ready", MaxTasks: 3, MaxChunks: 3, Hours: 1}
		return set(f.worker)
	case method == "GET" && path == "/v1/alien/tasks":
		return set([]rp.Task{f.task})
	case strings.HasSuffix(path, "/claim"):
		attempt := NewID()
		id := f.task.ID
		f.worker.CurrentTaskID = &id
		f.worker.CurrentAttemptID = &attempt
		f.claim = rp.RuntimeClaim{AttemptID: attempt, Worker: f.worker, Claim: rp.Claim{Task: f.task, Lease: "private-task-lease", Entries: f.entries}}
		return set(f.claim)
	case strings.HasSuffix(path, "/heartbeat"):
		in := body.(rp.Pulse)
		if f.failHeartbeat && !in.Release {
			return &APIError{Status: 409}
		}
		f.states = append(f.states, in.State)
		f.worker.ObservedState = in.State
		if in.State == "waiting_quota" {
			f.worker.QuotaBlocked = true
		}
		if in.Release {
			f.worker.CurrentTaskID = nil
			f.worker.CurrentAttemptID = nil
		}
		return set(f.worker)
	case strings.HasSuffix(path, "/checkpoint") || strings.HasSuffix(path, "/report"):
		in := body.(rp.Progress)
		if in.Lease != "private-task-lease" || in.Manifest == nil {
			return errors.New("missing fenced manifest")
		}
		copy := *in.Manifest
		in.Manifest = &copy
		f.lastProgress = in
		f.entries = append(f.entries, rp.Entry{ID: NewID(), Kind: "checkpoint", Payload: rp.EntryPayload{Progress: in}})
		if strings.HasSuffix(path, "/report") {
			f.reports++
			f.task.Status = "awaiting_review"
		}
		return nil
	}
	return errors.New("unexpected guest request")
}

type fakeProcess struct {
	snapshot Snapshot
	done     chan error
	stopOnce sync.Once
	stopped  bool
}

func (p *fakeProcess) Snapshot() Snapshot { return p.snapshot }
func (p *fakeProcess) Done() <-chan error { return p.done }
func (p *fakeProcess) Stop() {
	p.stopOnce.Do(func() {
		p.stopped = true
		select {
		case p.done <- context.Canceled:
		default:
		}
	})
}

type fakeRunner struct {
	process *fakeProcess
	spec    CommandSpec
	starts  int
}

func (f *fakeRunner) Start(_ context.Context, spec CommandSpec) (Running, error) {
	f.spec = spec
	f.starts++
	return f.process, nil
}
func fakeSupervisor(t *testing.T, snapshot Snapshot, completed bool) (*Supervisor, *fakeRuntimeAPI, *fakeRunner) {
	t.Helper()
	config := fixtureConfig(t, "codex")
	api := &fakeRuntimeAPI{task: rp.Task{ID: "task-one", Ref: "ALT-TEST", Title: "read fixture", Status: "queued", Context: json.RawMessage(`{"rules":"Read only; no deployment"}`)}}
	process := &fakeProcess{snapshot: snapshot, done: make(chan error, 1)}
	if completed {
		process.done <- nil
	}
	runner := &fakeRunner{process: process}
	supervisor := &Supervisor{Config: config, API: api, Runner: runner, Once: true, Interval: 5 * time.Millisecond, Doctor: func(context.Context, string) DoctorResult {
		return DoctorResult{State: "ready", Version: "fixture", Runtime: "codex"}
	}}
	return supervisor, api, runner
}
func TestSupervisorCompletesAssignedChunkWithoutPassingGuestCredentials(t *testing.T) {
	tokens := int64(12)
	s, api, runner := fakeSupervisor(t, Snapshot{Text: `{"status":"completed","summary":"Read supplied fixture","next_steps":"","tests":["not run"],"artifacts":[]}`, SessionID: "session-one", Tokens: &tokens}, true)
	if err := s.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if runner.starts != 1 || api.reports != 1 || api.task.Status != "awaiting_review" {
		t.Fatal("missing reviewed handoff")
	}
	if strings.Contains(runner.spec.Input, "private-task-lease") || strings.Contains(strings.Join(runner.spec.Env, "\n"), "RORI_") {
		t.Fatal("supervisor authority entered model process")
	}
	if api.lastProgress.UsageReported || api.lastProgress.Manifest.TokensObserved == nil || *api.lastProgress.Manifest.TokensObserved != 12 {
		t.Fatal("subscription cost/usage misreported")
	}
	saved := readSaved(s.Config, "task-one")
	if saved == nil || !saved.Acknowledged || saved.Manifest.SessionID != "session-one" {
		t.Fatal("local final checkpoint not saved")
	}
}
func TestSupervisorQuotaIsCheckpointedAndDoesNotSelfApproveOrEraseWait(t *testing.T) {
	s, api, _ := fakeSupervisor(t, Snapshot{ErrorCode: "quota", SessionID: "session-one"}, true)
	if err := s.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if api.reports != 0 || api.lastProgress.Manifest.Phase != "quota" || !api.worker.QuotaBlocked {
		t.Fatal("quota became completed or disappeared")
	}
	if api.states[len(api.states)-1] != "waiting_quota" {
		t.Fatal("exit cleared account wait", api.states)
	}
}
func TestSupervisorStopsProcessOnLostLease(t *testing.T) {
	s, api, runner := fakeSupervisor(t, Snapshot{Text: "partial", SessionID: "session-one"}, false)
	api.failHeartbeat = true
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := s.Run(ctx); err == nil {
		t.Fatal("lost heartbeat ignored")
	}
	if !runner.process.stopped || api.reports != 0 {
		t.Fatal("stale process published completion")
	}
}
func TestSupervisorResumesSameProviderWithSavedManifest(t *testing.T) {
	s, api, _ := fakeSupervisor(t, Snapshot{Text: `{"status":"checkpoint","summary":"Step one saved","next_steps":"Do step two","tests":[],"artifacts":[]}`, SessionID: "session-one"}, true)
	if err := s.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	process := &fakeProcess{snapshot: Snapshot{Text: `{"status":"completed","summary":"Step two saved","next_steps":"","tests":[],"artifacts":[]}`, SessionID: "session-one"}, done: make(chan error, 1)}
	process.done <- nil
	next := &fakeRunner{process: process}
	s.Runner = next
	if err := s.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(next.spec.Args, " "), "resume session-one") || !strings.Contains(next.spec.Input, "Step one saved") || api.reports != 1 {
		t.Fatal("continuation context/session missing")
	}
}
func TestSupervisorMalformedOutputNeverCreatesCompletedReport(t *testing.T) {
	s, api, _ := fakeSupervisor(t, Snapshot{Text: "I think I finished everything"}, true)
	if err := s.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if api.reports != 0 || api.lastProgress.Manifest.Phase != "blocked" {
		t.Fatal("unstructured output became completed")
	}
}

func TestLatestManifestHonorsSuccessorCheckpoint(t *testing.T) {
	old := &savedTask{Manifest: &rp.Manifest{Runtime: "codex", AttemptID: "old-attempt", SessionID: "old-session"}}
	newer := &rp.Manifest{Runtime: "gemini", AttemptID: "successor-attempt", SessionID: "new-session"}
	claim := rp.Claim{Entries: []rp.Entry{{Payload: rp.EntryPayload{Progress: rp.Progress{Manifest: newer}}}}}
	if actual := latestManifest(claim, old); actual != newer {
		t.Fatal("local stale session displaced successor context")
	}
}

func TestStandbySupervisorsShareIdleAccountAcrossProjects(t *testing.T) {
	one, a, _ := fakeSupervisor(t, Snapshot{}, false)
	two, b, _ := fakeSupervisor(t, Snapshot{}, false)
	one.Once = false
	two.Once = false
	two.Config.AccountRef = one.Config.AccountRef
	two.Config.Runtime = one.Config.Runtime
	a.task.Status = "awaiting_review"
	b.task.Status = "awaiting_review"
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	done := make(chan error, 2)
	go func() { done <- one.Run(ctx) }()
	go func() { done <- two.Run(ctx) }()
	ready := false
	for range 100 {
		a.mu.Lock()
		ar := a.worker.ID != ""
		a.mu.Unlock()
		b.mu.Lock()
		br := b.worker.ID != ""
		b.mu.Unlock()
		if ar && br {
			ready = true
			break
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if !ready {
		t.Fatal("idle account blocked a separate project")
	}
}
func TestAccountLockPreventsAdmission(t *testing.T) {
	s, api, runner := fakeSupervisor(t, Snapshot{}, true)
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".rori", "connector-locks")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockFile(filepath.Join(dir, Digest("account/"+s.Config.Runtime+"/"+s.Config.AccountRef)+".lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	if err = s.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if runner.starts != 0 || api.claim.AttemptID != "" {
		t.Fatal("busy account consumed an attempt")
	}
}
