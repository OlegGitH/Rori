package durable

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/OlegGitH/Rori/internal/state"
	enums "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

func Register(w worker.Worker, a *Activities) {
	w.RegisterWorkflowWithOptions(JarvisRunV1, workflow.RegisterOptions{Name: WorkflowName})
	w.RegisterWorkflowWithOptions(JarvisRunV2, workflow.RegisterOptions{Name: WorkflowNameV2})
	w.RegisterWorkflowWithOptions(JarvisRunV3, workflow.RegisterOptions{Name: WorkflowNameV3})
	w.RegisterWorkflowWithOptions(ModelStewardV1, workflow.RegisterOptions{Name: StewardWorkflowName})
	w.RegisterWorkflowWithOptions(DeviceJobV1, workflow.RegisterOptions{Name: DeviceWorkflowName})
	w.RegisterWorkflowWithOptions(DeviceJobHTTPV1, workflow.RegisterOptions{Name: DeviceHTTPWorkflowName})
	w.RegisterWorkflowWithOptions(DeviceJobV2, workflow.RegisterOptions{Name: DeviceWorkflowNameV2})
	w.RegisterWorkflowWithOptions(DeviceJobHTTPV2, workflow.RegisterOptions{Name: DeviceHTTPWorkflowNameV2})
	w.RegisterActivity(a)
}

type Dispatcher struct {
	Store  dispatcherRepository
	Client client.Client
	Queue  string
	Log    *slog.Logger
	// Steward keeps one model steward workflow running per organization.
	Steward  bool
	stewards map[string]time.Time
}

type dispatcherRepository interface {
	OrganizationIDs(context.Context) ([]string, error)
	Pending(context.Context) ([]state.Command, error)
	Delivered(context.Context, int64) error
	PendingDeviceCommands(context.Context) ([]state.DeviceCommand, error)
	DeliverDeviceCommand(context.Context, int64) error
	FailDeviceJob(context.Context, string, string, string) error
	Finish(context.Context, string, string, string, string) error
	ActiveRuns(context.Context) ([]state.Run, error)
	ActiveDeviceJobs(context.Context) ([]state.DeviceJob, error)
}

