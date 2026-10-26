package durable

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

type Limits struct{ ManagerRounds, MaxJobs, MaxTools int }
type RunInput struct {
	OrganizationID string
	RunID          string
}
type ManagerSpec struct {
	OrganizationID string
	RunID          string
	Round          int
	Final          bool
}
type CallRef struct {
	ID, Name string
	Index    int
}
type ManagerResult struct {
	Final bool
	Calls []CallRef
}
type WorkSpec struct {
	OrganizationID    string
	RunID             string
	Round, Index      int
	Role, ParentJobID string
}
type WorkResult struct{ JobID, ToolError string }
type ToolSpec struct {
	OrganizationID                 string
	RunID                          string
	Round, Index                   int
	CallID, JobID, ReviewID, Error string
	// ReviewError reports a failed automatic review of a completed job (V3).
	ReviewError string
}
type FinishSpec struct {
	OrganizationID        string
	RunID, Status, Reason string
	FinalRound            int
}

type workflowProgress struct {
	jobs, tools int
	seen        map[string]bool
}

type delegationPlan struct {
	tool       ToolSpec
	role       string
	review     bool
	jobAllowed bool
}

func newWorkflowProgress() workflowProgress {
	return workflowProgress{seen: map[string]bool{}}
}

func (p workflowProgress) finalManagerRound(round int, limits Limits) bool {
	return round == limits.ManagerRounds-1 || p.jobs >= limits.MaxJobs || p.tools >= limits.MaxTools
}

func (p *workflowProgress) planCall(input RunInput, round int, call CallRef, limits Limits) (delegationPlan, error) {
	if p.seen[call.ID] || p.tools >= limits.MaxTools {
		return delegationPlan{}, fmt.Errorf("duplicate call ID or tool budget exhausted")
	}
	p.seen[call.ID] = true
	p.tools++
	plan := delegationPlan{tool: ToolSpec{OrganizationID: input.OrganizationID, RunID: input.RunID, Round: round, Index: call.Index, CallID: call.ID}}
	switch call.Name {
	case "delegate_research":
		plan.role, plan.review = "research", true
	case "delegate_engineering":
		plan.role, plan.review = "engineering", true
	case "review_work":
		plan.role = "critic"
	case "resume_job":
		// The continued job's role is known only after it is resolved.
		plan.role, plan.review = resumeRole, true
	}
	needed := 0
	if plan.role != "" {
		needed = 1
		if plan.review {
			needed++
		}
	}
	plan.jobAllowed = p.jobs+needed <= limits.MaxJobs
	if needed > 0 && !plan.jobAllowed {
		plan.tool.Error = "job budget exhausted; synthesize available results"
	}
	return plan, nil
}

func (p *workflowProgress) recordJob(jobID string) {
	if jobID != "" {
		p.jobs++
	}
}

func workflowOutcome(runErr error, finalRound int, canceled bool) (status, reason string) {
	status = "completed"
	if runErr != nil {
		status, reason = "failed", runErr.Error()
	} else if finalRound < 0 {
		status, reason = "failed", "executive round budget exhausted"
	}
	if canceled || temporal.IsCanceledError(runErr) {
		status, reason = "canceled", "canceled by user"
	}
	return status, reason
}

// JarvisRunV1 contains only deterministic orchestration. Every external effect
// happens in an independently checkpointed activity.
func JarvisRunV1(ctx workflow.Context, runID string) (string, error) {
	return jarvisRun(ctx, RunInput{RunID: runID}, "PrepareRun")
}

// JarvisRunV2 carries the tenant boundary in workflow history. New executions
// can therefore recover on any worker without relying on process-local state.
func JarvisRunV2(ctx workflow.Context, input RunInput) (string, error) {
	return jarvisRun(ctx, input, "PrepareRunV2")
}

func jarvisRun(ctx workflow.Context, input RunInput, prepareActivity string) (string, error) {
	runID := input.RunID
	opts := workflow.ActivityOptions{StartToCloseTimeout: 4 * time.Minute, HeartbeatTimeout: 20 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{InitialInterval: 2 * time.Second, BackoffCoefficient: 2, MaximumInterval: 30 * time.Second}}
	ctx = workflow.WithActivityOptions(ctx, opts)
	var limits Limits
	prepareInput := any(runID)
	if prepareActivity == "PrepareRunV2" {
		prepareInput = input
	}
	err := workflow.ExecuteActivity(ctx, prepareActivity, prepareInput).Get(ctx, &limits)
	finalRound := -1
	if err == nil {
		progress := newWorkflowProgress()
		for round := 0; round < limits.ManagerRounds; round++ {
			last := progress.finalManagerRound(round, limits)
			var result ManagerResult
			err = workflow.ExecuteActivity(ctx, "Manager", ManagerSpec{OrganizationID: input.OrganizationID, RunID: runID, Round: round, Final: last}).Get(ctx, &result)
			if err != nil {
				break
			}
			if result.Final {
				finalRound = round
				break
			}
			if last {
				err = fmt.Errorf("executive called tools after budget exhausted")
				break
			}
			for _, call := range result.Calls {
				plan, planErr := progress.planCall(input, round, call, limits)
				if planErr != nil {
					err = planErr
					break
				}
				if plan.role != "" && plan.jobAllowed {
					var work WorkResult
					err = workflow.ExecuteActivity(ctx, "Work", WorkSpec{OrganizationID: input.OrganizationID, RunID: runID, Round: round, Index: call.Index, Role: plan.role}).Get(ctx, &work)
					if err != nil {
						break
					}
					plan.tool.JobID, plan.tool.Error = work.JobID, work.ToolError
					progress.recordJob(work.JobID)
					if work.ToolError == "" && plan.review {
						var review WorkResult
						err = workflow.ExecuteActivity(ctx, "Work", WorkSpec{OrganizationID: input.OrganizationID, RunID: runID, Round: round, Index: call.Index, Role: "critic", ParentJobID: work.JobID}).Get(ctx, &review)
						if err != nil {
							break
						}
						if review.ToolError != "" {
							err = fmt.Errorf("critic assignment failed: %s", review.ToolError)
							break
						}
						plan.tool.ReviewID = review.JobID
						progress.recordJob(review.JobID)
					}
				}
				err = workflow.ExecuteActivity(ctx, "Tool", plan.tool).Get(ctx, nil)
				if err != nil {
					break
				}
			}
			if err != nil {
				break
			}
		}
	}
	status, reason := workflowOutcome(err, finalRound, ctx.Err() != nil)
	// Finalization must survive workflow cancellation and temporary DB outages.
	finishCtx, _ := workflow.NewDisconnectedContext(ctx)
	finishCtx = workflow.WithActivityOptions(finishCtx, opts)
	if finishErr := workflow.ExecuteActivity(finishCtx, "Finalize", FinishSpec{OrganizationID: input.OrganizationID, RunID: runID, Status: status, Reason: reason, FinalRound: finalRound}).Get(finishCtx, nil); finishErr != nil {
		return "", finishErr
	}
	return runID, nil
}
