package api

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/OlegGitH/Rori/internal/durable"
	enums "go.temporal.io/api/enums/v1"
	taskqueue "go.temporal.io/api/taskqueue/v1"
)

// Polling is an observation of available task consumers, not a process
// heartbeat or a guarantee that a queued activity can complete successfully.
const pollFreshness = 90 * time.Second

type workerPresence struct {
	Workflow, Activity int
	LastPoll           *time.Time
	Observed           bool
}

func (s *Server) observeWorkerPresence(ctx context.Context) (workerPresence, error) {
	var presence workerPresence
	if s.Temporal == nil {
		return presence, errors.New("worker observation unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	queue := s.TaskQueue
	if queue == "" {
		queue = durable.TaskQueue
	}
	for _, kind := range []enums.TaskQueueType{enums.TASK_QUEUE_TYPE_WORKFLOW, enums.TASK_QUEUE_TYPE_ACTIVITY} {
		response, err := s.Temporal.DescribeTaskQueue(ctx, queue, kind)
		if err != nil {
			return workerPresence{}, err // Never turn a partial observation into success.
		}
		count, latest := freshPollers(response.GetPollers(), time.Now())
		if latest != nil && (presence.LastPoll == nil || latest.After(*presence.LastPoll)) {
			presence.LastPoll = latest
		}
		if kind == enums.TASK_QUEUE_TYPE_WORKFLOW {
			presence.Workflow = count
		} else {
			presence.Activity = count
		}
	}
	presence.Observed = true
	return presence, nil
}

func freshPollers(pollers []*taskqueue.PollerInfo, now time.Time) (int, *time.Time) {
	count := 0
	var latest *time.Time
	for _, poller := range pollers {
		stamp := poller.GetLastAccessTime()
		if stamp == nil || stamp.CheckValid() != nil {
			continue
		}
		at := stamp.AsTime()
		if at.After(now) { // Future observations must not extend freshness.
			continue
		}
		if latest == nil || at.After(*latest) {
			value := at
			latest = &value
		}
		if now.Sub(at) <= pollFreshness {
			count++
		}
	}
	return count, latest
}

func workerReadiness(presence workerPresence, now time.Time) ReadinessCheck {
	check := ReadinessCheck{Key: "worker", Label: "Worker polling", Status: "attention", Action: "/docs/operator-guide", ActionLabel: "Check workers"}
	switch {
	case !presence.Observed:
		check.Detail = "Temporal worker polling could not be checked. Worker availability is unknown; model observations do not prove it."
	case presence.Workflow > 0 && presence.Activity > 0:
		check.Status = "ok"
		check.Detail = fmt.Sprintf("%d workflow and %d activity poller(s) observed within 90 seconds. This confirms recent polling, not execution capacity or task success.", presence.Workflow, presence.Activity)
	default:
		check.Detail = fmt.Sprintf("%d workflow and %d activity poller(s) observed within 90 seconds. Workers may be busy, stopped or polling another queue; inspect Temporal before assuming work can progress.", presence.Workflow, presence.Activity)
		if presence.LastPoll != nil {
			check.Detail += " Latest observed poll: " + roundDuration(now.Sub(*presence.LastPoll)) + " ago."
		}
	}
	return check
}
