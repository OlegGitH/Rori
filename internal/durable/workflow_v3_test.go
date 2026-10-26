package durable

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
)

var v3Input = RunInput{OrganizationID: "organization-1", RunID: "run"}
var v3Limits = Limits{ManagerRounds: 8, MaxJobs: 12, MaxTools: 16}

func v3Manager(round int, final bool) ManagerSpec {
	return ManagerSpec{OrganizationID: v3Input.OrganizationID, RunID: v3Input.RunID, Round: round, Final: final}
}

func v3Job(index int, role, parent string, resume bool) JobSpec {
	return JobSpec{OrganizationID: v3Input.OrganizationID, RunID: v3Input.RunID, Round: 0, Index: index, Role: role, ParentJobID: parent, Resume: resume}
}

func v3Turn(job string, turn int) TurnSpec {
	return TurnSpec{OrganizationID: v3Input.OrganizationID, RunID: v3Input.RunID, JobID: job, Turn: turn}
}

func newV3Env() *testsuite.TestWorkflowEnvironment {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterActivity(&Activities{})
	env.OnActivity("PrepareRunV2", mock.Anything, v3Input).Return(v3Limits, nil).Once()
	return env
}

// Two delegations of one round run concurrently. The engineering job calls a
// device command that waits for approval, then submits its report; both
// reports are reviewed and returned to the executive in call order.
func TestWorkflowV3RunsDelegationsConcurrentlyWithToolTurns(t *testing.T) {
	env := newV3Env()
	env.OnActivity("ManagerV3", mock.Anything, v3Manager(0, false)).Return(ManagerResult{Calls: []CallRef{{ID: "a", Name: "delegate_research", Index: 0}, {ID: "b", Name: "delegate_engineering", Index: 1}}}, nil).Once()

	env.OnActivity("StartSpecialistJob", mock.Anything, v3Job(0, "research", "", false)).Return(JobStart{JobID: "research-job", Ref: "JOB-1", Role: "research", MaxTurns: 4}, nil).Once()
	env.OnActivity("SpecialistTurn", mock.Anything, v3Turn("research-job", 0)).Return(TurnResult{Done: true}, nil).Once()

	env.OnActivity("StartSpecialistJob", mock.Anything, v3Job(1, "engineering", "", false)).Return(JobStart{JobID: "eng-job", Ref: "JOB-2", Role: "engineering", MaxTurns: 4}, nil).Once()
	env.OnActivity("SpecialistTurn", mock.Anything, v3Turn("eng-job", 0)).Return(TurnResult{Step: "tool/00/01/work/t00", Calls: 1}, nil).Once()
	call := CallSpec{OrganizationID: v3Input.OrganizationID, RunID: "run", JobID: "eng-job", Step: "tool/00/01/work/t00", Index: 0}
	env.OnActivity("SpecialistTool", mock.Anything, call).Return(CallResult{Pending: true}, nil).Once()
	env.OnActivity("AwaitSpecialistTool", mock.Anything, call).Return(nil).Once()
	env.OnActivity("SpecialistTurn", mock.Anything, v3Turn("eng-job", 1)).Return(TurnResult{Done: true}, nil).Once()

	for _, review := range []struct {
		index      int
		parent, id string
	}{{0, "research-job", "review-a"}, {1, "eng-job", "review-b"}} {
		env.OnActivity("StartSpecialistJob", mock.Anything, v3Job(review.index, "critic", review.parent, false)).Return(JobStart{JobID: review.id, Ref: "JOB-R", Role: "critic", MaxTurns: 4}, nil).Once()
		env.OnActivity("SpecialistTurn", mock.Anything, v3Turn(review.id, 0)).Return(TurnResult{Done: true}, nil).Once()
	}
	var order []string
	env.OnActivity("Tool", mock.Anything, mock.Anything).Return(func(_ context.Context, spec ToolSpec) error {
		order = append(order, spec.CallID+":"+spec.JobID+":"+spec.ReviewID)
		return nil
	}).Twice()
	env.OnActivity("ManagerV3", mock.Anything, v3Manager(1, false)).Return(ManagerResult{Final: true}, nil).Once()
	env.OnActivity("Finalize", mock.Anything, FinishSpec{OrganizationID: v3Input.OrganizationID, RunID: "run", Status: "completed", FinalRound: 1}).Return(nil).Once()

	env.ExecuteWorkflow(JarvisRunV3, v3Input)
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	env.AssertExpectations(t)
	if strings.Join(order, ",") != "a:research-job:review-a,b:eng-job:review-b" {
		t.Fatalf("tool outputs = %v", order)
	}
}

