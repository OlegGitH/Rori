package durable

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OlegGitH/Rori/internal/device"
	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/activity"
	sdklog "go.temporal.io/sdk/log"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

func TestWorkflowProgressTransitions(t *testing.T) {
	limits := Limits{ManagerRounds: 3, MaxJobs: 2, MaxTools: 2}
	progress := newWorkflowProgress()
	if progress.finalManagerRound(0, limits) || !progress.finalManagerRound(2, limits) {
		t.Fatal("manager round boundary is incorrect")
	}
	input := RunInput{OrganizationID: "org", RunID: "run"}
	plan, err := progress.planCall(input, 0, CallRef{ID: "call-1", Name: "delegate_research", Index: 1}, limits)
	if err != nil || plan.role != "research" || !plan.review || !plan.jobAllowed || plan.tool.OrganizationID != "org" {
		t.Fatalf("research plan=%+v err=%v", plan, err)
	}
	progress.recordJob("job")
	progress.recordJob("review")
	progress.recordJob("")
	if progress.jobs != 2 || !progress.finalManagerRound(1, limits) {
		t.Fatalf("jobs=%d final=%v", progress.jobs, progress.finalManagerRound(1, limits))
	}
	if _, err = progress.planCall(input, 0, CallRef{ID: "call-1", Name: "delegate_research"}, limits); err == nil {
		t.Fatal("duplicate call was accepted")
	}
}

func TestWorkflowProgressEnforcesJobAndToolBudgets(t *testing.T) {
	input := RunInput{RunID: "run"}
	for _, test := range []struct {
		name, call, role string
		review           bool
	}{
		{"engineering", "delegate_engineering", "engineering", true},
		{"critic", "review_work", "critic", false},
		{"memory tool", "search_jobs", "", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			progress := newWorkflowProgress()
			plan, err := progress.planCall(input, 0, CallRef{ID: "call", Name: test.call}, Limits{MaxJobs: 2, MaxTools: 1})
			if err != nil || plan.role != test.role || plan.review != test.review || !plan.jobAllowed {
				t.Fatalf("plan=%+v err=%v", plan, err)
			}
			if _, err = progress.planCall(input, 0, CallRef{ID: "next", Name: "search_jobs"}, Limits{MaxJobs: 2, MaxTools: 1}); err == nil {
				t.Fatal("tool budget was not enforced")
			}
		})
	}
	progress := newWorkflowProgress()
	progress.jobs = 1
	plan, err := progress.planCall(input, 0, CallRef{ID: "call", Name: "delegate_engineering"}, Limits{MaxJobs: 2, MaxTools: 3})
	if err != nil || plan.jobAllowed || plan.tool.Error == "" {
		t.Fatalf("job budget plan=%+v err=%v", plan, err)
	}
}

func TestWorkflowOutcomeTransitions(t *testing.T) {
	for _, test := range []struct {
		name       string
		err        error
		finalRound int
		canceled   bool
		status     string
	}{
		{"completed", nil, 1, false, "completed"},
		{"round budget", nil, -1, false, "failed"},
		{"failed", errors.New("bad report"), -1, false, "failed"},
		{"context canceled", errors.New("activity failed"), -1, true, "canceled"},
		{"temporal canceled", temporal.NewCanceledError("stop"), -1, false, "canceled"},
	} {
		t.Run(test.name, func(t *testing.T) {
			status, reason := workflowOutcome(test.err, test.finalRound, test.canceled)
			if status != test.status || (status != "completed" && reason == "") {
				t.Fatalf("status=%q reason=%q", status, reason)
			}
		})
	}
}

func TestJarvisWorkflowReplayFixtures(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, test := range []struct {
		name, workflowName, fixture string
		implementation              any
	}{
		{"v1", WorkflowName, "jarvis_run_v1.json", JarvisRunV1},
		{"v2", WorkflowNameV2, "jarvis_run_v2.json", JarvisRunV2},
	} {
		t.Run(test.name, func(t *testing.T) {
			replayer := worker.NewWorkflowReplayer()
			replayer.RegisterWorkflowWithOptions(test.implementation, workflow.RegisterOptions{Name: test.workflowName})
			if err := replayer.ReplayWorkflowHistoryFromJSONFile(sdklog.NewStructuredLogger(logger), filepath.Join("testdata", test.fixture)); err != nil {
				t.Fatalf("replay %s: %v", test.workflowName, err)
			}
		})
	}
}

