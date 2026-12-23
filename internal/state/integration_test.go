package state

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/domain"
	"github.com/OlegGitH/Rori/internal/model"
)

func TestIntegrationApprovalDecisionRaceHasOneDurableOutcome(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	public, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := s.RegisterDevice(ctx, RegisterDeviceInput{
		Name: "approval-race", Hostname: "race.local", Platform: "linux", Version: "test",
		Capabilities: []string{"command.run"}, PublicKey: base64.RawStdEncoding.EncodeToString(public),
	})
	if err != nil {
		t.Fatal(err)
	}
	var registered struct {
		ID string `json:"id"`
	}
	if err = json.Unmarshal(raw, &registered); err != nil {
		t.Fatal(err)
	}
	approval, err := s.RequestDeviceJobApproval(ctx, DeviceJobInput{
		DeviceID: registered.ID, Action: "command.run", Input: json.RawMessage(`{"argv":["git","status"]}`),
		TimeoutSeconds: 30, Key: ID(),
	})
	if err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	results := make(chan struct {
		action string
		err    error
	}, 2)
	for _, action := range []string{"approve", "deny"} {
		go func(action string) {
			<-start
			_, decisionErr := s.DecideApproval(ctx, approval.ID, action)
			results <- struct {
				action string
				err    error
			}{action, decisionErr}
		}(action)
	}
	close(start)
	winner, successes, conflicts := "", 0, 0
	for range 2 {
		result := <-results
		if result.err == nil {
			winner, successes = result.action, successes+1
		} else if errors.Is(result.err, ErrConflict) {
			conflicts++
		} else {
			t.Fatalf("%s decision: %v", result.action, result.err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("successes=%d conflicts=%d", successes, conflicts)
	}
	final, err := s.Approval(ctx, approval.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := "denied"
	if winner == "approve" {
		want = "approved"
	}
	if final.Status != want {
		t.Fatalf("approval status=%q want %q", final.Status, want)
	}
	var jobCount int
	if err = s.Pool.QueryRow(ctx, "SELECT count(*) FROM approvals WHERE id=$1 AND device_job_id IS NOT NULL", approval.ID).Scan(&jobCount); err != nil {
		t.Fatal(err)
	}
	wantJobs := 0
	if winner == "approve" {
		wantJobs = 1
	}
	if jobCount != wantJobs {
		t.Fatalf("device jobs=%d want %d", jobCount, wantJobs)
	}
}

func TestIntegrationCancellationAndFinalizationRaceIsTerminalAndIdempotent(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	sessionRaw, err := s.CreateSession(ctx, "cancel-finalize-race")
	if err != nil {
		t.Fatal(err)
	}
	var session struct {
		ID string `json:"id"`
	}
	if err = json.Unmarshal(sessionRaw, &session); err != nil {
		t.Fatal(err)
	}
	run, err := s.Submit(ctx, Submit{SessionID: session.ID, Message: "race", Key: ID()}, integrationConfig())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.StartRun(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	errs := make(chan error, 2)
	go func() { <-start; errs <- s.Cancel(ctx, run.ID) }()
	go func() { <-start; errs <- s.Finish(ctx, run.ID, "completed", "durable answer", "") }()
	close(start)
	for range 2 {
		if err = <-errs; err != nil {
			t.Fatal(err)
		}
	}
	// Redelivered finalization must preserve whichever terminal outcome won.
	if err = s.Finish(ctx, run.ID, "completed", "durable answer", ""); err != nil {
		t.Fatal(err)
	}
	final, err := s.Run(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if final.Status != "completed" && final.Status != "canceled" {
		t.Fatalf("run status=%q", final.Status)
	}
	if final.Status == "canceled" && final.Answer != "" {
		t.Fatalf("canceled run retained answer %q", final.Answer)
	}
	var terminalEvents int
	if err = s.Pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE run_id=$1 AND type IN ('run.completed','run.canceled')", run.ID).Scan(&terminalEvents); err != nil {
		t.Fatal(err)
	}
	if terminalEvents != 1 {
		t.Fatalf("terminal events=%d", terminalEvents)
	}
}

func integrationStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	if err := Migrate(ctx, url); err != nil {
		t.Fatal(err)
	}
	store, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}
func integrationConfig() Config {
	return Config{Model: "test", PromptVersion: "test", Executive: "test", Specialists: map[string]string{}, Tools: []model.Tool{}, ManagerRounds: 8, MaxJobs: 12, MaxTools: 16, MaxAttempts: 3}
}
func TestIntegrationSubmissionIdempotencyAndConcurrency(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	sessionRaw, err := s.CreateSession(ctx, "test")
	if err != nil {
		t.Fatal(err)
	}
	var session struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(sessionRaw, &session)
	in := Submit{SessionID: session.ID, Message: "hello", Key: ID()}
	first, err := s.Submit(ctx, in, integrationConfig())
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Submit(ctx, in, integrationConfig())
	if err != nil || second.ID != first.ID {
		t.Fatalf("retry %+v %v", second, err)
	}
	in.Message = "different"
	if _, err = s.Submit(ctx, in, integrationConfig()); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected key conflict: %v", err)
	}
	in.Key = ID()
	if _, err = s.Submit(ctx, in, integrationConfig()); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected active-run conflict: %v", err)
	}
}
func TestIntegrationDecisionAuthorityAndImmutability(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	proposal, err := s.Propose(ctx, "", "", "user", DecisionInput{Title: "Store", Recommendation: "PostgreSQL", Rationale: "Transactional source of truth"})
	if err != nil {
		t.Fatal(err)
	}
	var d struct{ ID, Status string }
	_ = json.Unmarshal(proposal, &d)
	if d.Status != "proposed" {
		t.Fatal(d.Status)
	}
	accepted, err := s.Decide(ctx, d.ID, "accept")
	if err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(accepted, &d)
	if d.Status != "accepted" {
		t.Fatal(d.Status)
	}
	if _, err = s.Pool.Exec(ctx, "UPDATE decisions SET recommendation='changed' WHERE id=$1", d.ID); err == nil {
		t.Fatal("accepted decision was mutable")
	}
	if _, err = s.Decide(ctx, d.ID, "reject"); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected terminal decision conflict: %v", err)
	}
}

