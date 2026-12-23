package orchestration

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/OlegGitH/Rori/internal/agents"
	"github.com/OlegGitH/Rori/internal/domain"
	"github.com/OlegGitH/Rori/internal/model"
)

const (
	MaxMessageBytes = 32 << 10
	maxManagerTurns = 8
	maxJobsPerRun   = 12 // Includes automatic critic jobs.
	maxHistoryTurns = 12
)

var ErrBudget = errors.New("run budget exhausted")

type JobStore interface {
	Save(context.Context, domain.Job) error
}

type Runtime struct {
	client model.Client
	jobs   JobStore
	log    *slog.Logger
}

func New(client model.Client, jobs JobStore, logger *slog.Logger) *Runtime {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Runtime{client: client, jobs: jobs, log: logger}
}

// Session contains conversation memory only. Domain jobs live in JobStore.
// A failed run never commits a partial conversation turn.
type Session struct {
	mu      sync.Mutex
	history []json.RawMessage
}

type run struct {
	id      string
	jobs    int
	runtime *Runtime
}

func (r *Runtime) Chat(ctx context.Context, session *Session, message string) (answer string, err error) {
	message = strings.TrimSpace(message)
	if message == "" {
		return "", errors.New("message must not be empty")
	}
	if len(message) > MaxMessageBytes {
		return "", errors.New("message exceeds 32 KiB")
	}
	if session == nil {
		return "", errors.New("session is required")
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	state := &run{id: newID(), runtime: r}
	started := time.Now()
	r.log.Info("run.started", "run_id", state.id)
	defer func() {
		status := "completed"
		if err != nil {
			status = "failed"
		}
		r.log.Info("run.finished", "run_id", state.id, "status", status, "jobs", state.jobs, "duration_ms", time.Since(started).Milliseconds())
	}()
	input := append([]json.RawMessage(nil), session.history...)
	input = append(input, model.Message("user", message))
	seenCalls := map[string]bool{}
	for turn := 0; turn < maxManagerTurns; turn++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		req := model.Request{Instructions: agents.Executive, Input: input, Tools: agents.Tools()}
		if turn == maxManagerTurns-1 || state.jobs == maxJobsPerRun {
			req.Tools = nil
			req.Instructions += "\nThe run's tool budget is exhausted. Synthesize the available results now and explicitly identify any incomplete work."
		}
		response, err := state.respond(ctx, "jarvis", "", req)
		if err != nil {
			return "", err
		}
		text, calls, err := response.Parse()
		if err != nil {
			return "", err
		}
		// Replay all response items, including opaque reasoning, in original order.
		input = append(input, response.Output...)
		if len(calls) == 0 {
			if text == "" {
				return "", errors.New("Rori returned an empty answer")
			}
			session.history = append(session.history, model.Message("user", message), model.Message("assistant", text))
			if len(session.history) > maxHistoryTurns*2 {
				session.history = append([]json.RawMessage(nil), session.history[len(session.history)-maxHistoryTurns*2:]...)
			}
			return text, nil
		}
		if len(req.Tools) == 0 {
			return "", ErrBudget
		}
		for _, call := range calls {
			if seenCalls[call.ID] {
				return "", errors.New("model repeated a function call ID")
			}
			seenCalls[call.ID] = true
			output, err := state.delegate(ctx, call)
			if err != nil {
				return "", err
			}
			input = append(input, model.ToolOutput(call.ID, output))
		}
	}
	return "", ErrBudget
}

type jobArgs struct {
	Objective       string   `json:"objective"`
	Context         string   `json:"context"`
	SuccessCriteria []string `json:"success_criteria"`
	ProjectID       string   `json:"project_id"`
}

func (a jobArgs) validate() error {
	if strings.TrimSpace(a.Objective) == "" || len(a.Objective) > 8192 {
		return errors.New("objective must contain 1-8192 bytes")
	}
	if len(a.Context) > 64<<10 {
		return errors.New("context exceeds 64 KiB")
	}
	if len(a.ProjectID) > 256 {
		return errors.New("project ID exceeds 256 bytes")
	}
	if len(a.SuccessCriteria) == 0 || len(a.SuccessCriteria) > 16 {
		return errors.New("provide 1-16 success criteria")
	}
	for _, criterion := range a.SuccessCriteria {
		if strings.TrimSpace(criterion) == "" || len(criterion) > 2048 {
			return errors.New("each success criterion must contain 1-2048 bytes")
		}
	}
	return nil
}

type delegation struct {
	JobID       string         `json:"job_id"`
	Report      *domain.Report `json:"report"`
	ReviewJobID string         `json:"review_job_id,omitempty"`
	Review      *domain.Report `json:"review,omitempty"`
}