func TestManagerEffortReservesLateRoundSynthesisTime(t *testing.T) {
	if got := managerEffort("max", 0); got != "max" {
		t.Fatalf("round 0 effort = %q", got)
	}
	if got := managerEffort("max", 1); got != "medium" {
		t.Fatalf("round 1 effort = %q", got)
	}
	if got := managerEffort("high", 7); got != "high" {
		t.Fatalf("non-max effort changed to %q", got)
	}
}

func TestWorkflowDelegationAndReview(t *testing.T) {
	for _, role := range []string{"research", "engineering", "critic"} {
		t.Run(role, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			env := suite.NewTestWorkflowEnvironment()
			env.RegisterActivity(&Activities{})
			tool := "delegate_" + role
			if role == "critic" {
				tool = "review_work"
			}
			env.OnActivity("PrepareRun", mock.Anything, "run").Return(Limits{ManagerRounds: 8, MaxJobs: 12, MaxTools: 16}, nil).Once()
			env.OnActivity("Manager", mock.Anything, ManagerSpec{RunID: "run", Round: 0}).Return(ManagerResult{Calls: []CallRef{{ID: "call", Name: tool, Index: 0}}}, nil).Once()
			env.OnActivity("Work", mock.Anything, WorkSpec{RunID: "run", Round: 0, Index: 0, Role: role}).Return(WorkResult{JobID: "job"}, nil).Once()
			output := ToolSpec{RunID: "run", Round: 0, Index: 0, CallID: "call", JobID: "job"}
			if role != "critic" {
				env.OnActivity("Work", mock.Anything, WorkSpec{RunID: "run", Round: 0, Index: 0, Role: "critic", ParentJobID: "job"}).Return(WorkResult{JobID: "review"}, nil).Once()
				output.ReviewID = "review"
			}
			env.OnActivity("Tool", mock.Anything, output).Return(nil).Once()
			env.OnActivity("Manager", mock.Anything, ManagerSpec{RunID: "run", Round: 1}).Return(ManagerResult{Final: true}, nil).Once()
			env.OnActivity("Finalize", mock.Anything, FinishSpec{RunID: "run", Status: "completed", FinalRound: 1}).Return(nil).Once()
			env.ExecuteWorkflow(JarvisRunV1, "run")
			if err := env.GetWorkflowError(); err != nil {
				t.Fatal(err)
			}
			env.AssertExpectations(t)
		})
	}
}
func TestWorkflowTerminalFailureIsFinalized(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterActivity(&Activities{})
	env.OnActivity("PrepareRun", mock.Anything, "run").Return(Limits{ManagerRounds: 8, MaxJobs: 12, MaxTools: 16}, nil)
	env.OnActivity("Manager", mock.Anything, mock.Anything).Return(ManagerResult{}, temporal.NewNonRetryableApplicationError("bad report", "terminal", errors.New("bad report"))).Once()
	env.OnActivity("Finalize", mock.Anything, mock.MatchedBy(func(v FinishSpec) bool { return v.Status == "failed" && v.Reason != "" })).Return(nil).Once()
	env.ExecuteWorkflow(JarvisRunV1, "run")
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	env.AssertExpectations(t)
}

func TestWorkflowV2CancellationKeepsOrganizationContextInFinalization(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterActivity(&Activities{})
	input := RunInput{OrganizationID: "organization-1", RunID: "run"}
	env.OnActivity("PrepareRunV2", mock.Anything, input).Return(Limits{ManagerRounds: 8, MaxJobs: 12, MaxTools: 16}, nil).Once()
	env.OnActivity("Manager", mock.Anything, ManagerSpec{OrganizationID: input.OrganizationID, RunID: input.RunID, Round: 0}).Return(ManagerResult{}, temporal.NewCanceledError("user canceled")).Once()
	env.OnActivity("Finalize", mock.Anything, FinishSpec{OrganizationID: input.OrganizationID, RunID: input.RunID, Status: "canceled", Reason: "canceled by user", FinalRound: -1}).Return(nil).Once()
	env.ExecuteWorkflow(JarvisRunV2, input)
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	env.AssertExpectations(t)
}

