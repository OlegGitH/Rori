package durable

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/agents"
	"github.com/OlegGitH/Rori/internal/model"
	"github.com/OlegGitH/Rori/internal/provider"
	"github.com/OlegGitH/Rori/internal/state"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
)

// scriptedSpecialists plays the executive, an exhausted primary engineering
// route, its fallback, and the checkpoint writer. Every request is recorded.
type scriptedSpecialists struct {
	mu        sync.Mutex
	deviceID  string
	requests  map[string][]model.Request
	reads     int
	exhausted bool
}

func (m *scriptedSpecialists) client(reference string) model.Client {
	return modelFunc(func(_ context.Context, request model.Request) (model.Response, error) {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.requests[reference] = append(m.requests[reference], request)
		items, err := model.Items(request.Input)
		if err != nil {
			return model.Response{}, err
		}
		outputs := 0
		for _, item := range items {
			if item.Type == "function_call_output" {
				outputs++
			}
		}
		respond := func(output ...json.RawMessage) (model.Response, error) {
			return model.Response{ID: state.ID(), Status: "completed", Output: output}, nil
		}
		switch {
		case reference == "anthropic::primary":
			m.exhausted = true
			return model.Response{}, provider.NewHTTPError("anthropic", http.StatusBadRequest, "", nil, []byte(`{"error":{"type":"invalid_request_error","message":"Your credit balance is too low"}}`))
		case request.Instructions == checkpointInstructions:
			return respond(model.AssistantText("Read five files on " + m.deviceID + "; all contain the module declaration."))
		case strings.Contains(request.Instructions, "You are Rori"):
			if len(items) == 1 {
				assignment, _ := json.Marshal(state.Assignment{Objective: "Inspect the workspace", Context: "Use the registered computer", SuccessCriteria: []string{"Cite observed files"}})
				return respond(model.FunctionCall("delegate", "delegate_engineering", string(assignment), nil))
			}
			return respond(model.AssistantText("Done."))
		case strings.Contains(request.Instructions, "Checkpoint") || hasCheckpoint(items):
			report, _ := json.Marshal(map[string]any{"summary": "Workspace inspected", "findings": []string{"module paro"}, "evidence": []string{"device read results"}, "uncertainties": []string{}, "follow_ups": []string{}})
			return respond(model.FunctionCall("report", agents.SubmitReport, string(report), nil))
		case outputs == 0:
			calls := []json.RawMessage{model.FunctionCall("devices", agents.ToolListDevices, `{}`, nil)}
			for i := 0; i < 5; i++ {
				arguments := fmt.Sprintf(`{"device_id":%q,"path":"file-%d.txt","max_bytes":0}`, m.deviceID, i)
				calls = append(calls, model.FunctionCall(fmt.Sprintf("read-%d", i), agents.ToolDeviceReadFile, arguments, nil))
			}
			m.reads += 5
			return respond(calls...)
		}
		return model.Response{}, fmt.Errorf("unexpected request for %s", reference)
	})
}

func hasCheckpoint(items []model.Item) bool {
	for _, item := range items {
		if strings.HasPrefix(item.Text, "Checkpoint of this job's progress") {
			return true
		}
	}
	return false
}

type modelFunc func(context.Context, model.Request) (model.Response, error)

func (f modelFunc) Respond(ctx context.Context, request model.Request) (model.Response, error) {
	return f(ctx, request)
}

