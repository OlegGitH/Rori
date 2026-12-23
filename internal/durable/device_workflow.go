package durable

import (
	"time"

	"github.com/OlegGitH/Rori/internal/device"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const DeviceWorkflowName = "DeviceJobV1"
const DeviceHTTPWorkflowName = "DeviceJobHTTPV1"
const DeviceWorkflowNameV2 = "DeviceJobV2"
const DeviceHTTPWorkflowNameV2 = "DeviceJobHTTPV2"

type DeviceInput struct{ OrganizationID, JobID string }

type DeviceFinishSpec struct {
	OrganizationID string
	JobID          string
	Status         string
	Reason         string
	Receipt        *device.SignedReceipt
}

// DeviceJobV1 keeps orchestration in the central queue and sends only the
// capability-bounded execution activity to the selected device queue.
func DeviceJobV1(ctx workflow.Context, jobID string) (string, error) {
	return deviceJob(ctx, DeviceInput{JobID: jobID}, "PrepareDeviceJob")
}
func DeviceJobV2(ctx workflow.Context, input DeviceInput) (string, error) {
	return deviceJob(ctx, input, "PrepareDeviceJobV2")
}
func deviceJob(ctx workflow.Context, input DeviceInput, prepareActivity string) (string, error) {
	jobID := input.JobID
	centralQueue := workflow.GetInfo(ctx).TaskQueueName
	centralOptions := workflow.ActivityOptions{
		TaskQueue:           centralQueue,
		StartToCloseTimeout: time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumInterval: 20 * time.Second},
	}
	central := workflow.WithActivityOptions(ctx, centralOptions)
	var spec device.JobSpec
	prepareInput := any(jobID)
	if prepareActivity == "PrepareDeviceJobV2" {
		prepareInput = input
	}
	err := workflow.ExecuteActivity(central, prepareActivity, prepareInput).Get(central, &spec)
	var receipt device.SignedReceipt
	if err == nil {
		deviceOptions := workflow.ActivityOptions{
			TaskQueue:              spec.TaskQueue,
			StartToCloseTimeout:    time.Duration(spec.TimeoutSeconds) * time.Second,
			ScheduleToStartTimeout: 30 * 24 * time.Hour,
			HeartbeatTimeout:       20 * time.Second,
			RetryPolicy:            &temporal.RetryPolicy{MaximumAttempts: 1},
		}
		deviceContext := workflow.WithActivityOptions(ctx, deviceOptions)
		err = workflow.ExecuteActivity(deviceContext, "ExecuteDeviceJob", spec).Get(deviceContext, &receipt)
	}
	status, reason := "completed", ""
	var saved *device.SignedReceipt
	if err == nil {
		saved = &receipt
	} else {
		status, reason = "failed", err.Error()
	}
	if temporal.IsCanceledError(err) || ctx.Err() != nil {
		status, reason = "canceled", "canceled by user"
	}
	finishContext, _ := workflow.NewDisconnectedContext(ctx)
	finishContext = workflow.WithActivityOptions(finishContext, centralOptions)
	if finishErr := workflow.ExecuteActivity(finishContext, "FinalizeDeviceJob", DeviceFinishSpec{OrganizationID: input.OrganizationID, JobID: jobID, Status: status, Reason: reason, Receipt: saved}).Get(finishContext, nil); finishErr != nil {
		return "", finishErr
	}
	return jobID, nil
}

// DeviceJobHTTPV1 retains durable orchestration in Temporal while the resident
// computer agent communicates only with the central HTTPS API.
func DeviceJobHTTPV1(ctx workflow.Context, jobID string) (string, error) {
	return deviceJobHTTP(ctx, DeviceInput{JobID: jobID}, "PrepareDeviceJob", "WaitForHTTPDeviceJob")
}
func DeviceJobHTTPV2(ctx workflow.Context, input DeviceInput) (string, error) {
	return deviceJobHTTP(ctx, input, "PrepareDeviceJobV2", "WaitForHTTPDeviceJobV2")
}
func deviceJobHTTP(ctx workflow.Context, input DeviceInput, prepareActivity, waitActivity string) (string, error) {
	jobID := input.JobID
	centralQueue := workflow.GetInfo(ctx).TaskQueueName
	prepareOptions := workflow.ActivityOptions{
		TaskQueue: centralQueue, StartToCloseTimeout: time.Minute,
		RetryPolicy: &temporal.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumInterval: 20 * time.Second},
	}
	prepareContext := workflow.WithActivityOptions(ctx, prepareOptions)
	var spec device.JobSpec
	prepareInput := any(jobID)
	if prepareActivity == "PrepareDeviceJobV2" {
		prepareInput = input
	}
	err := workflow.ExecuteActivity(prepareContext, prepareActivity, prepareInput).Get(prepareContext, &spec)
	if err == nil {
		waitOptions := workflow.ActivityOptions{
			TaskQueue: centralQueue, StartToCloseTimeout: 24 * time.Hour, HeartbeatTimeout: 15 * time.Second,
			RetryPolicy: &temporal.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumInterval: 30 * time.Second},
		}
		waitContext := workflow.WithActivityOptions(ctx, waitOptions)
		var status string
		waitInput := any(jobID)
		if waitActivity == "WaitForHTTPDeviceJobV2" {
			waitInput = input
		}
		err = workflow.ExecuteActivity(waitContext, waitActivity, waitInput).Get(waitContext, &status)
		if err == nil {
			return jobID, nil
		}
	}
	status, reason := "failed", err.Error()
	if temporal.IsCanceledError(err) || ctx.Err() != nil {
		status, reason = "canceled", "canceled by user"
	}
	finishContext, _ := workflow.NewDisconnectedContext(ctx)
	finishContext = workflow.WithActivityOptions(finishContext, prepareOptions)
	if finishErr := workflow.ExecuteActivity(finishContext, "FinalizeDeviceJob", DeviceFinishSpec{OrganizationID: input.OrganizationID, JobID: jobID, Status: status, Reason: reason}).Get(finishContext, nil); finishErr != nil {
		return "", finishErr
	}
	return jobID, nil
}
