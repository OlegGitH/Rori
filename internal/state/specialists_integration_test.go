package state

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/domain"
	"github.com/OlegGitH/Rori/internal/model"
)

func specialistRun(t *testing.T, s *Store, title string) Run {
	t.Helper()
	ctx := context.Background()
	raw, err := s.CreateSession(ctx, title)
	if err != nil {
		t.Fatal(err)
	}
	var session struct {
		ID string `json:"id"`
	}
	if err = json.Unmarshal(raw, &session); err != nil {
		t.Fatal(err)
	}
	config := integrationConfig()
	config.SpecialistTurns = 4
	config.SpecialistTools = map[string][]model.Tool{"engineering": {{Type: "function", Name: "device_read_file"}, {Type: "function", Name: "submit_report"}}}
	run, err := s.Submit(ctx, Submit{SessionID: session.ID, Message: title, Key: ID()}, config)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.StartRun(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	// Release the owner's active-run capacity for the remaining suites.
	t.Cleanup(func() { _ = s.Finish(ctx, run.ID, "failed", "", "integration fixture closed") })
	return run
}

func saveTurn(t *testing.T, s *Store, runID, step, jobID string, output ...json.RawMessage) {
	t.Helper()
	ctx := context.Background()
	if err := s.PrepareGeneration(ctx, runID, step, "engineering", jobID, model.Request{Instructions: "work"}); err != nil {
		t.Fatal(err)
	}
	token, err := s.BeginAttempt(ctx, runID, step)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SaveGeneration(ctx, runID, step, token, &model.Response{ID: step, Status: "completed", Output: output}, "", false); err != nil {
		t.Fatal(err)
	}
}

// A resumable job keeps every turn and tool result under its step; a device
// observation becomes tool_observed evidence when the job completes.
func TestIntegrationSpecialistTranscriptAndObservedEvidence(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	run := specialistRun(t, s, "specialist transcript")
	var workflowName string
	if err := s.Pool.QueryRow(ctx, "SELECT workflow_name FROM runs WHERE id=$1", run.ID).Scan(&workflowName); err != nil || workflowName != "JarvisRunV3" {
		t.Fatalf("workflow=%q err=%v", workflowName, err)
	}
	jobID, err := s.EnsureJob(ctx, run.ID, "tool/00/00/work", "engineering", "", Assignment{Objective: "inspect", SuccessCriteria: []string{"cite files"}})
	if err != nil {
		t.Fatal(err)
	}
	job, err := s.SpecialistJob(ctx, jobID)
	if err != nil || job.Step != "tool/00/00/work" || job.Role != "engineering" || job.ResumesJobID != nil {
		t.Fatalf("job=%+v err=%v", job, err)
	}
	var allowed []string
	if err = s.Pool.QueryRow(ctx, "SELECT allowed_tools FROM jobs WHERE id=$1", jobID).Scan(&allowed); err != nil || !slices.Equal(allowed, []string{"device_read_file", "submit_report"}) {
		t.Fatalf("allowed tools=%v err=%v", allowed, err)
	}
	saveTurn(t, s, run.ID, "tool/00/00/work/t00", jobID, model.FunctionCall("c1", "device_read_file", `{}`, nil))
	observation := `{"tool":"device_read_file","observation":true,"status":"completed","device_job_id":"dj","output":{"content":"module paro"}}`
	if err = s.SaveToolOutput(ctx, run.ID, "tool/00/00/work/t00/call00", "c1", observation); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveToolOutput(ctx, run.ID, "tool/00/00/workshop/t00/call00", "other", `{"observation":true}`); err != nil {
		t.Fatal(err)
	}
	transcript, err := s.JobTranscript(ctx, run.ID, job.Step)
	if err != nil || len(transcript.Generations) != 1 || len(transcript.ToolOutputs) != 1 || transcript.ToolOutputs["tool/00/00/work/t00/call00"] != observation {
		t.Fatalf("transcript=%+v err=%v", transcript, err)
	}

	if err = s.SetJobWaiting(ctx, run.ID, jobID, true, "approval"); err != nil {
		t.Fatal(err)
	}
	if job, _ = s.SpecialistJob(ctx, jobID); job.Status != "waiting" {
		t.Fatalf("status=%q", job.Status)
	}
	if err = s.SetJobWaiting(ctx, run.ID, jobID, false, "done"); err != nil {
		t.Fatal(err)
	}
	if err = s.CompleteJob(ctx, run.ID, jobID, domain.Report{Summary: "ok", Findings: []string{}, Evidence: []string{"go.mod declares module paro"}, Uncertainties: []string{}, FollowUps: []string{}}); err != nil {
		t.Fatal(err)
	}
	var observed int
	if err = s.Pool.QueryRow(ctx, "SELECT count(*) FROM evidence e JOIN results r ON r.id=e.result_id WHERE r.job_id=$1 AND e.kind='tool_observed'", jobID).Scan(&observed); err != nil || observed != 1 {
		t.Fatalf("tool_observed evidence=%d err=%v", observed, err)
	}
}

// Failover moves a pending step to the next route at most once per route;
// parking suspends it on the primary route; resume ends the wait.
func TestIntegrationGenerationFailoverParkAndResume(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	run := specialistRun(t, s, "failover")
	if err := s.PrepareGeneration(ctx, run.ID, "manager/00", "jarvis", "", model.Request{}); err != nil {
		t.Fatal(err)
	}
	token, err := s.BeginAttempt(ctx, run.ID, "manager/00")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SwitchGenerationRoute(ctx, run.ID, "manager/00", token, 0, 1, "quota"); err != nil {
		t.Fatal(err)
	}
	// A concurrent delivery that observed route 0 cannot switch again.
	if err = s.SwitchGenerationRoute(ctx, run.ID, "manager/00", "", 0, 1, "quota"); err != nil {
		t.Fatal(err)
	}
	g, err := s.Generation(ctx, run.ID, "manager/00")
	if err != nil || g.FallbackIndex != 1 || g.Attempts != 0 {
		t.Fatalf("generation=%+v err=%v", g, err)
	}
	var failovers int
	if err = s.Pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE run_id=$1 AND type='model.failover'", run.ID).Scan(&failovers); err != nil || failovers != 1 {
		t.Fatalf("failover events=%d err=%v", failovers, err)
	}
	var attemptStatus string
	if err = s.Pool.QueryRow(ctx, "SELECT status FROM job_attempts WHERE id=$1", token).Scan(&attemptStatus); err != nil || attemptStatus != "failed" {
		t.Fatalf("attempt status=%q err=%v", attemptStatus, err)
	}

	token, err = s.BeginAttempt(ctx, run.ID, "manager/00")
	if err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(15 * time.Minute)
	if err = s.ParkGeneration(ctx, run.ID, "manager/00", token, "provider_exhausted: credits", until); err != nil {
		t.Fatal(err)
	}
	g, _ = s.Generation(ctx, run.ID, "manager/00")
	parked, _ := s.Run(ctx, run.ID)
	if g.Status != "pending" || g.FallbackIndex != 0 || g.Attempts != 0 || g.NextAttemptAt == nil || !g.NextAttemptAt.After(time.Now()) || parked.Status != "waiting_provider" {
		t.Fatalf("parked generation=%+v run=%s", g, parked.Status)
	}
	if err = s.ResumeRun(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	g, _ = s.Generation(ctx, run.ID, "manager/00")
	if g.NextAttemptAt == nil || g.NextAttemptAt.After(time.Now()) {
		t.Fatalf("resume did not end the wait: %+v", g.NextAttemptAt)
	}
	// The resumed step gets a fresh attempt on its primary route.
	if _, err = s.BeginAttempt(ctx, run.ID, "manager/00"); err != nil {
		t.Fatal(err)
	}
	if resumed, _ := s.Run(ctx, run.ID); resumed.Status != "running" {
		t.Fatalf("run status after resume=%q", resumed.Status)
	}
}

// A failed job keeps its records and can be continued exactly once.
func TestIntegrationFailedJobContinuesOnce(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	run := specialistRun(t, s, "continuation")
	jobID, err := s.EnsureJob(ctx, run.ID, "tool/00/00/work", "engineering", "", Assignment{Objective: "build", Context: "repo", SuccessCriteria: []string{"tests pass"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.EnsureContinuationJob(ctx, run.ID, "tool/01/00/work", jobID, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("running job was resumable: %v", err)
	}
	if err = s.FailJob(ctx, run.ID, jobID, "generation attempt budget exhausted"); err != nil {
		t.Fatal(err)
	}
	if err = s.FailJob(ctx, run.ID, jobID, "again"); err != nil {
		t.Fatal(err)
	}
	failed, _ := s.SpecialistJob(ctx, jobID)
	if failed.Status != "failed" || failed.Error != "generation attempt budget exhausted" {
		t.Fatalf("failed job=%+v", failed)
	}
	continuation, role, err := s.EnsureContinuationJob(ctx, run.ID, "tool/01/00/work", failed.Ref, "focus on the failing test")
	if err != nil || role != "engineering" {
		t.Fatalf("continuation=%q role=%q err=%v", continuation, role, err)
	}
	again, _, err := s.EnsureContinuationJob(ctx, run.ID, "tool/01/00/work", jobID, "")
	if err != nil || again != continuation {
		t.Fatalf("redelivery created %q (want %q): %v", again, continuation, err)
	}
	if _, _, err = s.EnsureContinuationJob(ctx, run.ID, "tool/02/00/work", jobID, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("second continuation of one job: %v", err)
	}
	job, err := s.SpecialistJob(ctx, continuation)
	if err != nil || job.ResumesJobID == nil || *job.ResumesJobID != jobID {
		t.Fatalf("continuation job=%+v err=%v", job, err)
	}
	var contextText string
	if err = s.Pool.QueryRow(ctx, "SELECT context FROM jobs WHERE id=$1", continuation).Scan(&contextText); err != nil || contextText != "repo\n\nResume guidance from Rori: focus on the failing test" {
		t.Fatalf("context=%q err=%v", contextText, err)
	}
}

// Device reads become device jobs immediately; commands become approvals
// owned by the run's owner, and approval creates the job under the same key.
func TestIntegrationAgentDeviceActions(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	run := specialistRun(t, s, "agent device")
	public, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := s.RegisterDevice(ctx, RegisterDeviceInput{Name: "agent-box", Hostname: "agent.local", Platform: "linux", Version: "test",
		Capabilities: []string{"workspace.read", "command.run"}, PublicKey: base64.RawStdEncoding.EncodeToString(public)})
	if err != nil {
		t.Fatal(err)
	}
	var device struct {
		ID string `json:"id"`
	}
	if err = json.Unmarshal(raw, &device); err != nil {
		t.Fatal(err)
	}
	devices, err := s.AgentDevices(ctx)
	if err != nil || !slices.ContainsFunc(devices, func(d AgentDevice) bool { return d.ID == device.ID && slices.Contains(d.Capabilities, "command.run") }) {
		t.Fatalf("devices=%+v err=%v", devices, err)
	}

	readKey := "jarvis/" + run.ID + "/tool/00/00/work/t00/call00"
	read := DeviceJobInput{DeviceID: device.ID, Action: "workspace.read", Input: json.RawMessage(`{"path":"go.mod","max_bytes":100}`), TimeoutSeconds: 60}
	first, err := s.RequestAgentDeviceAction(ctx, run.ID, "JOB-1", readKey, read, "", false)
	if err != nil || first.DeviceJob == nil || first.DeviceJob.Status != "queued" || first.ApprovalID != "" {
		t.Fatalf("read action=%+v err=%v", first, err)
	}
	second, err := s.RequestAgentDeviceAction(ctx, run.ID, "JOB-1", readKey, read, "", false)
	if err != nil || second.DeviceJob.ID != first.DeviceJob.ID {
		t.Fatalf("redelivered read created %+v: %v", second, err)
	}

	commandKey := "jarvis/" + run.ID + "/tool/00/00/work/t00/call01"
	command := DeviceJobInput{DeviceID: device.ID, Action: "command.run", Input: json.RawMessage(`{"argv":["go","test","./..."],"cwd":"."}`), TimeoutSeconds: 300}
	pending, err := s.RequestAgentDeviceAction(ctx, run.ID, "JOB-1", commandKey, command, "verify the change", false)
	if err != nil || pending.ApprovalStatus != "pending" || pending.DeviceJob != nil {
		t.Fatalf("command action=%+v err=%v", pending, err)
	}
	approval, err := s.Approval(ctx, pending.ApprovalID)
	if err != nil || approval.RequestedBy != "owner" || approval.Justification != "Requested by specialist JOB-1: verify the change" {
		t.Fatalf("approval=%+v err=%v", approval, err)
	}
	var linked int
	if err = s.Pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE run_id=$1 AND type='approval.requested' AND record_id=$2", run.ID, approval.ID).Scan(&linked); err != nil || linked != 1 {
		t.Fatalf("approval event linked to run=%d err=%v", linked, err)
	}
	if _, err = s.DecideApproval(ctx, approval.ID, "approve"); err != nil {
		t.Fatal(err)
	}
	approved, err := s.AgentDeviceAction(ctx, commandKey)
	if err != nil || approved.ApprovalStatus != "approved" || approved.DeviceJob == nil || approved.DeviceJob.Action != "command.run" {
		t.Fatalf("approved action=%+v err=%v", approved, err)
	}
	if _, err = s.AgentDeviceAction(ctx, "jarvis/unknown"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown key: %v", err)
	}

	// An undecided approval is withdrawn on expiry, so a late approval
	// cannot run a command whose result no job will read.
	expiringKey := "jarvis/" + run.ID + "/tool/00/00/work/t01/call00"
	expiring, err := s.RequestAgentDeviceAction(ctx, run.ID, "JOB-1", expiringKey, command, "verify again", false)
	if err != nil {
		t.Fatal(err)
	}
	if withdrawn, err := s.ExpireAgentApproval(ctx, run.ID, expiringKey); err != nil || !withdrawn {
		t.Fatalf("expire withdrawn=%v err=%v", withdrawn, err)
	}
	if withdrawn, err := s.ExpireAgentApproval(ctx, run.ID, expiringKey); err != nil || withdrawn {
		t.Fatalf("second expire withdrawn=%v err=%v", withdrawn, err)
	}
	if _, err = s.DecideApproval(ctx, expiring.ApprovalID, "approve"); !errors.Is(err, ErrConflict) {
		t.Fatalf("late approval of an expired proposal: %v", err)
	}

	// Ending the run withdraws its remaining proposals.
	openKey := "jarvis/" + run.ID + "/tool/00/00/work/t02/call00"
	open, err := s.RequestAgentDeviceAction(ctx, run.ID, "JOB-1", openKey, command, "final check", false)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Finish(ctx, run.ID, "failed", "", "stopped"); err != nil {
		t.Fatal(err)
	}
	if final, err := s.Approval(ctx, open.ApprovalID); err != nil || final.Status != "denied" {
		t.Fatalf("approval after run end=%+v err=%v", final, err)
	}
	if final, _ := s.Approval(ctx, approval.ID); final.Status != "approved" {
		t.Fatalf("decided approval changed at run end: %s", final.Status)
	}
}
