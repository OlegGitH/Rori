package durable

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/state"
	"github.com/stretchr/testify/mock"
	enums "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	workflowpb "go.temporal.io/api/workflow/v1"
	workflowservice "go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/mocks"
)

type dispatcherRepositoryFake struct {
	organizations    []string
	organizationErr  error
	commands         []state.Command
	commandErr       error
	deviceCommands   []state.DeviceCommand
	deviceCommandErr error
	activeRuns       []state.Run
	activeRunsErr    error
	activeJobs       []state.DeviceJob
	activeJobsErr    error
	delivered        []int64
	deliveredErr     error
	deviceDelivered  []int64
	finishCalls      []struct{ id, status, answer, reason string }
	deviceFailures   []struct{ id, status, reason string }
}

func (f *dispatcherRepositoryFake) OrganizationIDs(context.Context) ([]string, error) {
	return f.organizations, f.organizationErr
}
func (f *dispatcherRepositoryFake) Pending(context.Context) ([]state.Command, error) {
	return f.commands, f.commandErr
}
func (f *dispatcherRepositoryFake) Delivered(_ context.Context, id int64) error {
	if f.deliveredErr != nil {
		return f.deliveredErr
	}
	f.delivered = append(f.delivered, id)
	return nil
}
func (f *dispatcherRepositoryFake) PendingDeviceCommands(context.Context) ([]state.DeviceCommand, error) {
	return f.deviceCommands, f.deviceCommandErr
}
func (f *dispatcherRepositoryFake) DeliverDeviceCommand(_ context.Context, id int64) error {
	f.deviceDelivered = append(f.deviceDelivered, id)
	return nil
}
func (f *dispatcherRepositoryFake) FailDeviceJob(_ context.Context, id, status, reason string) error {
	f.deviceFailures = append(f.deviceFailures, struct{ id, status, reason string }{id, status, reason})
	return nil
}
func (f *dispatcherRepositoryFake) Finish(_ context.Context, id, status, answer, reason string) error {
	f.finishCalls = append(f.finishCalls, struct{ id, status, answer, reason string }{id, status, answer, reason})
	return nil
}
func (f *dispatcherRepositoryFake) ActiveRuns(context.Context) ([]state.Run, error) {
	return f.activeRuns, f.activeRunsErr
}
func (f *dispatcherRepositoryFake) ActiveDeviceJobs(context.Context) ([]state.DeviceJob, error) {
	return f.activeJobs, f.activeJobsErr
}