func TestIntegrationEpistemicEvidenceLineage(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	sessionRaw, err := s.CreateSession(ctx, "epistemic lineage")
	if err != nil {
		t.Fatal(err)
	}
	var session struct {
		ID string `json:"id"`
	}
	if err = json.Unmarshal(sessionRaw, &session); err != nil {
		t.Fatal(err)
	}
	run, err := s.Submit(ctx, Submit{SessionID: session.ID, Message: "Assess a supplied deployment observation", Key: ID()}, integrationConfig())
	if err != nil {
		t.Fatal(err)
	}
	jobID, err := s.EnsureJob(ctx, run.ID, "specialist/01", "research", "", Assignment{
		Objective:       "Evaluate the deployment claim",
		Context:         "Operator supplied: canary error rate was 0.2% at 10:00 UTC.",
		SuccessCriteria: []string{"Separate supplied observations from model claims"},
	})
	if err != nil {
		t.Fatal(err)
	}
	report := domain.Report{
		Summary:       "The canary appears healthy, but the comparison is not independently verified.",
		Findings:      []string{"Observed canary error rate is low."},
		Evidence:      []string{"Typical production error rates are below one percent.", "A low canary error rate can support rollout."},
		Uncertainties: []string{"No baseline deployment measurement was supplied."},
		FollowUps:     []string{"Retrieve the baseline error rate."},
	}
	if err = s.CompleteJob(ctx, run.ID, jobID, report); err != nil {
		t.Fatal(err)
	}
	// Activity retries must reuse the committed result and evidence records.
	if err = s.CompleteJob(ctx, run.ID, jobID, report); err != nil {
		t.Fatal(err)
	}

	var resultID string
	if err = s.Pool.QueryRow(ctx, "SELECT id FROM results WHERE job_id=$1", jobID).Scan(&resultID); err != nil {
		t.Fatal(err)
	}
	var jobRef string
	if err = s.Pool.QueryRow(ctx, "SELECT ref FROM jobs WHERE id=$1", jobID).Scan(&jobRef); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Pool.Query(ctx, "SELECT id,kind,content FROM evidence WHERE result_id=$1 ORDER BY kind,content", resultID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type evidenceRecord struct{ id, kind, content string }
	records := []evidenceRecord{}
	for rows.Next() {
		var record evidenceRecord
		if err = rows.Scan(&record.id, &record.kind, &record.content); err != nil {
			t.Fatal(err)
		}
		records = append(records, record)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(records) != 3 {
		t.Fatalf("evidence count = %d, want 3: %#v", len(records), records)
	}
	kinds := map[string]int{}
	evidenceIDs := make([]string, 0, len(records))
	for _, record := range records {
		kinds[record.kind]++
		evidenceIDs = append(evidenceIDs, record.id)
	}
	if kinds["supplied"] != 1 || kinds["unverified_model_knowledge"] != 2 {
		t.Fatalf("evidence classifications = %#v", kinds)
	}

	proposal, err := s.Propose(ctx, run.ID, "epistemic/decision/"+run.ID, "worker", DecisionInput{
		Title:          "Canary rollout",
		Recommendation: "Hold the rollout until the baseline is retrieved.",
		Rationale:      "The supplied observation is favorable, but the comparative claim is unverified.",
		EvidenceIDs:    []string{jobRef},
		ResultIDs:      []string{jobRef},
	})
	if err != nil {
		t.Fatal(err)
	}
	var decision struct {
		ID          string   `json:"id"`
		Status      string   `json:"status"`
		EvidenceIDs []string `json:"evidence_ids"`
		ResultIDs   []string `json:"result_ids"`
	}
	if err = json.Unmarshal(proposal, &decision); err != nil {
		t.Fatal(err)
	}
	if decision.Status != "proposed" || len(decision.EvidenceIDs) != 3 || len(decision.ResultIDs) != 1 || decision.ResultIDs[0] != resultID {
		t.Fatalf("decision lineage = %#v", decision)
	}
	accepted, err := s.Decide(ctx, decision.ID, "accept")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(accepted, &decision); err != nil || decision.Status != "accepted" {
		t.Fatalf("accepted decision = %s, err = %v", accepted, err)
	}
}

func TestIntegrationCheckpointedExecutionLifecycle(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	sessionRaw, err := s.CreateSession(ctx, "checkpoint lifecycle")
	if err != nil {
		t.Fatal(err)
	}
	var session struct {
		ID string `json:"id"`
	}
	if err = json.Unmarshal(sessionRaw, &session); err != nil {
		t.Fatal(err)
	}
	run, err := s.Submit(ctx, Submit{SessionID: session.ID, Message: "Complete durable work", Key: ID()}, integrationConfig())
	if err != nil {
		t.Fatal(err)
	}
	commands, err := s.Pending(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var startCommand *Command
	for i := range commands {
		if commands[i].RunID == run.ID && commands[i].Command == "start" {
			startCommand = &commands[i]
			break
		}
	}
	if startCommand == nil {
		t.Fatal("start command was not committed with the run")
	}
	if err = s.Delivered(ctx, startCommand.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.StartRun(ctx, run.ID); err != nil {
		t.Fatal(err)
	}

	request := model.Request{Instructions: "Manage the run", Input: run.InitialInput}
	if err = s.PrepareGeneration(ctx, run.ID, "manager/00", "manager", "", request); err != nil {
		t.Fatal(err)
	}
	// Re-delivery is idempotent and preserves the original request.
	if err = s.PrepareGeneration(ctx, run.ID, "manager/00", "manager", "", request); err != nil {
		t.Fatal(err)
	}
	token, err := s.BeginAttempt(ctx, run.ID, "manager/00")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.BeginAttempt(ctx, run.ID, "manager/00"); !errors.Is(err, ErrBusy) {
		t.Fatalf("overlapping activity delivery = %v", err)
	}
	response := &model.Response{ID: "response-1", Status: "completed", Output: []json.RawMessage{json.RawMessage(`{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Delegate and finalize."}]}`)}, Usage: model.Usage{InputTokens: 11, OutputTokens: 7}}
	if err = s.SaveGeneration(ctx, run.ID, "manager/00", token, response, "", false); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveGeneration(ctx, run.ID, "manager/00", token, response, "", false); err != nil {
		t.Fatal(err)
	}
	generation, err := s.Generation(ctx, run.ID, "manager/00")
	if err != nil || generation.Status != "completed" || generation.Attempts != 1 || generation.Response == nil || generation.Response.ID != response.ID {
		t.Fatalf("generation = %#v, %v", generation, err)
	}
	if _, err = s.BeginAttempt(ctx, run.ID, "manager/00"); !errors.Is(err, ErrBusy) {
		t.Fatalf("completed generation retry = %v", err)
	}
	managerInput, err := s.ManagerInput(ctx, run, 1)
	if err != nil || len(managerInput) != len(run.InitialInput)+len(response.Output) {
		t.Fatalf("manager input length = %d, err = %v", len(managerInput), err)
	}

	if err = s.SaveToolOutput(ctx, run.ID, "manager/00/tool/00", "call-1", `{"delegated":true}`); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveToolOutput(ctx, run.ID, "manager/00/tool/00", "call-1", `{"delegated":false}`); err != nil {
		t.Fatal(err)
	}
	toolOutput, err := s.ToolOutput(ctx, run.ID, "manager/00/tool/00")
	if err != nil || toolOutput != `{"delegated":true}` {
		t.Fatalf("tool output = %q, %v", toolOutput, err)
	}

	jobID, err := s.EnsureJob(ctx, run.ID, "specialist/01", "engineering", "", Assignment{
		Objective: "Implement the checkpoint", Context: "supplied context", SuccessCriteria: []string{"Return a validated report"},
	})
	if err != nil {
		t.Fatal(err)
	}
	jobRequest := model.Request{Instructions: "Execute", Input: []json.RawMessage{model.Message("user", "work")}}
	if err = s.PrepareGeneration(ctx, run.ID, "specialist/01/model", "engineering", jobID, jobRequest); err != nil {
		t.Fatal(err)
	}
	jobToken, err := s.BeginAttempt(ctx, run.ID, "specialist/01/model")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SaveGeneration(ctx, run.ID, "specialist/01/model", jobToken, response, "", false); err != nil {
		t.Fatal(err)
	}
	if err = s.CompleteJob(ctx, run.ID, jobID, domain.Report{
		Summary: "Checkpoint implemented", Findings: []string{"The state is durable"}, Evidence: []string{"Model-authored claim"}, Uncertainties: []string{}, FollowUps: []string{},
	}); err != nil {
		t.Fatal(err)
	}
	// Activity redelivery must not duplicate the durable result package.
	if err = s.CompleteJob(ctx, run.ID, jobID, domain.Report{
		Summary: "Checkpoint implemented", Findings: []string{"The state is durable"}, Evidence: []string{"Model-authored claim"}, Uncertainties: []string{}, FollowUps: []string{},
	}); err != nil {
		t.Fatal(err)
	}
	result, err := s.JobResult(ctx, jobID)
	if err != nil || !strings.Contains(string(result), "Checkpoint implemented") {
		t.Fatalf("job result = %s, %v", result, err)
	}
	var resultCount, evidenceCount, artifactCount, completedEventCount int
	if err = s.Pool.QueryRow(ctx, "SELECT count(*) FROM results WHERE job_id=$1", jobID).Scan(&resultCount); err != nil {
		t.Fatal(err)
	}
	if err = s.Pool.QueryRow(ctx, "SELECT count(*) FROM evidence e JOIN results r ON r.id=e.result_id WHERE r.job_id=$1", jobID).Scan(&evidenceCount); err != nil {
		t.Fatal(err)
	}
	if err = s.Pool.QueryRow(ctx, "SELECT count(*) FROM artifacts WHERE job_id=$1", jobID).Scan(&artifactCount); err != nil {
		t.Fatal(err)
	}
	if err = s.Pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE run_id=$1 AND type='job.completed' AND record_id=$2", run.ID, jobID).Scan(&completedEventCount); err != nil {
		t.Fatal(err)
	}
	if resultCount != 1 || evidenceCount != 2 || artifactCount != 1 || completedEventCount != 1 {
		t.Fatalf("redelivery duplicated records: results=%d evidence=%d artifacts=%d events=%d", resultCount, evidenceCount, artifactCount, completedEventCount)
	}

	retryStep := "specialist/retry/model"
	if err = s.PrepareGeneration(ctx, run.ID, retryStep, "research", "", jobRequest); err != nil {
		t.Fatal(err)
	}
	for attempt := 1; attempt <= 3; attempt++ {
		retryToken, beginErr := s.BeginAttempt(ctx, run.ID, retryStep)
		if beginErr != nil {
			t.Fatalf("begin attempt %d: %v", attempt, beginErr)
		}
		if err = s.SaveGenerationRetry(ctx, run.ID, retryStep, retryToken, "provider throttled", time.Now().UTC().Add(time.Second)); err != nil {
			t.Fatalf("save retry %d: %v", attempt, err)
		}
	}
	if _, err = s.BeginAttempt(ctx, run.ID, retryStep); !errors.Is(err, ErrAttempts) {
		t.Fatalf("fourth provider attempt = %v", err)
	}
	var attemptCount, startedEventCount int
	if err = s.Pool.QueryRow(ctx, "SELECT count(*) FROM job_attempts WHERE run_id=$1 AND step=$2", run.ID, retryStep).Scan(&attemptCount); err != nil {
		t.Fatal(err)
	}
	if err = s.Pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE run_id=$1 AND type='model.started' AND record_id=$2", run.ID, retryStep).Scan(&startedEventCount); err != nil {
		t.Fatal(err)
	}
	if attemptCount != 3 || startedEventCount != 3 {
		t.Fatalf("attempt fence: rows=%d events=%d", attemptCount, startedEventCount)
	}

	if err = s.Finish(ctx, run.ID, "completed", "Durable answer", ""); err != nil {
		t.Fatal(err)
	}
	if err = s.Finish(ctx, run.ID, "completed", "Different answer", ""); err != nil {
		t.Fatal(err)
	}
	finished, err := s.Run(ctx, run.ID)
	if err != nil || finished.Status != "completed" || finished.Answer != "Durable answer" {
		t.Fatalf("finished run = %#v, %v", finished, err)
	}
	messages, err := s.Messages(ctx, session.ID, 100, 0)
	if err != nil || len(messages) != 2 {
		t.Fatalf("messages = %d, %v", len(messages), err)
	}
	events, err := s.Events(ctx, run.ID, 0)
	if err != nil || len(events) < 8 {
		t.Fatalf("events = %d, %v", len(events), err)
	}
	after, err := s.Events(ctx, run.ID, *events[len(events)-2].Seq)
	if err != nil || len(after) != 1 || *after[0].Seq != *events[len(events)-1].Seq {
		t.Fatalf("event cursor = %#v, %v", after, err)
	}
	activeRuns, err := s.ActiveRuns(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, activeRun := range activeRuns {
		if activeRun.ID == run.ID {
			t.Fatal("completed run remained active")
		}
	}

	cancelSessionRaw, err := s.CreateSession(ctx, "cancellation lifecycle")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(cancelSessionRaw, &session); err != nil {
		t.Fatal(err)
	}
	canceled, err := s.Submit(ctx, Submit{SessionID: session.ID, Message: "Cancel this run", Key: ID()}, integrationConfig())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Cancel(ctx, canceled.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.Cancel(ctx, canceled.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.Finish(ctx, canceled.ID, "completed", "must be discarded", "user canceled"); err != nil {
		t.Fatal(err)
	}
	canceled, err = s.Run(ctx, canceled.ID)
	if err != nil || canceled.Status != "canceled" || canceled.Answer != "" {
		t.Fatalf("canceled run = %#v, %v", canceled, err)
	}
}

func TestIntegrationProjectObjectiveCRUDAndFilters(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	title := "Coverage Project " + ID()
	description := "Tracks durable coverage work"
	activeStatus := "active"
	projectType := "software_delivery"
	developmentStatus, deploymentStatus, version := "testing", "online", "1.4.2"
	applicationURL := "https://app.example.test"
	projectRaw, err := s.CreateProject(ctx, ProjectInput{Title: &title, Description: &description, Status: &activeStatus, ProjectType: &projectType, DevelopmentStatus: &developmentStatus, DeploymentStatus: &deploymentStatus, Version: &version, ApplicationURL: &applicationURL})
	if err != nil {
		t.Fatal(err)
	}
	var project struct {
		ID                string `json:"id"`
		Ref               string `json:"ref"`
		ProjectType       string `json:"project_type"`
		DevelopmentStatus string `json:"development_status"`
		DeploymentStatus  string `json:"deployment_status"`
		Version           string `json:"version"`
		ApplicationURL    string `json:"application_url"`
	}
	if err = json.Unmarshal(projectRaw, &project); err != nil {
		t.Fatal(err)
	}
	if project.ProjectType != projectType {
		t.Fatalf("project type = %q, want %q", project.ProjectType, projectType)
	}
	if project.DevelopmentStatus != developmentStatus || project.DeploymentStatus != deploymentStatus || project.Version != version || project.ApplicationURL != applicationURL {
		t.Fatalf("project operations metadata = %#v", project)
	}
	objectiveTitle := "Verify checkpoints"
	objectiveRaw, err := s.CreateObjective(ctx, ObjectiveInput{Title: &objectiveTitle, ProjectID: project.Ref})
	if err != nil {
		t.Fatal(err)
	}
	var objective struct {
		ID        string `json:"id"`
		ProjectID string `json:"project_id"`
	}
	if err = json.Unmarshal(objectiveRaw, &objective); err != nil || objective.ProjectID != project.ID {
		t.Fatalf("objective = %#v, %v", objective, err)
	}
	completed := "completed"
	if _, err = s.UpdateObjective(ctx, objective.ID, ObjectiveInput{Status: &completed}); err != nil {
		t.Fatal(err)
	}
	projects, err := s.List(ctx, "projects", Filter{Query: "coverage project", Status: "active", Limit: 10})
	if err != nil || len(projects) == 0 {
		t.Fatalf("project search = %d, %v", len(projects), err)
	}
	objectives, err := s.List(ctx, "objectives", Filter{ProjectID: project.Ref, Status: "completed", Query: "checkpoints", Limit: 10})
	if err != nil || len(objectives) != 1 {
		t.Fatalf("objective filters = %d, %v", len(objectives), err)
	}
	if _, err = s.Get(ctx, "objectives", objective.ID); err != nil {
		t.Fatal(err)
	}
}
func TestIntegrationEventsAreAppendOnly(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	if _, err := s.CreateSession(ctx, "audit"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, "DELETE FROM events"); err == nil {
		t.Fatal("event deletion succeeded")
	}
}