func TestWorkflowRecoversAtEveryActivityBoundary(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterActivity(&Activities{})
	input := RunInput{OrganizationID: "organization-1", RunID: "run"}
	limits := Limits{ManagerRounds: 8, MaxJobs: 12, MaxTools: 16}
	retryable := errors.New("worker unavailable")

	// A worker may disappear before the first generation is prepared.
	env.OnActivity("PrepareRunV2", mock.Anything, input).Return(Limits{}, retryable).Once()
	env.OnActivity("PrepareRunV2", mock.Anything, input).Return(limits, nil).Once()
	env.OnActivity("Manager", mock.Anything, ManagerSpec{OrganizationID: input.OrganizationID, RunID: input.RunID, Round: 0}).Return(ManagerResult{Calls: []CallRef{{ID: "delegate", Name: "delegate_engineering", Index: 0}}}, nil).Once()
	env.OnActivity("Work", mock.Anything, WorkSpec{OrganizationID: input.OrganizationID, RunID: input.RunID, Round: 0, Index: 0, Role: "engineering"}).Return(WorkResult{JobID: "job"}, nil).Once()

	// The specialist result is durable; a different worker can retry the critic.
	critic := WorkSpec{OrganizationID: input.OrganizationID, RunID: input.RunID, Round: 0, Index: 0, Role: "critic", ParentJobID: "job"}
	env.OnActivity("Work", mock.Anything, critic).Return(WorkResult{}, retryable).Once()
	env.OnActivity("Work", mock.Anything, critic).Return(WorkResult{JobID: "review"}, nil).Once()
	env.OnActivity("Tool", mock.Anything, ToolSpec{OrganizationID: input.OrganizationID, RunID: input.RunID, Round: 0, Index: 0, CallID: "delegate", JobID: "job", ReviewID: "review"}).Return(nil).Once()

	// Final synthesis and application finalization are independent retry boundaries.
	final := ManagerSpec{OrganizationID: input.OrganizationID, RunID: input.RunID, Round: 1}
	env.OnActivity("Manager", mock.Anything, final).Return(ManagerResult{}, retryable).Once()
	env.OnActivity("Manager", mock.Anything, final).Return(ManagerResult{Final: true}, nil).Once()
	finish := FinishSpec{OrganizationID: input.OrganizationID, RunID: input.RunID, Status: "completed", FinalRound: 1}
	env.OnActivity("Finalize", mock.Anything, finish).Return(retryable).Once()
	env.OnActivity("Finalize", mock.Anything, finish).Return(nil).Once()

	env.ExecuteWorkflow(JarvisRunV2, input)
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	env.AssertExpectations(t)
}
func TestFinalExecutiveRoundHasNoTools(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterActivity(&Activities{})
	env.OnActivity("PrepareRun", mock.Anything, "run").Return(Limits{ManagerRounds: 1, MaxJobs: 12, MaxTools: 16}, nil)
	env.OnActivity("Manager", mock.Anything, ManagerSpec{RunID: "run", Round: 0, Final: true}).Return(ManagerResult{Final: true}, nil).Once()
	env.OnActivity("Finalize", mock.Anything, FinishSpec{RunID: "run", Status: "completed", FinalRound: 0}).Return(nil).Once()
	env.ExecuteWorkflow(JarvisRunV1, "run")
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	env.AssertExpectations(t)
}
func TestModelsCannotAcceptDecisions(t *testing.T) {
	c := DefaultConfig("gpt-4.1")
	found := false
	for _, tool := range c.Tools {
		if tool.Name == "propose_decision" {
			found = true
		}
		if tool.Name == "accept_decision" || tool.Name == "supersede_decision" {
			t.Fatal("user authority exposed to model")
		}
	}
	if !found {
		t.Fatal("proposal tool missing")
	}
}

func TestPerplexitySearchIsFrozenForResearchOnly(t *testing.T) {
	c := ConfigWithRoleModels("openai::manager", map[string]string{
		"research":    "perplexity::openai/research",
		"engineering": "openrouter::anthropic/engineer",
		"critic":      "anthropic::critic",
	})
	if len(c.RoleTools["research"]) != 1 || c.RoleTools["research"][0] != "perplexity.web_search" {
		t.Fatalf("research tools = %#v", c.RoleTools["research"])
	}
	if len(c.RoleTools["engineering"]) != 0 || len(c.RoleTools["critic"]) != 0 {
		t.Fatalf("unexpected specialist authority: %#v", c.RoleTools)
	}
	found := false
	for _, tool := range c.Tools {
		if tool.Name == "delegate_research" {
			found = strings.Contains(tool.Description, "governed read-only web search")
		}
	}
	if !found {
		t.Fatal("executive was not told about governed research search")
	}
}