func executeActivity[T any](t *testing.T, env *testsuite.TestActivityEnvironment, name string, input any) T {
	t.Helper()
	var out T
	value, err := env.ExecuteActivity(name, input)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if value != nil && value.HasValue() {
		if err = value.Get(&out); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestIntegrationResumableSpecialistLoop(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	if err := state.Migrate(ctx, databaseURL); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })

	public, _, _ := ed25519.GenerateKey(nil)
	raw, err := store.RegisterDevice(ctx, state.RegisterDeviceInput{Name: "specialist-box", Hostname: "box.local", Platform: "linux", Version: "test", Capabilities: []string{"workspace.read"}, PublicKey: base64.RawStdEncoding.EncodeToString(public)})
	if err != nil {
		t.Fatal(err)
	}
	var device struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &device)

	sessionRaw, err := store.CreateSession(ctx, "resumable specialists")
	if err != nil {
		t.Fatal(err)
	}
	var session struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(sessionRaw, &session)
	config := WithResumableSpecialists(ConfigWithPolicy("openai::integration", map[string]string{"engineering": "anthropic::primary", "critic": "openai::integration"}, "standard", 0, ""), map[string][]string{"engineering": {"openai::fallback"}})
	run, err := store.Submit(ctx, state.Submit{SessionID: session.ID, Message: "Inspect the workspace", Key: state.ID()}, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Finish(ctx, run.ID, "failed", "", "integration fixture closed") })
	var organizationID string
	if err = store.Pool.QueryRow(ctx, "SELECT organization_id FROM runs WHERE id=$1", run.ID).Scan(&organizationID); err != nil {
		t.Fatal(err)
	}
	scripted := &scriptedSpecialists{deviceID: device.ID, requests: map[string][]model.Request{}}
	activities := &Activities{Store: store, Model: func(_ context.Context, reference string) (model.Client, error) {
		return scripted.client(reference), nil
	}}
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestActivityEnvironment()
	env.RegisterActivity(activities)
	input := RunInput{OrganizationID: organizationID, RunID: run.ID}

	executeActivity[Limits](t, env, "PrepareRunV2", input)
	manager := executeActivity[ManagerResult](t, env, "ManagerV3", ManagerSpec{OrganizationID: organizationID, RunID: run.ID, Round: 0})
	if len(manager.Calls) != 1 || manager.Calls[0].Name != "delegate_engineering" {
		t.Fatalf("manager=%+v", manager)
	}
	start := executeActivity[JobStart](t, env, "StartSpecialistJob", JobSpec{OrganizationID: organizationID, RunID: run.ID, Round: 0, Index: 0, Role: "engineering"})
	if start.JobID == "" || start.ToolError != "" || start.MaxTurns != defaultSpecialistTurns {
		t.Fatalf("start=%+v", start)
	}

	// Turn 0: the primary route is out of credits; the fallback answers.
	turn := TurnSpec{OrganizationID: organizationID, RunID: run.ID, JobID: start.JobID, Turn: 0}
	first := executeActivity[TurnResult](t, env, "SpecialistTurn", turn)
	if first.Done || first.Calls != 6 || !scripted.exhausted || len(scripted.requests["openai::fallback"]) != 1 {
		t.Fatalf("turn 0=%+v exhausted=%v fallback=%d", first, scripted.exhausted, len(scripted.requests["openai::fallback"]))
	}
	// A redelivered turn reuses its checkpoint instead of calling a provider.
	if again := executeActivity[TurnResult](t, env, "SpecialistTurn", turn); again != first || len(scripted.requests["openai::fallback"]) != 1 {
		t.Fatalf("redelivered turn=%+v calls=%d", again, len(scripted.requests["openai::fallback"]))
	}

	for i := 0; i < first.Calls; i++ {
		call := CallSpec{OrganizationID: organizationID, RunID: run.ID, JobID: start.JobID, Step: first.Step, Index: i}
		status := executeActivity[CallResult](t, env, "SpecialistTool", call)
		if (i == 0) == status.Pending {
			t.Fatalf("call %d pending=%v", i, status.Pending)
		}
		if !status.Pending {
			continue
		}
		job, _ := store.SpecialistJob(state.WithOrganization(ctx, organizationID), start.JobID)
		if job.Status != "waiting" {
			t.Fatalf("job status while device works=%q", job.Status)
		}
		// The computer agent completes the device job.
		content := fmt.Sprintf(`{"path":"file-%d.txt","content":%q,"truncated":false}`, i, "module paro\n"+strings.Repeat("x", 30<<10))
		if _, err = store.Pool.Exec(ctx, "UPDATE device_jobs SET status='completed',output=$2,finished_at=now() WHERE idempotency_key=$1", deviceActionKey(run.ID, callStep(first.Step, i)), content); err != nil {
			t.Fatal(err)
		}
		executeActivity[struct{}](t, env, "AwaitSpecialistTool", call)
		// A redelivered call observes the saved output and creates nothing.
		if repeat := executeActivity[CallResult](t, env, "SpecialistTool", call); repeat.Pending {
			t.Fatal("completed call was submitted again")
		}
	}
	var deviceJobs int
	if err = store.Pool.QueryRow(ctx, "SELECT count(*) FROM device_jobs WHERE starts_with(idempotency_key,$1)", "jarvis/"+run.ID+"/").Scan(&deviceJobs); err != nil || deviceJobs != 5 {
		t.Fatalf("device jobs=%d err=%v", deviceJobs, err)
	}

	// Turn 1: five 24 KiB results exceed the transcript budget, so a context
	// checkpoint is saved and the turn continues from it.
	second := executeActivity[TurnResult](t, env, "SpecialistTurn", TurnSpec{OrganizationID: organizationID, RunID: run.ID, JobID: start.JobID, Turn: 1})
	if !second.Done {
		t.Fatalf("turn 1=%+v", second)
	}
	fallback := scripted.requests["openai::fallback"]
	if len(fallback) != 3 || fallback[1].Instructions != checkpointInstructions {
		t.Fatalf("fallback requests=%d", len(fallback))
	}
	finalInput, _ := model.Items(fallback[2].Input)
	if !hasCheckpoint(finalInput) || transcriptBytes(fallback[2].Input) > maxSpecialistTranscriptBytes {
		t.Fatalf("turn 1 did not continue from the checkpoint (%d bytes)", transcriptBytes(fallback[2].Input))
	}
	orgCtx := state.WithOrganization(ctx, organizationID)
	if job, _ := store.SpecialistJob(orgCtx, start.JobID); job.Status != "completed" {
		t.Fatalf("job status=%q", job.Status)
	}
	var observed int
	if err = store.Pool.QueryRow(ctx, "SELECT count(*) FROM evidence e JOIN results r ON r.id=e.result_id WHERE r.job_id=$1 AND e.kind='tool_observed'", start.JobID).Scan(&observed); err != nil || observed != 5 {
		t.Fatalf("tool_observed evidence=%d err=%v", observed, err)
	}
	// Every new step probes the primary route first, so a topped-up primary
	// is used again without operator action; an exhausted one fails fast.
	var failovers int
	if err = store.Pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE run_id=$1 AND type='model.failover'", run.ID).Scan(&failovers); err != nil || failovers != 3 || len(scripted.requests["anthropic::primary"]) != 3 {
		t.Fatalf("failover events=%d primary probes=%d err=%v", failovers, len(scripted.requests["anthropic::primary"]), err)
	}
	// Completion is idempotent across redelivery.
	if again := executeActivity[TurnResult](t, env, "SpecialistTurn", TurnSpec{OrganizationID: organizationID, RunID: run.ID, JobID: start.JobID, Turn: 1}); !again.Done || len(scripted.requests["openai::fallback"]) != 3 {
		t.Fatalf("redelivered final turn=%+v", again)
	}
}