func testDispatcher(repository dispatcherRepository, temporalClient client.Client) *Dispatcher {
	return &Dispatcher{Store: repository, Client: temporalClient, Queue: "queue", Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func TestDispatcherStartsVersionedRunAndDeviceWorkflows(t *testing.T) {
	ctx := state.WithOrganization(context.Background(), "org-1")
	for _, test := range []struct {
		name     string
		run      *state.Command
		device   *state.DeviceCommand
		workflow string
		input    any
	}{
		{"run v1 default", &state.Command{RunID: "run", Command: "start", WorkflowID: "workflow"}, nil, WorkflowName, "run"},
		{"run v2", &state.Command{RunID: "run", Command: "start", WorkflowID: "workflow", WorkflowName: WorkflowNameV2}, nil, WorkflowNameV2, RunInput{OrganizationID: "org-1", RunID: "run"}},
		{"device v1 https", nil, &state.DeviceCommand{JobID: "job", Command: "start", WorkflowID: "workflow", ConnectionMode: "https_pull"}, DeviceHTTPWorkflowName, "job"},
		{"device v2", nil, &state.DeviceCommand{JobID: "job", Command: "start", WorkflowID: "workflow", WorkflowName: DeviceWorkflowNameV2}, DeviceWorkflowNameV2, DeviceInput{OrganizationID: "org-1", JobID: "job"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			temporalClient := mocks.NewClient(t)
			temporalClient.On("ExecuteWorkflow", mock.Anything, mock.MatchedBy(func(options client.StartWorkflowOptions) bool {
				return options.ID == "workflow" && options.TaskQueue == "queue"
			}), test.workflow, test.input).Return(nil, nil).Once()
			dispatcher := testDispatcher(&dispatcherRepositoryFake{}, temporalClient)
			var err error
			if test.run != nil {
				err = dispatcher.deliver(ctx, *test.run)
			} else {
				err = dispatcher.deliverDevice(ctx, *test.device)
			}
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDispatcherTreatsDuplicateStartsAndTerminalRecordsAsDelivered(t *testing.T) {
	temporalClient := mocks.NewClient(t)
	temporalClient.On("ExecuteWorkflow", mock.Anything, mock.Anything, WorkflowName, "run").Return(nil, serviceerror.NewWorkflowExecutionAlreadyStarted("duplicate", "request", "run")).Once()
	dispatcher := testDispatcher(&dispatcherRepositoryFake{}, temporalClient)
	if err := dispatcher.deliver(context.Background(), state.Command{RunID: "run", Command: "start", WorkflowID: "workflow"}); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"completed", "failed", "canceled"} {
		if err := dispatcher.deliver(context.Background(), state.Command{Status: status}); err != nil {
			t.Fatal(err)
		}
		if err := dispatcher.deliverDevice(context.Background(), state.DeviceCommand{Status: status}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDispatcherCancellationBeforeAndAfterWorkflowStart(t *testing.T) {
	repository := &dispatcherRepositoryFake{}
	dispatcher := testDispatcher(repository, mocks.NewClient(t))
	if err := dispatcher.deliver(context.Background(), state.Command{RunID: "run", Command: "start", Status: "cancel_requested"}); err != nil {
		t.Fatal(err)
	}
	if err := dispatcher.deliverDevice(context.Background(), state.DeviceCommand{JobID: "job", Command: "start", Status: "cancel_requested"}); err != nil {
		t.Fatal(err)
	}
	if len(repository.finishCalls) != 1 || len(repository.deviceFailures) != 1 {
		t.Fatalf("run finishes=%v device failures=%v", repository.finishCalls, repository.deviceFailures)
	}
	temporalClient := mocks.NewClient(t)
	temporalClient.On("CancelWorkflow", mock.Anything, "run-workflow", "").Return(serviceerror.NewNotFound("missing")).Once()
	temporalClient.On("CancelWorkflow", mock.Anything, "device-workflow", "").Return(serviceerror.NewNotFound("missing")).Once()
	dispatcher.Client = temporalClient
	if err := dispatcher.deliver(context.Background(), state.Command{RunID: "run-2", Command: "cancel", WorkflowID: "run-workflow"}); err != nil {
		t.Fatal(err)
	}
	if err := dispatcher.deliverDevice(context.Background(), state.DeviceCommand{JobID: "job-2", Command: "cancel", WorkflowID: "device-workflow"}); err != nil {
		t.Fatal(err)
	}
	if len(repository.finishCalls) != 2 || len(repository.deviceFailures) != 2 {
		t.Fatalf("run finishes=%v device failures=%v", repository.finishCalls, repository.deviceFailures)
	}
}

func TestDispatcherTickDeliversBothOutboxes(t *testing.T) {
	repository := &dispatcherRepositoryFake{organizations: []string{"org"}, commands: []state.Command{{ID: 1, RunID: "run", Command: "start", WorkflowID: "run-workflow", WorkflowName: WorkflowNameV2}}, deviceCommands: []state.DeviceCommand{{ID: 2, JobID: "job", Command: "start", WorkflowID: "device-workflow", WorkflowName: DeviceHTTPWorkflowNameV2}}}
	temporalClient := mocks.NewClient(t)
	temporalClient.On("ExecuteWorkflow", mock.Anything, mock.Anything, WorkflowNameV2, RunInput{OrganizationID: "org", RunID: "run"}).Return(nil, nil).Once()
	temporalClient.On("ExecuteWorkflow", mock.Anything, mock.Anything, DeviceHTTPWorkflowNameV2, DeviceInput{OrganizationID: "org", JobID: "job"}).Return(nil, nil).Once()
	if err := testDispatcher(repository, temporalClient).Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(repository.delivered) != 1 || repository.delivered[0] != 1 || len(repository.deviceDelivered) != 1 || repository.deviceDelivered[0] != 2 {
		t.Fatalf("delivered=%v device=%v", repository.delivered, repository.deviceDelivered)
	}
}

func TestDispatcherRecoversAfterWorkflowStartBeforeOutboxAcknowledgement(t *testing.T) {
	repository := &dispatcherRepositoryFake{
		organizations: []string{"org"},
		commands:      []state.Command{{ID: 1, RunID: "run", Command: "start", WorkflowID: "run-workflow", WorkflowName: WorkflowNameV2}},
		deliveredErr:  errors.New("database unavailable after workflow start"),
	}
	temporalClient := mocks.NewClient(t)
	temporalClient.On("ExecuteWorkflow", mock.Anything, mock.Anything, WorkflowNameV2, RunInput{OrganizationID: "org", RunID: "run"}).Return(nil, nil).Once()
	dispatcher := testDispatcher(repository, temporalClient)
	if err := dispatcher.Tick(context.Background()); !errors.Is(err, repository.deliveredErr) {
		t.Fatalf("first tick error = %v", err)
	}
	if len(repository.delivered) != 0 {
		t.Fatalf("outbox was acknowledged despite failed commit: %v", repository.delivered)
	}

	// Redelivery observes the stable Temporal workflow ID and only repairs the
	// missing outbox acknowledgement; it cannot create a second workflow.
	repository.deliveredErr = nil
	temporalClient.On("ExecuteWorkflow", mock.Anything, mock.Anything, WorkflowNameV2, RunInput{OrganizationID: "org", RunID: "run"}).Return(nil, serviceerror.NewWorkflowExecutionAlreadyStarted("duplicate", "request", "run")).Once()
	if err := dispatcher.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(repository.delivered) != 1 || repository.delivered[0] != 1 {
		t.Fatalf("repaired delivery = %v", repository.delivered)
	}
}

func workflowDescription(status enums.WorkflowExecutionStatus) *workflowservice.DescribeWorkflowExecutionResponse {
	return &workflowservice.DescribeWorkflowExecutionResponse{WorkflowExecutionInfo: &workflowpb.WorkflowExecutionInfo{Status: status}}
}

func TestDispatcherReconcilesClosedRunsAndDeviceJobs(t *testing.T) {
	repository := &dispatcherRepositoryFake{organizations: []string{"org"}, activeRuns: []state.Run{{ID: "running", WorkflowID: "wf-running"}, {ID: "canceled", WorkflowID: "wf-canceled"}, {ID: "failed", WorkflowID: "wf-failed"}, {ID: "missing", WorkflowID: "wf-missing"}}, activeJobs: []state.DeviceJob{{ID: "job-running", WorkflowID: "job-wf-running"}, {ID: "job-canceled", WorkflowID: "job-wf-canceled"}, {ID: "job-failed", WorkflowID: "job-wf-failed"}}}
	temporalClient := mocks.NewClient(t)
	temporalClient.On("DescribeWorkflowExecution", mock.Anything, "wf-running", "").Return(workflowDescription(enums.WORKFLOW_EXECUTION_STATUS_RUNNING), nil).Once()
	temporalClient.On("DescribeWorkflowExecution", mock.Anything, "wf-canceled", "").Return(workflowDescription(enums.WORKFLOW_EXECUTION_STATUS_CANCELED), nil).Once()
	temporalClient.On("DescribeWorkflowExecution", mock.Anything, "wf-failed", "").Return(workflowDescription(enums.WORKFLOW_EXECUTION_STATUS_FAILED), nil).Once()
	temporalClient.On("DescribeWorkflowExecution", mock.Anything, "wf-missing", "").Return(nil, serviceerror.NewNotFound("missing")).Once()
	temporalClient.On("DescribeWorkflowExecution", mock.Anything, "job-wf-running", "").Return(workflowDescription(enums.WORKFLOW_EXECUTION_STATUS_RUNNING), nil).Once()
	temporalClient.On("DescribeWorkflowExecution", mock.Anything, "job-wf-canceled", "").Return(workflowDescription(enums.WORKFLOW_EXECUTION_STATUS_CANCELED), nil).Once()
	temporalClient.On("DescribeWorkflowExecution", mock.Anything, "job-wf-failed", "").Return(workflowDescription(enums.WORKFLOW_EXECUTION_STATUS_FAILED), nil).Once()
	if err := testDispatcher(repository, temporalClient).Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(repository.finishCalls) != 2 || repository.finishCalls[0].status != "canceled" || repository.finishCalls[1].status != "failed" {
		t.Fatalf("run reconciliation=%v", repository.finishCalls)
	}
	if len(repository.deviceFailures) != 2 || repository.deviceFailures[0].status != "canceled" || repository.deviceFailures[1].status != "failed" {
		t.Fatalf("device reconciliation=%v", repository.deviceFailures)
	}
}

func TestDispatcherPropagatesRepositoryFailuresAndServeStops(t *testing.T) {
	want := errors.New("database unavailable")
	if err := testDispatcher(&dispatcherRepositoryFake{organizationErr: want}, mocks.NewClient(t)).Tick(context.Background()); !errors.Is(err, want) {
		t.Fatalf("tick error=%v", err)
	}
	if err := testDispatcher(&dispatcherRepositoryFake{organizationErr: want}, mocks.NewClient(t)).Reconcile(context.Background()); !errors.Is(err, want) {
		t.Fatalf("reconcile error=%v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	dispatcher := testDispatcher(&dispatcherRepositoryFake{organizations: []string{}}, mocks.NewClient(t))
	done := make(chan struct{})
	go func() { defer close(done); dispatcher.Serve(ctx) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("dispatcher did not stop")
	}
}

func TestDispatcherRefusesToStartATenantWorkflowWithoutAnOrganization(t *testing.T) {
	// No ExecuteWorkflow expectation: the mock fails the test if one is made.
	dispatcher := testDispatcher(&dispatcherRepositoryFake{}, mocks.NewClient(t))
	if err := dispatcher.deliver(context.Background(), state.Command{RunID: "run", Command: "start", WorkflowID: "workflow", WorkflowName: WorkflowNameV3}); !errors.Is(err, state.ErrNoOrganization) {
		t.Fatal("run workflow started without a tenant:", err)
	}
	if err := dispatcher.deliverDevice(context.Background(), state.DeviceCommand{JobID: "job", Command: "start", WorkflowID: "workflow", WorkflowName: DeviceHTTPWorkflowNameV2}); !errors.Is(err, state.ErrNoOrganization) {
		t.Fatal("device workflow started without a tenant:", err)
	}
}

func TestLegacyWorkflowStepsBelongToTheBootstrapOrganizationEvenWhenStrict(t *testing.T) {
	state.RequireOrganization(true)
	t.Cleanup(func() { state.RequireOrganization(false) })
	if got := state.OrganizationID(tenant(context.Background(), "")); got != state.BootstrapOrganizationID {
		t.Fatal("a pre-tenancy step lost its organization:", got)
	}
	if got := state.OrganizationID(tenant(context.Background(), "org-1")); got != "org-1" {
		t.Fatal(got)
	}
	if got := state.OrganizationID(legacyTenant(state.WithOrganization(context.Background(), "org-2"))); got != "org-2" {
		t.Fatal("a V2 wrapper's organization was replaced:", got)
	}
	if got := state.OrganizationID(legacyTenant(context.Background())); got != state.BootstrapOrganizationID {
		t.Fatal(got)
	}
}