func (d *Dispatcher) Tick(ctx context.Context) error {
	organizations, err := d.Store.OrganizationIDs(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, organizationID := range organizations {
		if err = d.tickOrganization(state.WithOrganization(ctx, organizationID)); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (d *Dispatcher) tickOrganization(ctx context.Context) error {
	commands, err := d.Store.Pending(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, command := range commands {
		if err = d.deliver(ctx, command); err != nil {
			failures = append(failures, err)
			continue
		}
		if err = d.Store.Delivered(ctx, command.ID); err != nil {
			failures = append(failures, err)
		}
	}
	deviceCommands, deviceErr := d.Store.PendingDeviceCommands(ctx)
	if deviceErr != nil {
		failures = append(failures, deviceErr)
	}
	for _, command := range deviceCommands {
		if err = d.deliverDevice(ctx, command); err != nil {
			failures = append(failures, err)
			continue
		}
		if err = d.Store.DeliverDeviceCommand(ctx, command.ID); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (d *Dispatcher) deliverDevice(ctx context.Context, command state.DeviceCommand) error {
	if command.Status == "completed" || command.Status == "failed" || command.Status == "canceled" {
		return nil
	}
	if command.Command == "start" {
		if command.Status == "cancel_requested" {
			return d.Store.FailDeviceJob(ctx, command.JobID, "canceled", "canceled before dispatch")
		}
		workflowName := command.WorkflowName
		if workflowName == "" {
			workflowName = DeviceWorkflowName
			if command.ConnectionMode == "https_pull" {
				workflowName = DeviceHTTPWorkflowName
			}
		}
		input := any(command.JobID)
		if workflowName == DeviceWorkflowNameV2 || workflowName == DeviceHTTPWorkflowNameV2 {
			if !state.OrganizationBound(ctx) {
				return state.ErrNoOrganization
			}
			input = DeviceInput{OrganizationID: state.OrganizationID(ctx), JobID: command.JobID}
		}
		_, err := d.Client.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: command.WorkflowID, TaskQueue: d.Queue,
			WorkflowIDReusePolicy: enums.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE}, workflowName, input)
		var duplicate *serviceerror.WorkflowExecutionAlreadyStarted
		if errors.As(err, &duplicate) {
			return nil
		}
		return err
	}
	err := d.Client.CancelWorkflow(ctx, command.WorkflowID, "")
	var missing *serviceerror.NotFound
	if errors.As(err, &missing) {
		return d.Store.FailDeviceJob(ctx, command.JobID, "canceled", "canceled before workflow started")
	}
	return err
}
func (d *Dispatcher) deliver(ctx context.Context, c state.Command) error {
	if c.Status == "completed" || c.Status == "failed" || c.Status == "canceled" {
		return nil
	}
	if c.Command == "start" {
		if c.Status == "cancel_requested" {
			return d.Store.Finish(ctx, c.RunID, "canceled", "", "canceled before dispatch")
		}
		workflowName := c.WorkflowName
		if workflowName == "" {
			workflowName = WorkflowName
		}
		input := any(c.RunID)
		if workflowName == WorkflowNameV2 || workflowName == WorkflowNameV3 {
			// The workflow carries its tenant in history; starting one without
			// an explicit organization would file its work under bootstrap.
			if !state.OrganizationBound(ctx) {
				return state.ErrNoOrganization
			}
			input = RunInput{OrganizationID: state.OrganizationID(ctx), RunID: c.RunID}
		}
		_, err := d.Client.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: c.WorkflowID, TaskQueue: d.Queue,
			WorkflowIDReusePolicy: enums.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE}, workflowName, input)
		var duplicate *serviceerror.WorkflowExecutionAlreadyStarted
		if errors.As(err, &duplicate) {
			return nil
		}
		return err
	}
	err := d.Client.CancelWorkflow(ctx, c.WorkflowID, "")
	var missing *serviceerror.NotFound
	if errors.As(err, &missing) {
		return d.Store.Finish(ctx, c.RunID, "canceled", "", "canceled before workflow started")
	}
	return err
}

func (d *Dispatcher) Reconcile(ctx context.Context) error {
	organizations, err := d.Store.OrganizationIDs(ctx)
	if err != nil {
		return err
	}
	for _, organizationID := range organizations {
		if err = d.reconcileOrganization(state.WithOrganization(ctx, organizationID)); err != nil {
			return err
		}
		if d.Steward {
			if err = d.ensureSteward(ctx, organizationID); err != nil && d.Log != nil {
				d.Log.Error("steward.start_failed", "organization_id", organizationID, "error", err)
			}
		}
	}
	return nil
}

func (d *Dispatcher) reconcileOrganization(ctx context.Context) error {
	runs, err := d.Store.ActiveRuns(ctx)
	if err != nil {
		return err
	}
	for _, run := range runs {
		desc, err := d.Client.DescribeWorkflowExecution(ctx, run.WorkflowID, "")
		var missing *serviceerror.NotFound
		if errors.As(err, &missing) {
			continue
		}
		if err != nil {
			return err
		}
		switch desc.WorkflowExecutionInfo.Status {
		case enums.WORKFLOW_EXECUTION_STATUS_RUNNING:
			continue
		case enums.WORKFLOW_EXECUTION_STATUS_CANCELED:
			err = d.Store.Finish(ctx, run.ID, "canceled", "", "workflow canceled")
		default:
			// Normal finalization has already made the run terminal. Finish is
			// conditional, so this cannot overwrite a concurrently committed answer.
			err = d.Store.Finish(ctx, run.ID, "failed", "", fmt.Sprintf("workflow closed without application finalization: %s", desc.WorkflowExecutionInfo.Status))
		}
		if err != nil {
			return err
		}
	}
	jobs, err := d.Store.ActiveDeviceJobs(ctx)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		desc, describeErr := d.Client.DescribeWorkflowExecution(ctx, job.WorkflowID, "")
		var missing *serviceerror.NotFound
		if errors.As(describeErr, &missing) {
			continue
		}
		if describeErr != nil {
			return describeErr
		}
		if desc.WorkflowExecutionInfo.Status == enums.WORKFLOW_EXECUTION_STATUS_RUNNING {
			continue
		}
		status, reason := "failed", fmt.Sprintf("workflow closed without application finalization: %s", desc.WorkflowExecutionInfo.Status)
		if desc.WorkflowExecutionInfo.Status == enums.WORKFLOW_EXECUTION_STATUS_CANCELED {
			status, reason = "canceled", "workflow canceled"
		}
		if err = d.Store.FailDeviceJob(ctx, job.ID, status, reason); err != nil {
			return err
		}
	}
	return nil
}
func (d *Dispatcher) Serve(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	n := 0
	for {
		cycle, cancel := context.WithTimeout(ctx, 10*time.Second)
		if err := d.Tick(cycle); err != nil && ctx.Err() == nil {
			d.Log.Error("outbox.retry", "error", err)
		}
		if n%10 == 0 {
			if err := d.Reconcile(cycle); err != nil && ctx.Err() == nil {
				d.Log.Error("reconcile.retry", "error", err)
			}
		}
		cancel()
		n++
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