// roleModel answers as the executive or as a specialist identified by its
// instructions. Engineering reads one device file before reporting.
func roleModel(deviceID string) model.Client {
	report, _ := json.Marshal(map[string]any{"summary": "Reported", "findings": []string{"ok"}, "evidence": []string{"observed"}, "uncertainties": []string{}, "follow_ups": []string{}})
	return modelFunc(func(_ context.Context, request model.Request) (model.Response, error) {
		items, err := model.Items(request.Input)
		if err != nil {
			return model.Response{}, err
		}
		outputs := 0
		for _, item := range items {
			if item.Type == "function_call_output" {
				outputs++
			}
		}
		respond := func(output ...json.RawMessage) (model.Response, error) {
			return model.Response{ID: state.ID(), Status: "completed", Output: output}, nil
		}
		switch {
		case strings.Contains(request.Instructions, "You are Rori"):
			if outputs == 0 {
				engineering, _ := json.Marshal(state.Assignment{Objective: "Read go.mod", Context: "Registered computer", SuccessCriteria: []string{"Quote the module"}})
				research, _ := json.Marshal(state.Assignment{Objective: "Summarize risks", Context: "None", SuccessCriteria: []string{"List risks"}})
				return respond(model.FunctionCall("eng", "delegate_engineering", string(engineering), nil), model.FunctionCall("res", "delegate_research", string(research), nil))
			}
			return respond(model.AssistantText("Both specialists reported."))
		case strings.Contains(request.Instructions, "Engineering Agent") && outputs == 0:
			return respond(model.FunctionCall("read", agents.ToolDeviceReadFile, fmt.Sprintf(`{"device_id":%q,"path":"go.mod","max_bytes":0}`, deviceID), nil))
		default:
			return respond(model.FunctionCall("report", agents.SubmitReport, string(report), nil))
		}
	})
}