func (s *run) delegate(ctx context.Context, call model.Call) (string, error) {
	var role domain.Role
	switch call.Name {
	case "delegate_research":
		role = domain.Research
	case "delegate_engineering":
		role = domain.Engineering
	case "review_work":
		role = domain.Critic
	default:
		return toolError("unknown tool; use only the advertised tools"), nil
	}
	var args jobArgs
	if err := decodeStrict(call.Arguments, &args); err != nil {
		return toolError("invalid job arguments: " + err.Error()), nil
	}
	if err := args.validate(); err != nil {
		return toolError(err.Error()), nil
	}
	needed := 2
	if role == domain.Critic {
		needed = 1
	}
	if s.jobs+needed > maxJobsPerRun {
		return "", ErrBudget
	}
	job, err := s.execute(ctx, role, args, "")
	if err != nil {
		return "", err
	}
	result := delegation{JobID: job.ID, Report: job.Result}
	if role != domain.Critic {
		// The reviewer sees the original assignment and exact result, independent
		// of anything Rori chooses to relay.
		contextJSON, err := json.Marshal(job)
		if err != nil {
			return "", err
		}
		reviewArgs := jobArgs{
			Objective: "Review the supplied job result against its original objective and success criteria.",
			Context:   string(contextJSON), ProjectID: args.ProjectID,
			SuccessCriteria: []string{"Identify unsupported claims and unmet success criteria", "Explain material risks and concrete corrections"},
		}
		review, err := s.execute(ctx, domain.Critic, reviewArgs, job.ID)
		if err != nil {
			return "", err
		}
		result.ReviewJobID, result.Review = review.ID, review.Result
	}
	data, err := json.Marshal(result)
	return string(data), err
}

func (s *run) execute(ctx context.Context, role domain.Role, args jobArgs, parentID string) (job domain.Job, err error) {
	if err := ctx.Err(); err != nil {
		return job, err
	}
	instructions, err := agents.Instructions(role)
	if err != nil {
		return job, err
	}
	s.jobs++
	now := time.Now().UTC()
	job = domain.Job{ID: newID(), RunID: s.id, ParentJobID: parentID, ProjectID: args.ProjectID,
		Objective: args.Objective, Context: args.Context, SuccessCriteria: args.SuccessCriteria,
		AssignedRole: role, Status: domain.Planned, Priority: 0, AllowedTools: []string{}, CreatedAt: now, UpdatedAt: now}
	if err := s.runtime.jobs.Save(ctx, job); err != nil {
		return job, err
	}
	for _, status := range []domain.JobStatus{domain.Queued, domain.Running} {
		if err := s.transition(ctx, &job, status); err != nil {
			return job, err
		}
	}
	defer func() {
		if err != nil && job.Status == domain.Running {
			job.Error = err.Error()
			job.Result = nil
			// Persist failure even if the model call timed out or was canceled.
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			err = errors.Join(err, s.transition(cleanup, &job, domain.Failed))
		}
	}()
	data, err := json.Marshal(job)
	if err != nil {
		return job, err
	}
	response, err := s.respond(ctx, string(role), job.ID, model.Request{
		Instructions: instructions, Input: []json.RawMessage{model.Message("user", string(data))}, Format: agents.ReportFormat(),
	})
	if err != nil {
		return job, err
	}
	text, calls, err := response.Parse()
	if err != nil {
		return job, err
	}
	if len(calls) != 0 {
		return job, errors.New("specialist attempted a tool call without permission")
	}
	var report domain.Report
	if err := decodeStrict(text, &report); err != nil {
		return job, fmt.Errorf("invalid %s report: %w", role, err)
	}
	if err := report.Validate(); err != nil {
		return job, fmt.Errorf("invalid %s report: %w", role, err)
	}
	job.Result = &report
	err = s.transition(ctx, &job, domain.Completed)
	return job, err
}

func (s *run) transition(ctx context.Context, job *domain.Job, next domain.JobStatus) error {
	updated := *job
	if err := updated.Transition(next); err != nil {
		return err
	}
	if err := s.runtime.jobs.Save(ctx, updated); err != nil {
		return err
	}
	*job = updated
	s.runtime.log.Info("job.status", "run_id", s.id, "job_id", job.ID, "parent_job_id", job.ParentJobID, "role", job.AssignedRole, "status", next)
	return nil
}

func (s *run) respond(ctx context.Context, role, jobID string, req model.Request) (model.Response, error) {
	started := time.Now()
	s.runtime.log.Info("model.started", "run_id", s.id, "job_id", jobID, "role", role)
	response, err := s.runtime.client.Respond(ctx, req)
	status := "completed"
	if err != nil {
		status = "failed"
	}
	s.runtime.log.Info("model.finished", "run_id", s.id, "job_id", jobID, "role", role, "status", status,
		"response_id", response.ID, "duration_ms", time.Since(started).Milliseconds(),
		"input_tokens", response.Usage.InputTokens, "output_tokens", response.Usage.OutputTokens)
	return response, err
}

func decodeStrict(text string, target any) error {
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("expected exactly one JSON value")
	}
	return nil
}

func toolError(message string) string {
	data, _ := json.Marshal(map[string]string{"error": message})
	return string(data)
}

func newID() string {
	var data [16]byte
	// crypto/rand.Read always fills the buffer or terminates on Go 1.25.
	_, _ = rand.Read(data[:])
	return hex.EncodeToString(data[:])
}
