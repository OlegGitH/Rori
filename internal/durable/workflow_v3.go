package durable

import (
	"errors"
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

// resumeRole marks a resume_job delegation in a plan; the activity resolves
// the continued job's actual role.
const resumeRole = "resume"

var waitActivityOptions = workflow.ActivityOptions{StartToCloseTimeout: time.Hour, HeartbeatTimeout: 30 * time.Second,
	RetryPolicy: &temporal.RetryPolicy{InitialInterval: 2 * time.Second, BackoffCoefficient: 2, MaximumInterval: 30 * time.Second}}

// specialistActivityOptions allow a context checkpoint and a turn generation
// in one activity. Generation attempts are fenced in PostgreSQL, so an
// overlapping redelivery cannot issue a second provider request for a step.
var specialistActivityOptions = workflow.ActivityOptions{StartToCloseTimeout: 8 * time.Minute, HeartbeatTimeout: 20 * time.Second,
	RetryPolicy: &temporal.RetryPolicy{InitialInterval: 2 * time.Second, BackoffCoefficient: 2, MaximumInterval: 30 * time.Second}}

// JarvisRunV3 runs the executive with resumable, tool-using specialists.
// Delegations of one executive round execute concurrently. Every model turn,
// tool call, device action, and approval wait is a checkpointed activity, so
// the run resumes at the same point after a worker crash, a parked provider,
// or a failed specialist.
func JarvisRunV3(ctx workflow.Context, input RunInput) (string, error) {
	runID := input.RunID
	opts := workflow.ActivityOptions{StartToCloseTimeout: 4 * time.Minute, HeartbeatTimeout: 20 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{InitialInterval: 2 * time.Second, BackoffCoefficient: 2, MaximumInterval: 30 * time.Second}}
	ctx = workflow.WithActivityOptions(ctx, opts)
	var limits Limits
	err := workflow.ExecuteActivity(ctx, "PrepareRunV2", input).Get(ctx, &limits)
	finalRound := -1
	if err == nil {
		progress := newWorkflowProgress()
		for round := 0; round < limits.ManagerRounds; round++ {
			last := progress.finalManagerRound(round, limits)
			var result ManagerResult
			err = resumable(ctx, input, "ManagerV3", ManagerSpec{OrganizationID: input.OrganizationID, RunID: runID, Round: round, Final: last}, &result)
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
			plans := make([]delegationPlan, 0, len(result.Calls))
			for _, call := range result.Calls {
				plan, planErr := progress.planCall(input, round, call, limits)
				if planErr != nil {
					err = planErr
					break
				}
				plans = append(plans, plan)
			}
			if err == nil {
				err = runDelegations(ctx, input, round, plans, &progress)
			}
			for i := 0; err == nil && i < len(plans); i++ {
				err = workflow.ExecuteActivity(ctx, "Tool", plans[i].tool).Get(ctx, nil)
			}
			if err != nil {
				break
			}
		}
	}
	status, reason := workflowOutcome(err, finalRound, ctx.Err() != nil)
	finishCtx, _ := workflow.NewDisconnectedContext(ctx)
	finishCtx = workflow.WithActivityOptions(finishCtx, opts)
	if finishErr := workflow.ExecuteActivity(finishCtx, "Finalize", FinishSpec{OrganizationID: input.OrganizationID, RunID: runID, Status: status, Reason: reason, FinalRound: finalRound}).Get(finishCtx, nil); finishErr != nil {
		return "", finishErr
	}
	return runID, nil
}

// runDelegations executes the delegations of one round concurrently. Each
// writes only its own plan; the first error in call order is returned.
func runDelegations(ctx workflow.Context, input RunInput, round int, plans []delegationPlan, progress *workflowProgress) error {
	errs := make([]error, len(plans))
	wg := workflow.NewWaitGroup(ctx)
	for i := range plans {
		if plans[i].role == "" || !plans[i].jobAllowed {
			continue
		}
		wg.Add(1)
		workflow.Go(ctx, func(ctx workflow.Context) {
			defer wg.Done()
			errs[i] = runDelegation(ctx, input, round, &plans[i], progress)
		})
	}
	wg.Wait(ctx)
	return errors.Join(errs...)
}

func runDelegation(ctx workflow.Context, input RunInput, round int, plan *delegationPlan, progress *workflowProgress) error {
	spec := JobSpec{OrganizationID: input.OrganizationID, RunID: input.RunID, Round: round, Index: plan.tool.Index, Role: plan.role}
	if plan.role == resumeRole {
		spec.Role, spec.Resume = "", true
	}
	work, err := runSpecialist(ctx, input, spec)
	if err != nil {
		return err
	}
	progress.recordJob(work.JobID)
	if work.ToolError != "" {
		plan.tool.Error = work.ToolError
		return nil
	}
	plan.tool.JobID = work.JobID
	if !plan.review || work.Role == "critic" {
		return nil
	}
	review, err := runSpecialist(ctx, input, JobSpec{OrganizationID: input.OrganizationID, RunID: input.RunID, Round: round, Index: plan.tool.Index, Role: "critic", ParentJobID: work.JobID})
	if err != nil {
		return err
	}
	progress.recordJob(review.JobID)
	if review.ToolError != "" {
		plan.tool.ReviewError = review.ToolError
		return nil
	}
	plan.tool.ReviewID = review.JobID
	return nil
}

type specialistOutcome struct{ JobID, Role, ToolError string }

// runSpecialist drives one job through its turns. A job that cannot finish
// is marked failed with its progress saved, and the executive receives a
// tool error naming the job so it can call resume_job.
func runSpecialist(ctx workflow.Context, input RunInput, spec JobSpec) (specialistOutcome, error) {
	var start JobStart
	if err := workflow.ExecuteActivity(ctx, "StartSpecialistJob", spec).Get(ctx, &start); err != nil {
		return specialistOutcome{}, err
	}
	if start.ToolError != "" {
		return specialistOutcome{ToolError: start.ToolError}, nil
	}
	outcome := specialistOutcome{JobID: start.JobID, Role: start.Role}
	turnCtx := workflow.WithActivityOptions(ctx, specialistActivityOptions)
	waitCtx := workflow.WithActivityOptions(ctx, waitActivityOptions)
	failure := ""
	for turn := 0; turn < start.MaxTurns && failure == ""; turn++ {
		var result TurnResult
		err := resumable(turnCtx, input, "SpecialistTurn", TurnSpec{OrganizationID: input.OrganizationID, RunID: input.RunID, JobID: start.JobID, Turn: turn, Final: turn == start.MaxTurns-1}, &result)
		if err != nil {
			if fatal(ctx, err) {
				return outcome, err
			}
			failure = failureReason(err)
			break
		}
		if result.Done {
			return outcome, nil
		}
		for i := 0; i < result.Calls; i++ {
			call := CallSpec{OrganizationID: input.OrganizationID, RunID: input.RunID, JobID: start.JobID, Step: result.Step, Index: i}
			var status CallResult
			err = workflow.ExecuteActivity(ctx, "SpecialistTool", call).Get(ctx, &status)
			if err == nil && status.Pending {
				err = workflow.ExecuteActivity(waitCtx, "AwaitSpecialistTool", call).Get(ctx, nil)
			}
			if err != nil {
				if fatal(ctx, err) {
					return outcome, err
				}
				failure = failureReason(err)
				break
			}
		}
	}
	if failure == "" {
		failure = "turn budget exhausted without a report"
	}
	if err := workflow.ExecuteActivity(ctx, "FailSpecialistJob", JobFailure{OrganizationID: input.OrganizationID, RunID: input.RunID, JobID: start.JobID, Reason: failure}).Get(ctx, nil); err != nil {
		return outcome, err
	}
	outcome.ToolError = fmt.Sprintf("job %s failed: %s. Its saved progress remains; call resume_job with job_id %q to continue it.", start.Ref, failure, start.Ref)
	return outcome, nil
}

// resumable executes an activity whose generation may park on exhausted
// quota. A parked step waits for its park to end or for an operator resume,
// then the activity repeats and continues from the saved checkpoint.
func resumable(ctx workflow.Context, input RunInput, activityName string, arg, out any) error {
	waitCtx := workflow.WithActivityOptions(ctx, waitActivityOptions)
	for {
		err := workflow.ExecuteActivity(ctx, activityName, arg).Get(ctx, out)
		var applicationErr *temporal.ApplicationError
		if err == nil || !errors.As(err, &applicationErr) || applicationErr.Type() != ExhaustedErrorType {
			return err
		}
		var step string
		if detailErr := applicationErr.Details(&step); detailErr != nil || step == "" {
			return err
		}
		if err = workflow.ExecuteActivity(waitCtx, "AwaitProvider", ProviderWait{OrganizationID: input.OrganizationID, RunID: input.RunID, Step: step}).Get(ctx, nil); err != nil {
			return err
		}
	}
}

// fatal reports errors that end the run rather than one specialist job.
func fatal(ctx workflow.Context, err error) bool {
	return ctx.Err() != nil || temporal.IsCanceledError(err)
}

func failureReason(err error) string {
	var applicationErr *temporal.ApplicationError
	if errors.As(err, &applicationErr) {
		return applicationErr.Error()
	}
	return err.Error()
}