func TestIntegrationWorkflowV3EndToEnd(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	if err := state.Migrate(ctx, databaseURL); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	public, _, _ := ed25519.GenerateKey(nil)
	raw, err := store.RegisterDevice(ctx, state.RegisterDeviceInput{Name: "e2e-box", Hostname: "e2e.local", Platform: "linux", Version: "test", Capabilities: []string{"workspace.read"}, PublicKey: base64.RawStdEncoding.EncodeToString(public)})
	if err != nil {
		t.Fatal(err)
	}
	var device struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &device)
	sessionRaw, _ := store.CreateSession(ctx, "v3 end to end")
	var session struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(sessionRaw, &session)
	config := WithResumableSpecialists(ConfigWithPolicy("openai::integration", nil, "standard", 0, ""), nil)
	run, err := store.Submit(ctx, state.Submit{SessionID: session.ID, Message: "Inspect and assess", Key: state.ID()}, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Finish(ctx, run.ID, "failed", "", "integration fixture closed") })
	var organizationID string
	_ = store.Pool.QueryRow(ctx, "SELECT organization_id FROM runs WHERE id=$1", run.ID).Scan(&organizationID)

	// The computer agent completes every device job the run requests.
	agentCtx, stopAgent := context.WithCancel(ctx)
	defer stopAgent()
	go func() {
		for agentCtx.Err() == nil {
			_, _ = store.Pool.Exec(agentCtx, `UPDATE device_jobs SET status='completed',output='{"path":"go.mod","content":"module paro"}',finished_at=now() WHERE status='queued' AND starts_with(idempotency_key,$1)`, "jarvis/"+run.ID+"/")
			time.Sleep(50 * time.Millisecond)
		}
	}()

	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.SetTestTimeout(2 * time.Minute)
	env.RegisterWorkflowWithOptions(JarvisRunV3, workflow.RegisterOptions{Name: WorkflowNameV3})
	env.RegisterActivity(&Activities{Store: store, Model: func(context.Context, string) (model.Client, error) { return roleModel(device.ID), nil }})
	env.ExecuteWorkflow(WorkflowNameV3, RunInput{OrganizationID: organizationID, RunID: run.ID})
	if err = env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	orgCtx := state.WithOrganization(ctx, organizationID)
	saved, err := store.Run(orgCtx, run.ID)
	if err != nil || saved.Status != "completed" || saved.Answer != "Both specialists reported." {
		t.Fatalf("run=%s answer=%q err=%v", saved.Status, saved.Answer, err)
	}
	var jobs, completed, observed int
	_ = store.Pool.QueryRow(ctx, "SELECT count(*),count(*) FILTER (WHERE status='completed') FROM jobs WHERE run_id=$1", run.ID).Scan(&jobs, &completed)
	_ = store.Pool.QueryRow(ctx, "SELECT count(*) FROM evidence e JOIN results r ON r.id=e.result_id JOIN jobs j ON j.id=r.job_id WHERE j.run_id=$1 AND e.kind='tool_observed'", run.ID).Scan(&observed)
	if jobs != 4 || completed != 4 || observed != 1 {
		t.Fatalf("jobs=%d completed=%d observed=%d", jobs, completed, observed)
	}
}
