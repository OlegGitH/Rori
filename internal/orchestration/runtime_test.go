package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/OlegGitH/Rori/internal/domain"
	"github.com/OlegGitH/Rori/internal/memory"
	"github.com/OlegGitH/Rori/internal/model"
)

type clientFunc func(context.Context, model.Request) (model.Response, error)

func (f clientFunc) Respond(ctx context.Context, r model.Request) (model.Response, error) {
	return f(ctx, r)
}

func textResponse(text string) model.Response {
	data, _ := json.Marshal(map[string]any{"type": "message", "content": []any{map[string]string{"type": "output_text", "text": text}}})
	return model.Response{Status: "completed", Output: []json.RawMessage{data}}
}

func callResponse(id, name, args string) model.Response {
	data, _ := json.Marshal(map[string]string{"type": "function_call", "call_id": id, "name": name, "arguments": args})
	return model.Response{Status: "completed", Output: []json.RawMessage{data}}
}

const validArgs = `{"objective":"Investigate stores","context":"Supplied context","success_criteria":["Explain risks"],"project_id":""}`
const validReport = `{"summary":"A report","findings":[],"evidence":[],"uncertainties":[],"follow_ups":[]}`

func TestWorkerFailuresLeaveFailedJobsAndNoPartialHistory(t *testing.T) {
	for _, tc := range []struct {
		name     string
		response model.Response
		err      error
	}{
		{"provider error", model.Response{}, errors.New("provider unavailable")},
		{"malformed report", textResponse(`{"summary":"partial"}`), nil},
		{"empty summary", textResponse(`{"summary":" ","findings":[],"evidence":[],"uncertainties":[],"follow_ups":[]}`), nil},
		{"unknown field", textResponse(strings.TrimSuffix(validReport, "}") + `,"extra":true}`), nil},
		{"trailing JSON", textResponse(validReport + `{}`), nil},
		{"unauthorized tool", callResponse("bad", "shell", `{"command":"echo hello"}`), nil},
		{"refusal", model.Response{Output: []json.RawMessage{json.RawMessage(`{"type":"message","content":[{"type":"refusal","refusal":"Unavailable"}]}`)}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := clientFunc(func(ctx context.Context, req model.Request) (model.Response, error) {
				calls++
				if calls == 1 {
					return callResponse("c1", "delegate_research", validArgs), nil
				}
				return tc.response, tc.err
			})
			jobs := memory.NewJobs()
			session := &Session{history: []json.RawMessage{model.Message("user", "earlier"), model.Message("assistant", "previous answer")}}
			_, err := New(client, jobs, nil).Chat(context.Background(), session, "new question")
			if err == nil {
				t.Fatal("expected failure")
			}
			all := jobs.List()
			if len(all) != 1 || all[0].Status != domain.Failed || all[0].Error == "" || all[0].Result != nil {
				t.Fatalf("bad failed jobs: %+v", all)
			}
			if len(session.history) != 2 {
				t.Fatal("partial conversation committed")
			}
			if calls != 2 {
				t.Fatalf("unexpected continuation: %d calls", calls)
			}
		})
	}
}

func TestInvalidDelegationCanBeCorrected(t *testing.T) {
	for _, tc := range []struct{ name, args string }{
		{"unknown_tool", validArgs},
		{"delegate_research", `{"objective":""}`},
		{"delegate_research", validArgs + `{}`},
		{"delegate_engineering", `{"objective":"Do it","success_criteria":[]}`},
	} {
		calls := 0
		client := clientFunc(func(ctx context.Context, req model.Request) (model.Response, error) {
			calls++
			if calls == 1 {
				return callResponse("c1", tc.name, tc.args), nil
			}
			last := req.Input[len(req.Input)-1]
			if !strings.Contains(string(last), "error") {
				t.Errorf("no tool error returned: %s", last)
			}
			return textResponse("Please provide a concrete objective."), nil
		})
		jobs := memory.NewJobs()
		if _, err := New(client, jobs, nil).Chat(context.Background(), &Session{}, "question"); err != nil {
			t.Fatal(err)
		}
		if len(jobs.List()) != 0 {
			t.Error("invalid call created a job")
		}
	}
}

func TestRunBudgets(t *testing.T) {
	t.Run("manager turns", func(t *testing.T) {
		calls := 0
		client := clientFunc(func(ctx context.Context, req model.Request) (model.Response, error) {
			calls++
			if calls == maxManagerTurns && len(req.Tools) != 0 {
				t.Error("last turn should require synthesis")
			}
			return callResponse(fmt.Sprint(calls), "unknown", validArgs), nil
		})
		_, err := New(client, memory.NewJobs(), nil).Chat(context.Background(), &Session{}, "question")
		if !errors.Is(err, ErrBudget) || calls != maxManagerTurns {
			t.Fatalf("calls %d, error %v", calls, err)
		}
	})
	t.Run("jobs include automatic reviews", func(t *testing.T) {
		managerCalls := 0
		client := clientFunc(func(ctx context.Context, req model.Request) (model.Response, error) {
			if req.Format != nil {
				return textResponse(validReport), nil
			}
			managerCalls++
			if len(req.Tools) == 0 {
				return textResponse("Partial result; remaining work needs another turn."), nil
			}
			return callResponse(fmt.Sprint(managerCalls), "delegate_engineering", validArgs), nil
		})
		jobs := memory.NewJobs()
		_, err := New(client, jobs, nil).Chat(context.Background(), &Session{}, "question")
		if err != nil {
			t.Fatal(err)
		}
		if len(jobs.List()) != maxJobsPerRun {
			t.Fatalf("got %d jobs", len(jobs.List()))
		}
		if managerCalls != 7 {
			t.Fatalf("got %d manager calls", managerCalls)
		}
	})
}

func TestCancellationMarksRunningJobFailed(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	client := clientFunc(func(ctx context.Context, req model.Request) (model.Response, error) {
		calls++
		if calls == 1 {
			return callResponse("c1", "delegate_engineering", validArgs), nil
		}
		cancel()
		return model.Response{}, ctx.Err()
	})
	jobs := memory.NewJobs()
	_, err := New(client, jobs, nil).Chat(ctx, &Session{}, "question")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if got := jobs.List(); len(got) != 1 || got[0].Status != domain.Failed {
		t.Fatalf("jobs %+v", got)
	}
}

func TestConversationWindowAndInputValidation(t *testing.T) {
	calls := 0
	client := clientFunc(func(ctx context.Context, req model.Request) (model.Response, error) {
		calls++
		if len(req.Input) > maxHistoryTurns*2+1 {
			t.Error("unbounded conversation history")
		}
		return textResponse("answer"), nil
	})
	runtime := New(client, memory.NewJobs(), nil)
	session := &Session{}
	for _, input := range []string{"  ", strings.Repeat("x", MaxMessageBytes+1)} {
		if _, err := runtime.Chat(context.Background(), session, input); err == nil {
			t.Error("invalid message accepted")
		}
	}
	if calls != 0 {
		t.Error("invalid input reached the model")
	}
	for i := 0; i < 15; i++ {
		if _, err := runtime.Chat(context.Background(), session, fmt.Sprint(i)); err != nil {
			t.Fatal(err)
		}
	}
	if len(session.history) != maxHistoryTurns*2 || !strings.Contains(string(session.history[0]), `"3"`) {
		t.Fatalf("unexpected retained history: %s", session.history[0])
	}
}
