package device

import (
	"context"
	"crypto/ed25519"
	"errors"
	"strings"
	"testing"

	"go.temporal.io/sdk/testsuite"
)

func TestExecuteDeviceJobReportsStartedAndReturnsSignedReceipt(t *testing.T) {
	_, private, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	spec := JobSpec{JobID: "job-1", DeviceID: "device-1", Action: "system.info", TimeoutSeconds: 5}
	started := false
	activities := &Activities{
		Executor: &Executor{DeviceID: spec.DeviceID, Workspace: t.TempDir(), PrivateKey: private},
		Started: func(_ context.Context, got JobSpec) error {
			started = got.JobID == spec.JobID
			return nil
		},
	}
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestActivityEnvironment()
	env.RegisterActivity(activities)
	encoded, err := env.ExecuteActivity(activities.ExecuteDeviceJob, spec)
	if err != nil {
		t.Fatal(err)
	}
	var receipt SignedReceipt
	if err = encoded.Get(&receipt); err != nil {
		t.Fatal(err)
	}
	if !started {
		t.Fatal("started hook was not called")
	}
	if _, err = Verify(private.Public().(ed25519.PublicKey), receipt); err != nil {
		t.Fatalf("receipt signature = %v", err)
	}
}

func TestExecuteDeviceJobStopsWhenStartedHookFails(t *testing.T) {
	want := errors.New("start rejected")
	activities := &Activities{Started: func(context.Context, JobSpec) error { return want }}
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestActivityEnvironment()
	env.RegisterActivity(activities)
	_, err := env.ExecuteActivity(activities.ExecuteDeviceJob, JobSpec{JobID: "job-1"})
	if err == nil || !strings.Contains(err.Error(), want.Error()) {
		t.Fatalf("activity error = %v", err)
	}
}
