package durable

import (
	"context"
	"errors"
	"testing"

	"github.com/OlegGitH/Rori/internal/steward"
	"github.com/stretchr/testify/mock"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/mocks"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
)

// The steward runs a cycle per interval, tolerates a failed cycle, and
// continues as a new execution after a day of cycles.
func TestModelStewardCyclesAndContinuesAsNew(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterActivity(&Activities{})
	calls := 0
	env.OnActivity("StewardCycle", mock.Anything, "org").Return(func(context.Context, string) (steward.Result, error) {
		calls++
		if calls >= 2 && calls <= 4 {
			return steward.Result{}, errors.New("database unavailable")
		}
		return steward.Result{}, nil
	})
	env.ExecuteWorkflow(ModelStewardV1, "org")
	var continued *workflow.ContinueAsNewError
	if err := env.GetWorkflowError(); !errors.As(err, &continued) || continued.WorkflowType.Name != StewardWorkflowName {
		t.Fatalf("err=%v", err)
	}
	// The second cycle fails all three attempts and is skipped.
	if calls != stewardCyclesPerRun+2 {
		t.Fatalf("cycle calls=%d", calls)
	}
}

// The dispatcher starts one steward per organization and checks again only
// after the ensure interval; an already running steward is not an error.
func TestDispatcherEnsuresOneStewardPerOrganization(t *testing.T) {
	repository := &dispatcherRepositoryFake{organizations: []string{"org-a", "org-b"}}
	temporalClient := mocks.NewClient(t)
	temporalClient.On("ExecuteWorkflow", mock.Anything, mock.MatchedBy(func(options client.StartWorkflowOptions) bool {
		return options.ID == "jarvis/model-steward/org-a"
	}), StewardWorkflowName, "org-a").Return(nil, nil).Once()
	temporalClient.On("ExecuteWorkflow", mock.Anything, mock.MatchedBy(func(options client.StartWorkflowOptions) bool {
		return options.ID == "jarvis/model-steward/org-b"
	}), StewardWorkflowName, "org-b").Return(nil, serviceerror.NewWorkflowExecutionAlreadyStarted("running", "request", "run")).Once()
	dispatcher := testDispatcher(repository, temporalClient)
	dispatcher.Steward = true
	for range 3 {
		if err := dispatcher.Reconcile(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	temporalClient.AssertExpectations(t)
}
