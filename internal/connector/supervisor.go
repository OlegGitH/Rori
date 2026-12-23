package connector

import (
	"context"
	"errors"
	"fmt"
	rp "github.com/OlegGitH/Rori/internal/runtimeprotocol"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Supervisor struct {
	Config   Config
	API      API
	Runner   Runner
	Doctor   func(context.Context, string) DoctorResult
	Interval time.Duration
	Once     bool
	Log      func(string)
}

func (s *Supervisor) call(ctx context.Context, method, path string, body, out any) error {
	bounded, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	return s.API.Call(bounded, method, path, body, out)
}
func (s *Supervisor) log(message string) {
	if s.Log != nil {
		s.Log(message)
	}
}
func (s *Supervisor) Run(ctx context.Context) error {
	c := s.Config
	if err := c.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(c.StateDir, 0700); err != nil {
		return err
	}
	// OS-backed locks release automatically on process death; aliases are shared across local configurations.
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	locks := filepath.Join(home, ".rori", "connector-locks")
	if err = os.MkdirAll(locks, 0700); err != nil {
		return err
	}
	unlock, err := lockFile(filepath.Join(locks, Digest("worker/"+c.ID)+".lock"))
	if err != nil {
		return errors.New("this worker configuration already has a local connector")
	}
	defer unlock()
	check := s.Doctor
	if check == nil {
		check = Doctor
	}
	doctor := check(ctx, c.Runtime)
	instance := NewID()
	hostRef, err := localHostReference(home)
	if err != nil {
		return err
	}
	registration := rp.Registration{ID: c.ID, Runtime: c.Runtime, Version: doctor.Version, Model: c.Model, HostRef: hostRef, AccountRef: c.AccountRef, WorkspaceRef: Digest(c.Workspace), RequestedMode: c.Mode, Hours: c.Hours, MaxTasks: c.MaxTasks, MaxChunks: c.MaxChunks, ChunkMinutes: c.ChunkMinutes, Instance: instance, AuthState: doctor.State}
	var worker rp.Worker
	waitUntil := time.Now().Add(100 * time.Second)
	for {
		err = s.call(ctx, "POST", "/v1/alien/runtime/register", registration, &worker)
		if err == nil {
			break
		}
		var apiError *APIError
		if !errors.As(err, &apiError) || apiError.Status != 409 || time.Now().After(waitUntil) {
			return err
		}
		s.log("Waiting for the previous process lease; no new chunk has been started.")
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(10 * time.Second):
		}
	}
	interval := s.Interval
	if interval == 0 {
		interval = PulseInterval
	}
	timer := time.NewTicker(interval)
	defer timer.Stop()
	state, reason := doctor.State, ""
	if worker.QuotaBlocked {
		state = "waiting_quota"
		reason = "quota"
	}
	if doctor.State != "ready" {
		reason = "sign_in"
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		exitState := state
		if state == "ready" || state == "working" || state == "paused" {
			exitState = "stopped"
		}
		_, _ = s.pulse(cleanup, instance, worker, exitState, reason, true, "", "")
	}()
	s.log("Registered " + c.Runtime + " worker " + c.ID + "; use Rori → Alien Agents → Local session workers to enable it.")
	if doctor.State != "ready" {
		_, _ = s.pulse(ctx, instance, worker, doctor.State, reason, true, "", "")
		return errors.New("official CLI needs installation, supported version or subscription sign-in")
	}
	for {
		if ctx.Err() != nil {
			return nil
		}
		if worker.DesiredState == "stopped" {
			return nil
		}
		if worker.DeadlineAt != nil && !time.Now().Before(*worker.DeadlineAt) {
			state = "window_complete"
			reason = "window_end"
			_, _ = s.pulse(ctx, instance, worker, state, reason, true, "", "")
			return nil
		}
		if worker.DesiredState == "running" && state == "ready" {
			executed, nextState, nextReason, e := s.pickAndRun(ctx, instance, &worker)
			if e != nil {
				return e
			}
			state, reason = nextState, nextReason
			if executed && s.Once {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-timer.C:
		}
		oldRetry := worker.RetryVersion
		current, e := s.pulse(ctx, instance, worker, state, reason, true, "", "")
		if e != nil {
			return e
		}
		worker = current
		if worker.RetryVersion != oldRetry {
			doctor = check(ctx, c.Runtime)
			state = doctor.State
			reason = ""
		} else if state == "waiting_quota" && worker.QuotaUntil != nil && !time.Now().Before(*worker.QuotaUntil) {
			state = "ready"
			reason = ""
		}
	}
}
func (s *Supervisor) pulse(ctx context.Context, instance string, w rp.Worker, state, reason string, release bool, attempt, lease string) (rp.Worker, error) {
	var out rp.Worker
	input := rp.Pulse{Instance: instance, State: state, Reason: reason, AttemptID: attempt, TaskLease: lease, Release: release, RetryVersion: w.RetryVersion}
	if state == "waiting_quota" {
		input.QuotaUntil = w.QuotaUntil
	}
	err := s.call(ctx, "POST", "/v1/alien/runtime/"+s.Config.ID+"/heartbeat", input, &out)
	return out, err
}
func (s *Supervisor) pickAndRun(ctx context.Context, instance string, w *rp.Worker) (bool, string, string, error) {
	var tasks []rp.Task
	if err := s.call(ctx, "GET", "/v1/alien/tasks", nil, &tasks); err != nil {
		return false, "interrupted", "lease_lost", err
	}
	for _, task := range tasks {
		if task.Status != "queued" && !(task.Status == "running" && !task.LeaseActive) {
			continue
		}
		// Idle standby workers can coexist. Hold the OS workspace lock from
		// before admission until the child has stopped and progress is saved.
		home, err := os.UserHomeDir()
		if err != nil {
			return false, "blocked", "configuration", err
		}
		accountUnlock, err := lockFile(filepath.Join(home, ".rori", "connector-locks", Digest("account/"+s.Config.Runtime+"/"+s.Config.AccountRef)+".lock"))
		if err != nil {
			continue
		}
		unlock, err := lockFile(filepath.Join(home, ".rori", "connector-locks", Digest("workspace/"+s.Config.Workspace)+".lock"))
		if err != nil {
			accountUnlock()
			continue
		}
		executed, state, reason, err := s.admitAndRun(ctx, instance, w, task)
		unlock()
		accountUnlock()
		if !executed && err == nil {
			continue
		}
		return executed, state, reason, err
	}
	return false, "ready", "", nil
}

func (s *Supervisor) admitAndRun(ctx context.Context, instance string, w *rp.Worker, task rp.Task) (bool, string, string, error) {
	var claim rp.RuntimeClaim
	key := NewID()
	request := rp.ClaimInput{Instance: instance, TaskID: task.ID, Key: key}
	if err := PrivateJSON(filepath.Join(s.Config.StateDir, "pending-claim.json"), request); err != nil {
		return false, "blocked", "configuration", err
	}
	var err error
	// Repeating a lost response uses the same operation key; no duplicate attempt is admitted.
	for tries := 0; tries < 2; tries++ {
		err = s.call(ctx, "POST", "/v1/alien/runtime/"+s.Config.ID+"/claim", request, &claim)
		if err == nil {
			break
		}
		var api *APIError
		if errors.As(err, &api) {
			break
		}
	}
	if err != nil {
		var api *APIError
		if errors.As(err, &api) && api.Status == 409 {
			return false, "ready", "", nil
		}
		return false, "interrupted", "lease_lost", err
	}
	_ = os.Remove(filepath.Join(s.Config.StateDir, "pending-claim.json"))
	*w = claim.Worker
	state, reason, err := s.runClaim(ctx, instance, &claim)
	*w = claim.Worker
	return true, state, reason, err
}
func (s *Supervisor) runClaim(ctx context.Context, instance string, claim *rp.RuntimeClaim) (string, string, error) {
	c := s.Config
	w := claim.Worker
	mode := "read-only"
	if c.Mode == "workspace-write" && w.AllowedMode == "workspace-write" {
		mode = "workspace-write"
	}
	manifest := rp.Manifest{Schema: 1, Runtime: c.Runtime, WorkerID: c.ID, AttemptID: claim.AttemptID, WorkspaceRef: Digest(c.Workspace), Mode: mode, PolicyVersion: w.PolicyVersion, Phase: "started"}
	manifest.BaseRevision, manifest.ChangesHash, manifest.ChangedFiles = RepositoryManifest(c.Workspace)
	saved := readSaved(c, claim.Claim.Task.ID)
	previous := latestManifest(claim.Claim, saved)
	prompt, err := BuildPrompt(claim.Claim, previous)
	if err != nil {
		return s.finishClaim(ctx, instance, claim, &manifest, Report{Status: "blocked", Summary: "Context exceeds the bounded input package.", NextSteps: "Curate saved project/task context before retrying."}, "blocked", "configuration")
	}
	if err = s.progress(ctx, claim, &manifest, "checkpoint", Report{Summary: "Starting bounded " + c.Runtime + " chunk with persisted context.", NextSteps: "Complete the assigned acceptance criteria or checkpoint the exact next step."}, "start"); err != nil {
		return "interrupted", "lease_lost", err
	}
	fingerprint := Digest(string(claim.Claim.Task.Context) + claim.Claim.Task.Instructions + mode + fmt.Sprint(w.PolicyVersion))
	// A saved final response can be rebound after a lost acknowledgement, without invoking the CLI again.
	if saved != nil && !saved.Acknowledged && saved.Report != nil && saved.Report.Status == "completed" && saved.ContextHash == fingerprint && saved.Manifest != nil && saved.Manifest.ChangesHash != "" && saved.Manifest.ChangesHash == manifest.ChangesHash {
		manifest.SessionID = saved.Manifest.SessionID
		manifest.TokensObserved = saved.Manifest.TokensObserved
		return s.finishClaim(ctx, instance, claim, &manifest, *saved.Report, "ready", "")
	}
	spec, err := BuildCommand(c, w, previous, prompt)
	if err != nil {
		return "blocked", "configuration", err
	}
	chunk, cancel := context.WithTimeout(ctx, time.Duration(c.ChunkMinutes)*time.Minute)
	defer cancel()
	runner := s.Runner
	if runner == nil {
		runner = ProcessRunner{}
	}
	running, err := runner.Start(chunk, spec)
	if err != nil {
		return s.finishClaim(ctx, instance, claim, &manifest, Report{Status: "blocked", Summary: "Could not start the configured local client.", NextSteps: "Check official CLI installation, version and local sign-in."}, "blocked", "client_error")
	}
	defer running.Stop()
	interval := s.Interval
	if interval == 0 {
		interval = PulseInterval
	}
	timer := time.NewTicker(interval)
	defer timer.Stop()
	checkpointSeq := 0
	for {
		select {
		case err = <-running.Done():
			snapshot := running.Snapshot()
			updateManifest(&manifest, snapshot, c.Workspace)
			report, decodeErr := DecodeReport(snapshot.Text)
			state, reason := "ready", ""
			if err != nil || snapshot.ErrorCode != "" {
				state = "blocked"
				reason = snapshot.ErrorCode
				if reason == "" {
					reason = "client_error"
				}
				if reason == "quota" {
					state = "waiting_quota"
				} else if reason == "sign_in" {
					state = "needs_sign_in"
				}
				report = Report{Status: "checkpoint", Summary: "Local client stopped before a verified final report. Saved output: " + snapshot.Text, NextSteps: "Resolve " + reason + " and resume from the saved manifest. Inspect partial workspace changes before continuing."}
			}
			if chunk.Err() != nil {
				state = "ready"
				reason = "chunk_timeout"
				report = Report{Status: "checkpoint", Summary: "Bounded chunk ended. Last assistant output: " + snapshot.Text, NextSteps: "Inspect the saved workspace state and continue the next bounded chunk."}
			}
			if decodeErr != nil && err == nil && snapshot.ErrorCode == "" && chunk.Err() == nil {
				state = "blocked"
				reason = "invalid_report"
				report = Report{Status: "blocked", Summary: "The local client did not return valid report JSON. Its output is retained privately.", NextSteps: "Review the local checkpoint before retrying; no completed handoff was claimed."}
			}
			if report.Status == "blocked" && state == "ready" {
				state = "blocked"
				reason = "client_error"
			}
			local := savedTask{TaskID: claim.Claim.Task.ID, ContextHash: fingerprint, Manifest: &manifest, Report: &report, SnapshotText: snapshot.Text}
			if e := PrivateJSON(taskPath(c, local.TaskID), local); e != nil {
				return "blocked", "configuration", e
			}
			state, reason, e := s.finishClaim(ctx, instance, claim, &manifest, report, state, reason)
			if e == nil {
				local.Acknowledged = true
				_ = PrivateJSON(taskPath(c, local.TaskID), local)
			}
			return state, reason, e
		case <-timer.C:
			current, e := s.pulse(ctx, instance, claim.Worker, "working", "", false, claim.AttemptID, claim.Claim.Lease)
			if e != nil {
				running.Stop()
				return "interrupted", "lease_lost", e
			}
			claim.Worker = current
			if current.DesiredState == "stopped" || current.PolicyVersion != w.PolicyVersion {
				running.Stop()
				select {
				case <-running.Done():
				case <-time.After(5 * time.Second):
				}
				updateManifest(&manifest, running.Snapshot(), c.Workspace)
				if current.PolicyVersion != w.PolicyVersion {
					_ = PrivateJSON(taskPath(c, claim.Claim.Task.ID), savedTask{TaskID: claim.Claim.Task.ID, ContextHash: fingerprint, Manifest: &manifest, SnapshotText: running.Snapshot().Text})
					_, e = s.pulse(ctx, instance, current, "blocked", "permission_change", true, claim.AttemptID, claim.Claim.Lease)
					return "blocked", "permission_change", e
				}
				return s.finishClaim(ctx, instance, claim, &manifest, Report{Status: "checkpoint", Summary: "Operator stopped the local worker; partial work is preserved.", NextSteps: "Inspect the saved context and changes before continuing."}, "stopped", "operator_stop")
			}
			checkpointSeq++
			if checkpointSeq%3 == 0 {
				updateManifest(&manifest, running.Snapshot(), c.Workspace)
				manifest.Phase = "progress"
				_ = PrivateJSON(taskPath(c, claim.Claim.Task.ID), savedTask{TaskID: claim.Claim.Task.ID, ContextHash: fingerprint, Manifest: &manifest, SnapshotText: running.Snapshot().Text})
				if e = s.progress(ctx, claim, &manifest, "checkpoint", Report{Summary: "Bounded local chunk is still running. Latest assistant output: " + running.Snapshot().Text, NextSteps: "Resume from the saved client session and workspace if interrupted."}, fmt.Sprintf("progress-%d", checkpointSeq)); e != nil {
					running.Stop()
					return "interrupted", "lease_lost", e
				}
			}
		case <-ctx.Done():
			running.Stop()
			select {
			case <-running.Done():
			case <-time.After(5 * time.Second):
			}
			updateManifest(&manifest, running.Snapshot(), c.Workspace)
			cleanup, stop := context.WithTimeout(context.Background(), 12*time.Second)
			defer stop()
			return s.finishClaim(cleanup, instance, claim, &manifest, Report{Status: "checkpoint", Summary: "Connector shutdown interrupted the local chunk; workspace and saved session are retained.", NextSteps: "Restart the connector to continue after process/task leases are recovered."}, "stopped", "operator_stop")
		}
	}
}
func latestManifest(claim rp.Claim, saved *savedTask) *rp.Manifest {
	for index := len(claim.Entries) - 1; index >= 0; index-- {
		current := claim.Entries[index].Payload.Manifest
		if current == nil {
			continue
		}
		// Local unacknowledged output can be newer within the same attempt, but
		// must never displace a successor agent's persisted checkpoint.
		if saved != nil && saved.Manifest != nil && saved.Manifest.AttemptID == current.AttemptID {
			return saved.Manifest
		}
		return current
	}
	if saved != nil {
		return saved.Manifest
	}
	return nil
}

func updateManifest(manifest *rp.Manifest, s Snapshot, workspace string) {
	if rp.Reference.MatchString(s.SessionID) {
		manifest.SessionID = s.SessionID
	}
	manifest.TokensObserved = s.Tokens
	manifest.BaseRevision, manifest.ChangesHash, manifest.ChangedFiles = RepositoryManifest(workspace)
}
func (s *Supervisor) progress(ctx context.Context, claim *rp.RuntimeClaim, m *rp.Manifest, kind string, report Report, key string) error {
	input := rp.Progress{Summary: clip(report.Summary, 31000), NextSteps: clip(report.NextSteps, 15000), Tests: report.Tests, Artifacts: report.Artifacts, Lease: claim.Claim.Lease, Key: "runtime/" + claim.AttemptID + "/" + key, Manifest: m, UsageReported: false}
	// API keys and the scoped supervisor token are never available to the child.
	err := s.call(ctx, "POST", "/v1/alien/tasks/"+claim.Claim.Task.ID+"/"+kind, input, nil)
	if err != nil {
		var api *APIError
		if !errors.As(err, &api) {
			err = s.call(ctx, "POST", "/v1/alien/tasks/"+claim.Claim.Task.ID+"/"+kind, input, nil)
		}
	}
	return err
}
func (s *Supervisor) finishClaim(ctx context.Context, instance string, claim *rp.RuntimeClaim, m *rp.Manifest, report Report, state, reason string) (string, string, error) {
	kind := "checkpoint"
	m.Phase = "checkpoint"
	if state == "waiting_quota" {
		m.Phase = "quota"
	} else if state == "blocked" {
		m.Phase = "blocked"
	} else if state == "stopped" {
		m.Phase = "interrupted"
	}
	if report.Status == "completed" && state == "ready" {
		kind = "report"
		m.Phase = "completed"
	}
	if err := s.progress(ctx, claim, m, kind, report, "final"); err != nil {
		return state, reason, err
	}
	current, err := s.pulse(ctx, instance, claim.Worker, state, reason, true, claim.AttemptID, claim.Claim.Lease)
	claim.Worker = current
	s.log("Task " + claim.Claim.Task.Ref + ": " + m.Phase + "; handoffs remain subject to independent review.")
	return state, reason, err
}
func clip(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return strings.ToValidUTF8(value[:limit], "") + " [truncated; inspect local checkpoint]"
}