// A step that parks on exhausted quota waits for its park to end, then the
// same activity repeats and resumes from the saved checkpoint.
func TestWorkflowV3WaitsForParkedProviderAndResumes(t *testing.T) {
	env := newV3Env()
	exhausted := temporal.NewNonRetryableApplicationError("provider_exhausted: credits", ExhaustedErrorType, nil, "manager/00")
	env.OnActivity("ManagerV3", mock.Anything, v3Manager(0, false)).Return(ManagerResult{}, exhausted).Once()
	env.OnActivity("AwaitProvider", mock.Anything, ProviderWait{OrganizationID: v3Input.OrganizationID, RunID: "run", Step: "manager/00"}).Return(nil).Once()
	env.OnActivity("ManagerV3", mock.Anything, v3Manager(0, false)).Return(ManagerResult{Final: true}, nil).Once()
	env.OnActivity("Finalize", mock.Anything, FinishSpec{OrganizationID: v3Input.OrganizationID, RunID: "run", Status: "completed", FinalRound: 0}).Return(nil).Once()
	env.ExecuteWorkflow(JarvisRunV3, v3Input)
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	env.AssertExpectations(t)
}

// A specialist that fails terminally does not fail the run: the job is marked
// failed with its progress saved and the executive is told how to resume it.
// The executive then resumes it, and the continuation is reviewed.
func TestWorkflowV3FailedSpecialistIsResumable(t *testing.T) {
	env := newV3Env()
	env.OnActivity("ManagerV3", mock.Anything, v3Manager(0, false)).Return(ManagerResult{Calls: []CallRef{{ID: "a", Name: "delegate_engineering", Index: 0}}}, nil).Once()
	env.OnActivity("StartSpecialistJob", mock.Anything, v3Job(0, "engineering", "", false)).Return(JobStart{JobID: "job", Ref: "JOB-7", Role: "engineering", MaxTurns: 4}, nil).Once()
	env.OnActivity("SpecialistTurn", mock.Anything, v3Turn("job", 0)).Return(TurnResult{}, temporal.NewNonRetryableApplicationError("generation attempt budget exhausted", "terminal", errors.New("attempts"))).Once()
	env.OnActivity("FailSpecialistJob", mock.Anything, mock.MatchedBy(func(in JobFailure) bool {
		return in.JobID == "job" && strings.Contains(in.Reason, "attempt budget")
	})).Return(nil).Once()
	env.OnActivity("Tool", mock.Anything, mock.MatchedBy(func(spec ToolSpec) bool {
		return spec.Round == 0 && spec.JobID == "" && strings.Contains(spec.Error, `resume_job with job_id "JOB-7"`)
	})).Return(nil).Once()

	env.OnActivity("ManagerV3", mock.Anything, v3Manager(1, false)).Return(ManagerResult{Calls: []CallRef{{ID: "r", Name: "resume_job", Index: 0}}}, nil).Once()
	resume := v3Job(0, "", "", true)
	resume.Round = 1
	env.OnActivity("StartSpecialistJob", mock.Anything, resume).Return(JobStart{JobID: "job-2", Ref: "JOB-8", Role: "engineering", MaxTurns: 4}, nil).Once()
	env.OnActivity("SpecialistTurn", mock.Anything, v3Turn("job-2", 0)).Return(TurnResult{Done: true}, nil).Once()
	review := v3Job(0, "critic", "job-2", false)
	review.Round = 1
	env.OnActivity("StartSpecialistJob", mock.Anything, review).Return(JobStart{JobID: "review", Ref: "JOB-9", Role: "critic", MaxTurns: 4}, nil).Once()
	env.OnActivity("SpecialistTurn", mock.Anything, v3Turn("review", 0)).Return(TurnResult{Done: true}, nil).Once()
	env.OnActivity("Tool", mock.Anything, ToolSpec{OrganizationID: v3Input.OrganizationID, RunID: "run", Round: 1, Index: 0, CallID: "r", JobID: "job-2", ReviewID: "review"}).Return(nil).Once()
	env.OnActivity("ManagerV3", mock.Anything, v3Manager(2, false)).Return(ManagerResult{Final: true}, nil).Once()
	env.OnActivity("Finalize", mock.Anything, FinishSpec{OrganizationID: v3Input.OrganizationID, RunID: "run", Status: "completed", FinalRound: 2}).Return(nil).Once()

	env.ExecuteWorkflow(JarvisRunV3, v3Input)
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	env.AssertExpectations(t)
}