func TestHTTPDeviceWorkflowWaitsForSignedAgentResult(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterActivity(&Activities{})
	spec := device.JobSpec{JobID: "device-job", DeviceID: "device", Action: "system.info", TimeoutSeconds: 30}
	env.OnActivity("PrepareDeviceJob", mock.Anything, "device-job").Return(spec, nil).Once()
	env.OnActivity("WaitForHTTPDeviceJob", mock.Anything, "device-job").Return("completed", nil).Once()
	env.ExecuteWorkflow(DeviceJobHTTPV1, "device-job")
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	env.AssertExpectations(t)
}

func TestDeviceWorkflowVersionsExecuteAndFinalizeReceipt(t *testing.T) {
	for _, test := range []struct {
		name       string
		workflow   any
		input      any
		prepare    string
		prepareArg any
		finish     DeviceFinishSpec
	}{
		{"v1", DeviceJobV1, "device-job", "PrepareDeviceJob", "device-job", DeviceFinishSpec{JobID: "device-job"}},
		{"v2", DeviceJobV2, DeviceInput{OrganizationID: "org", JobID: "device-job"}, "PrepareDeviceJobV2", DeviceInput{OrganizationID: "org", JobID: "device-job"}, DeviceFinishSpec{OrganizationID: "org", JobID: "device-job"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			env := suite.NewTestWorkflowEnvironment()
			env.RegisterActivity(&Activities{})
			env.RegisterActivityWithOptions(func(context.Context, device.JobSpec) (device.SignedReceipt, error) {
				return device.SignedReceipt{}, nil
			}, activity.RegisterOptions{Name: "ExecuteDeviceJob"})
			spec := device.JobSpec{JobID: "device-job", DeviceID: "device", TaskQueue: "device/device", Action: "system.info", Input: []byte("null"), TimeoutSeconds: 30}
			receipt := device.SignedReceipt{Payload: []byte(`{"job_id":"device-job","status":"completed"}`), Signature: "signature"}
			env.OnActivity(test.prepare, mock.Anything, test.prepareArg).Return(spec, nil).Once()
			env.OnActivity("ExecuteDeviceJob", mock.Anything, spec).Return(receipt, nil).Once()
			test.finish.Status = "completed"
			test.finish.Receipt = &receipt
			env.OnActivity("FinalizeDeviceJob", mock.Anything, test.finish).Return(nil).Once()
			env.ExecuteWorkflow(test.workflow, test.input)
			if err := env.GetWorkflowError(); err != nil {
				t.Fatal(err)
			}
			env.AssertExpectations(t)
		})
	}
}

func TestDeviceWorkflowFailureAndCancellationAreFinalized(t *testing.T) {
	for _, test := range []struct {
		name, status, reason string
		err                  error
	}{
		{"failure", "failed", "device unavailable", temporal.NewNonRetryableApplicationError("device unavailable", "terminal", nil)},
		{"cancellation", "canceled", "canceled by user", temporal.NewCanceledError("stop")},
	} {
		t.Run(test.name, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			env := suite.NewTestWorkflowEnvironment()
			env.RegisterActivity(&Activities{})
			env.OnActivity("PrepareDeviceJob", mock.Anything, "device-job").Return(device.JobSpec{}, test.err).Once()
			env.OnActivity("FinalizeDeviceJob", mock.Anything, mock.MatchedBy(func(finish DeviceFinishSpec) bool {
				return finish.JobID == "device-job" && finish.Status == test.status && strings.Contains(finish.Reason, test.reason)
			})).Return(nil).Once()
			env.ExecuteWorkflow(DeviceJobV1, "device-job")
			if err := env.GetWorkflowError(); err != nil {
				t.Fatal(err)
			}
			env.AssertExpectations(t)
		})
	}
}

func TestHTTPDeviceWorkflowV2PreservesOrganizationOnFailure(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterActivity(&Activities{})
	input := DeviceInput{OrganizationID: "org", JobID: "device-job"}
	spec := device.JobSpec{JobID: input.JobID, TimeoutSeconds: 30}
	env.OnActivity("PrepareDeviceJobV2", mock.Anything, input).Return(spec, nil).Once()
	env.OnActivity("WaitForHTTPDeviceJobV2", mock.Anything, input).Return("", temporal.NewNonRetryableApplicationError("agent disconnected", "terminal", nil)).Once()
	env.OnActivity("FinalizeDeviceJob", mock.Anything, mock.MatchedBy(func(finish DeviceFinishSpec) bool {
		return finish.OrganizationID == input.OrganizationID && finish.JobID == input.JobID && finish.Status == "failed" && strings.Contains(finish.Reason, "agent disconnected")
	})).Return(nil).Once()
	env.ExecuteWorkflow(DeviceJobHTTPV2, input)
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	env.AssertExpectations(t)
}
