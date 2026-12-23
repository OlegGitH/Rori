package durable

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/OlegGitH/Rori/internal/model"
	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/steward"
	enums "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const (
	StewardWorkflowName = "ModelStewardV1"
	stewardInterval     = 15 * time.Minute
	stewardCyclesPerRun = 96
	stewardEnsureEvery  = 5 * time.Minute
)

// ModelStewardV1 keeps an organization's model knowledge current: one cycle
// every 15 minutes, continuing as a new execution daily to bound history. A
// failed cycle is skipped; the next interval retries it.
func ModelStewardV1(ctx workflow.Context, organizationID string) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: 5 * time.Minute, HeartbeatTimeout: 30 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{InitialInterval: 10 * time.Second, BackoffCoefficient: 2, MaximumAttempts: 3}})
	for cycle := 0; cycle < stewardCyclesPerRun; cycle++ {
		if err := workflow.ExecuteActivity(ctx, "StewardCycle", organizationID).Get(ctx, nil); err != nil && temporal.IsCanceledError(err) {
			return err
		}
		if err := workflow.Sleep(ctx, stewardInterval); err != nil {
			return err
		}
	}
	return workflow.NewContinueAsNewError(ctx, StewardWorkflowName, organizationID)
}

// StewardCycle runs one learning cycle for an organization.
func (a *Activities) StewardCycle(ctx context.Context, organizationID string) (steward.Result, error) {
	defer heartbeat(ctx)()
	config := a.Steward
	config.Probe = a.probe
	return steward.Cycle(state.WithOrganization(ctx, organizationID), a.Store, config, time.Now())
}

// probe sends the smallest useful request to a route. Its few tokens are not
// charged to a run.
func (a *Activities) probe(ctx context.Context, reference string) error {
	client, err := a.Model(ctx, reference)
	if err != nil {
		return err
	}
	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err = client.Respond(callCtx, model.Request{Instructions: "Health check. Reply with the single word OK.", Input: []json.RawMessage{model.Message("user", "OK?")}})
	return err
}

// ensureSteward starts the organization's steward when it is not running.
func (d *Dispatcher) ensureSteward(ctx context.Context, organizationID string) error {
	if d.stewards == nil {
		d.stewards = map[string]time.Time{}
	}
	if last, ok := d.stewards[organizationID]; ok && time.Since(last) < stewardEnsureEvery {
		return nil
	}
	_, err := d.Client.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "jarvis/model-steward/" + organizationID, TaskQueue: d.Queue,
		WorkflowIDReusePolicy: enums.WORKFLOW_ID_REUSE_POLICY_ALLOW_DUPLICATE}, StewardWorkflowName, organizationID)
	var running *serviceerror.WorkflowExecutionAlreadyStarted
	if err != nil && !errors.As(err, &running) {
		return err
	}
	d.stewards[organizationID] = time.Now()
	return nil
}