// The final turn is flagged so the activity can restrict the job to
// submit_report; a job that never reports fails after its turn budget.
func TestWorkflowV3MarksFinalTurnAndFailsWithoutReport(t *testing.T) {
	env := newV3Env()
	env.OnActivity("ManagerV3", mock.Anything, v3Manager(0, false)).Return(ManagerResult{Calls: []CallRef{{ID: "a", Name: "review_work", Index: 0}}}, nil).Once()
	env.OnActivity("StartSpecialistJob", mock.Anything, v3Job(0, "critic", "", false)).Return(JobStart{JobID: "job", Ref: "JOB-3", Role: "critic", MaxTurns: 2}, nil).Once()
	env.OnActivity("SpecialistTurn", mock.Anything, v3Turn("job", 0)).Return(TurnResult{Step: "s0"}, nil).Once()
	final := v3Turn("job", 1)
	final.Final = true
	env.OnActivity("SpecialistTurn", mock.Anything, final).Return(TurnResult{Step: "s1"}, nil).Once()
	env.OnActivity("FailSpecialistJob", mock.Anything, mock.MatchedBy(func(in JobFailure) bool { return strings.Contains(in.Reason, "turn budget") })).Return(nil).Once()
	env.OnActivity("Tool", mock.Anything, mock.MatchedBy(func(spec ToolSpec) bool { return strings.Contains(spec.Error, "JOB-3") })).Return(nil).Once()
	env.OnActivity("ManagerV3", mock.Anything, v3Manager(1, false)).Return(ManagerResult{Final: true}, nil).Once()
	env.OnActivity("Finalize", mock.Anything, mock.Anything).Return(nil).Once()
	env.ExecuteWorkflow(JarvisRunV3, v3Input)
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	env.AssertExpectations(t)
}

// Cancellation while a device action waits ends the run as canceled rather
// than failing only the job.
func TestWorkflowV3CancellationDuringToolWaitCancelsRun(t *testing.T) {
	env := newV3Env()
	env.OnActivity("ManagerV3", mock.Anything, v3Manager(0, false)).Return(ManagerResult{Calls: []CallRef{{ID: "a", Name: "delegate_engineering", Index: 0}}}, nil).Once()
	env.OnActivity("StartSpecialistJob", mock.Anything, v3Job(0, "engineering", "", false)).Return(JobStart{JobID: "job", Ref: "JOB-4", Role: "engineering", MaxTurns: 4}, nil).Once()
	env.OnActivity("SpecialistTurn", mock.Anything, v3Turn("job", 0)).Return(TurnResult{Step: "s0", Calls: 1}, nil).Once()
	env.OnActivity("SpecialistTool", mock.Anything, mock.Anything).Return(CallResult{Pending: true}, nil).Once()
	env.OnActivity("AwaitSpecialistTool", mock.Anything, mock.Anything).Return(temporal.NewCanceledError("run canceled")).Once()
	env.OnActivity("Finalize", mock.Anything, FinishSpec{OrganizationID: v3Input.OrganizationID, RunID: "run", Status: "canceled", Reason: "canceled by user", FinalRound: -1}).Return(nil).Once()
	env.ExecuteWorkflow(JarvisRunV3, v3Input)
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	env.AssertExpectations(t)
}
