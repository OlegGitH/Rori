package device

import (
	"context"
	"time"

	"go.temporal.io/sdk/activity"
)

type Activities struct {
	Executor *Executor
	Started  func(context.Context, JobSpec) error
}

func (a *Activities) ExecuteDeviceJob(ctx context.Context, spec JobSpec) (SignedReceipt, error) {
	if a.Started != nil {
		if err := a.Started(ctx, spec); err != nil {
			return SignedReceipt{}, err
		}
	}
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				activity.RecordHeartbeat(ctx, spec.JobID)
			case <-done:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
	defer close(done)
	activity.RecordHeartbeat(ctx, spec.JobID)
	return a.Executor.Execute(ctx, spec)
}
