package api

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/state"
	"github.com/stretchr/testify/mock"
	enums "go.temporal.io/api/enums/v1"
	taskqueue "go.temporal.io/api/taskqueue/v1"
	workflowservice "go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/mocks"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestFreshPollersRejectsStaleFutureAndInvalidEvidence(t *testing.T) {
	now := time.Date(2026, 10, 25, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name  string
		stamp *timestamppb.Timestamp
		want  int
	}{
		{"fresh", timestamppb.New(now.Add(-time.Second)), 1},
		{"boundary", timestamppb.New(now.Add(-pollFreshness)), 1},
		{"stale", timestamppb.New(now.Add(-pollFreshness - time.Nanosecond)), 0},
		{"future", timestamppb.New(now.Add(time.Second)), 0},
		{"missing", nil, 0},
		{"invalid", &timestamppb.Timestamp{Seconds: 253402300800}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n, _ := freshPollers([]*taskqueue.PollerInfo{nil, {LastAccessTime: tc.stamp}}, now)
			if n != tc.want {
				t.Fatalf("got %d want %d", n, tc.want)
			}
		})
	}
}

func TestWorkerPresenceChecksBothKindsAndConfiguredQueue(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		name               string
		workflow, activity bool
		fail               bool
		want               string
	}{
		{"both", true, true, false, "ok"},
		{"workflow only", true, false, false, "attention"},
		{"activity only", false, true, false, "attention"},
		{"neither", false, false, false, "attention"},
		{"partial failure", true, true, true, "attention"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &mocks.Client{}
			for _, kind := range []enums.TaskQueueType{enums.TASK_QUEUE_TYPE_WORKFLOW, enums.TASK_QUEUE_TYPE_ACTIVITY} {
				response := &workflowservice.DescribeTaskQueueResponse{}
				fresh := tc.workflow
				if kind == enums.TASK_QUEUE_TYPE_ACTIVITY {
					fresh = tc.activity
				}
				if fresh {
					response.Pollers = []*taskqueue.PollerInfo{{Identity: "worker", LastAccessTime: timestamppb.New(now.Add(-time.Second))}}
				}
				var err error
				if tc.fail && kind == enums.TASK_QUEUE_TYPE_ACTIVITY {
					err = errors.New("private Temporal connection detail")
				}
				client.On("DescribeTaskQueue", mock.MatchedBy(func(ctx context.Context) bool {
					deadline, ok := ctx.Deadline()
					return ok && time.Until(deadline) <= 2*time.Second
				}), "chosen", kind).Return(response, err).Once()
			}
			presence, err := (&Server{Temporal: client, TaskQueue: "chosen"}).observeWorkerPresence(t.Context())
			if (err != nil) != tc.fail {
				t.Fatal(err)
			}
			check := workerReadiness(presence, now)
			if check.Status != tc.want || strings.Contains(check.Detail, "private") {
				t.Fatalf("check %+v", check)
			}
			client.AssertExpectations(t)
		})
	}
}

func TestModelObservationsNeverProveWorkerAvailability(t *testing.T) {
	now := time.Now()
	daily := 25.0
	result := buildReadiness(state.ReadinessFacts{LastStewardCycle: &now}, state.BudgetStatus{Settings: state.BudgetSettings{DailyUSD: &daily}}, map[string]bool{"openai": true}, now)
	if statusOf(result, "worker") != "attention" || statusOf(result, "providers") != "attention" || result.Status == "ready" {
		t.Fatalf("unverified facts became ready: %+v", result)
	}
	presence, err := (&Server{}).observeWorkerPresence(t.Context())
	if err == nil || presence.Observed {
		t.Fatal("nil client reported an observation")
	}
}

func TestWorkerPresencePropagatesCancellation(t *testing.T) {
	client := &mocks.Client{}
	client.On("DescribeTaskQueue", mock.Anything, mock.Anything, enums.TASK_QUEUE_TYPE_WORKFLOW).Return(func(ctx context.Context, _ string, _ enums.TaskQueueType) (*workflowservice.DescribeTaskQueueResponse, error) {
		return nil, ctx.Err()
	}).Once()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	presence, err := (&Server{Temporal: client}).observeWorkerPresence(ctx)
	if !errors.Is(err, context.Canceled) || presence.Observed {
		t.Fatalf("%+v %v", presence, err)
	}
}
