package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/domain"
	"github.com/OlegGitH/Rori/internal/memory"
	"github.com/OlegGitH/Rori/internal/model"
	"github.com/OlegGitH/Rori/internal/orchestration"
)

func outputText(value string) json.RawMessage {
	data, _ := json.Marshal(map[string]any{"type": "message", "role": "assistant", "status": "completed", "content": []any{map[string]any{"type": "output_text", "text": value, "annotations": []any{}}}})
	return data
}

func TestHTTPDelegationLoop(t *testing.T) {
	for _, tc := range []struct {
		tool     string
		role     domain.Role
		reviewed bool
	}{
		{"delegate_research", domain.Research, true},
		{"delegate_engineering", domain.Engineering, true},
		{"review_work", domain.Critic, false},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			workerReport := `{"summary":"Prefer PostgreSQL initially.","findings":["Transactional state fits tables."],"evidence":["Unverified model knowledge."],"uncertainties":["Workload is not measured."],"follow_ups":["Benchmark the actual queries."]}`
			criticReport := `{"summary":"Recommendation is provisional.","findings":["No workload benchmark supports this yet."],"evidence":[],"uncertainties":["Expected query shapes."],"follow_ups":["Measure before finalizing."]}`
			toolArgs := `{"objective":"Compare primary memory stores","context":"private-context-marker","success_criteria":["Explain uncertainty"],"project_id":"paro"}`
			call, _ := json.Marshal(map[string]any{"type": "function_call", "id": "fc_1", "call_id": "call_1", "name": tc.tool, "arguments": toolArgs, "status": "completed"})
			reasoning := json.RawMessage(`{"type":"reasoning","id":"rs_1","summary":[],"encrypted_content":"opaque-reasoning"}`)
			responses := [][]json.RawMessage{{reasoning, call}, {outputText(workerReport)}}
			if tc.reviewed {
				responses = append(responses, []json.RawMessage{outputText(criticReport)})
			}
			responses = append(responses, []json.RawMessage{outputText("Use PostgreSQL initially; benchmark the workload before finalizing.")}, []json.RawMessage{outputText("We recommended PostgreSQL provisionally.")})
			received := make(chan map[string]json.RawMessage, 10)
			var count atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/responses" || r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer test-key" {
					t.Error("unexpected HTTP request or authorization")
				}
				var req map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
				}
				received <- req
				idx := int(count.Add(1)) - 1
				if idx >= len(responses) {
					http.Error(w, "unexpected request", 500)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(model.Response{ID: fmt.Sprintf("resp_%d", idx), Status: "completed", Output: responses[idx], Usage: model.Usage{InputTokens: 25, OutputTokens: 15}})
			}))
			defer server.Close()
			client, _ := New("test-key", "test-model")
			client.endpoint = server.URL + "/v1/responses"
			client.http = server.Client()
			jobs := memory.NewJobs()
			var trace bytes.Buffer
			runtime := orchestration.New(client, jobs, slog.New(slog.NewJSONHandler(&trace, nil)))
			session := &orchestration.Session{}
			answer, err := runtime.Chat(context.Background(), session, "Investigate PostgreSQL versus a graph DB.")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(answer, "benchmark") {
				t.Fatalf("unexpected answer: %s", answer)
			}
			if _, err := runtime.Chat(context.Background(), session, "What did we decide?"); err != nil {
				t.Fatal(err)
			}
			if int(count.Load()) != len(responses) {
				t.Fatalf("got %d requests", count.Load())
			}
			requests := make([]map[string]json.RawMessage, len(responses))
			for i := range requests {
				requests[i] = <-received
			}
			for _, req := range requests {
				if string(req["store"]) != "false" || string(req["parallel_tool_calls"]) != "false" {
					t.Error("unexpected request controls")
				}
				if string(req["model"]) != `"test-model"` {
					t.Error("model selection was lost")
				}
				if !bytes.Contains(req["include"], []byte("reasoning.encrypted_content")) {
					t.Error("missing stateless reasoning support")
				}
			}
			var tools []model.Tool
			if err := json.Unmarshal(requests[0]["tools"], &tools); err != nil {
				t.Fatal(err)
			}
			if len(tools) != 3 || !tools[0].Strict {
				t.Fatal("manager tool schema is missing")
			}
			if _, ok := requests[1]["tools"]; ok {
				t.Error("specialist received executable tools")
			}
			if !bytes.Contains(requests[1]["text"], []byte(`"json_schema"`)) {
				t.Error("specialist output was not structured")
			}
			var workerInput []struct {
				Content string `json:"content"`
			}
			_ = json.Unmarshal(requests[1]["input"], &workerInput)
			var assignment domain.Job
			_ = json.Unmarshal([]byte(workerInput[0].Content), &assignment)
			if assignment.AssignedRole != tc.role || assignment.Status != domain.Running || len(assignment.AllowedTools) != 0 || assignment.ProjectID != "paro" {
				t.Fatalf("bad assignment: %+v", assignment)
			}
			finalInput := requests[len(requests)-2]["input"]
			for _, required := range []string{"opaque-reasoning", "function_call_output", "call_1", "Prefer PostgreSQL initially."} {
				if !bytes.Contains(finalInput, []byte(required)) {
					t.Errorf("missing replay item %q", required)
				}
			}
			allJobs := jobs.List()
			wantJobs := 1
			if tc.reviewed {
				wantJobs = 2
				if !bytes.Contains(finalInput, []byte("Recommendation is provisional.")) {
					t.Error("critic report not passed back to manager")
				}
				if !bytes.Contains(requests[2]["input"], []byte("Prefer PostgreSQL initially.")) {
					t.Error("critic did not receive original work")
				}
			}
			if len(allJobs) != wantJobs {
				t.Fatalf("got %d jobs", len(allJobs))
			}
			for _, job := range allJobs {
				if job.Status != domain.Completed || job.Result == nil {
					t.Errorf("unfinished job: %+v", job)
				}
			}
			if tc.reviewed && allJobs[1].ParentJobID != allJobs[0].ID {
				t.Error("critic is not linked to original job")
			}
			if !bytes.Contains(requests[len(requests)-1]["input"], []byte(answer)) {
				t.Error("conversation history was not retained")
			}
			if strings.Contains(trace.String(), "private-context-marker") {
				t.Error("trace leaked job content")
			}
			if !strings.Contains(trace.String(), "model.finished") || !strings.Contains(trace.String(), "job.status") {
				t.Error("missing trace events")
			}
		})
	}
}

func TestResponseFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"authentication", 401, `{"error":{"message":"do not expose raw body"}}`, "HTTP 401"},
		{"rate limit", 429, `{}`, "HTTP 429"},
		{"server", 500, `{}`, "HTTP 500"},
		{"invalid JSON", 200, `no`, "decode OpenAI response"},
		{"truncated", 200, `{"status":"incomplete","output":[]}`, `"incomplete"`},
		{"empty", 200, `{"status":"completed","output":[]}`, "no output"},
		{"oversized", 200, strings.Repeat("x", (4<<20)+1), "exceeds 4 MiB"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Request-ID", "req_test")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			client, _ := New("test-key", "test-model")
			client.endpoint = server.URL
			_, err := client.Respond(context.Background(), model.Request{Input: []json.RawMessage{model.Message("user", "hi")}})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
			if strings.Contains(err.Error(), "do not expose") {
				t.Error("raw provider error leaked")
			}
		})
	}
}

func TestOutputBudgetIncludesReasoningHeadroom(t *testing.T) {
	tests := map[string]int{
		"": 4096, "low": 4096, "medium": 8192, "high": 6144, "xhigh": 8192, "max": 8192,
	}
	for effort, want := range tests {
		if got := outputBudget(effort); got != want {
			t.Errorf("outputBudget(%q) = %d, want %d", effort, got, want)
		}
	}
}

func TestRequestCancellation(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-release }))
	defer server.Close()
	defer close(release)
	client, _ := New("test-key", "test-model")
	client.endpoint = server.URL
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := client.Respond(ctx, model.Request{Input: []json.RawMessage{model.Message("user", "hi")}})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
}

// Function calls replayed from another provider lose provider-private fields;
// Responses API items pass through unchanged.
func TestPortableInputStripsForeignContinuityFields(t *testing.T) {
	native := json.RawMessage(`{"type":"function_call","id":"fc_1","call_id":"call_1","name":"x","arguments":"{}","status":"completed"}`)
	foreign := model.FunctionCall("call_2", "y", "{}", map[string]string{"thought_signature": "sig"})
	reasoning := json.RawMessage(`{"type":"reasoning","encrypted_content":"x"}`)
	out := portableInput([]json.RawMessage{native, foreign, reasoning})
	var first, second map[string]any
	_ = json.Unmarshal(out[0], &first)
	_ = json.Unmarshal(out[1], &second)
	if first["id"] != "fc_1" || first["status"] != "completed" || second["thought_signature"] != nil || second["call_id"] != "call_2" || string(out[2]) != string(reasoning) {
		t.Fatalf("portable input=%s", out)
	}
}

func TestIncompleteOutputIsReportedAsLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"resp","status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[]}`))
	}))
	defer server.Close()
	client, err := NewEndpoint("key", "model", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Respond(context.Background(), model.Request{Input: []json.RawMessage{model.Message("user", "x")}})
	if !errors.Is(err, model.ErrOutputLimit) {
		t.Fatalf("err=%v", err)
	}
}

func TestParallelToolCallsFollowRequest(t *testing.T) {
	var flags []any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		flags = append(flags, body["parallel_tool_calls"])
		_, _ = w.Write([]byte(`{"id":"resp","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}]}`))
	}))
	defer server.Close()
	client, err := NewEndpoint("key", "model", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	tools := []model.Tool{{Type: "function", Name: "x", Parameters: map[string]any{"type": "object"}}}
	for _, request := range []model.Request{{Tools: tools, ParallelToolCalls: true}, {Tools: tools}, {ParallelToolCalls: true}} {
		request.Input = []json.RawMessage{model.Message("user", "x")}
		if _, err = client.Respond(context.Background(), request); err != nil {
			t.Fatal(err)
		}
	}
	if fmt.Sprint(flags) != "[true false false]" {
		t.Fatalf("parallel_tool_calls=%v", flags)
	}
}
