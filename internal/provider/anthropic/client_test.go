package anthropic

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/OlegGitH/Rori/internal/model"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRespondUsesWorkspaceAndStructuredOutput(t *testing.T) {
	var workspace string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		workspace = r.Header.Get("anthropic-workspace-id")
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil || body["output_config"] == nil {
			t.Error("structured output missing")
		}
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","stop_reason":"end_turn","content":[{"type":"text","text":"{\"summary\":\"ok\"}"}],"usage":{"input_tokens":12,"output_tokens":5}}`))
	}))
	defer server.Close()
	client, err := NewEndpoint("secret-key", "claude-test", server.URL, "wrkspc_test")
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Respond(context.Background(), model.Request{Instructions: "review", Input: []json.RawMessage{model.Message("user", "work")}, Format: &model.Format{Schema: map[string]any{"type": "object"}}})
	if err != nil {
		t.Fatal(err)
	}
	text, calls, err := response.Parse()
	if err != nil || text != `{"summary":"ok"}` || len(calls) != 0 || workspace != "wrkspc_test" {
		t.Fatalf("response/workspace = %#v %q %v", response, workspace, err)
	}
}

// A transcript produced by any provider is replayed as alternating Messages
// API turns, and a tool_use response becomes a canonical function call.
func TestRespondTranslatesToolTranscriptAndCalls(t *testing.T) {
	var body struct {
		Tools    []map[string]any `json:"tools"`
		Messages []struct {
			Role    string           `json:"role"`
			Content []map[string]any `json:"content"`
		} `json:"messages"`
		OutputConfig any `json:"output_config"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		_, _ = w.Write([]byte(`{"id":"msg_2","stop_reason":"tool_use","content":[{"type":"text","text":"Reading."},{"type":"tool_use","id":"toolu_1","name":"device_read_file","input":{"device_id":"DEV-1","path":"go.mod","max_bytes":0}}],"usage":{"input_tokens":30,"output_tokens":9}}`))
	}))
	defer server.Close()
	client, err := NewEndpoint("key", "claude-test", server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	input := []json.RawMessage{
		model.Message("user", "job"),
		json.RawMessage(`{"type":"reasoning","encrypted_content":"private"}`),
		model.FunctionCall("call:1", "list_devices", `{}`, map[string]string{"thought_signature": "sig"}),
		model.ToolOutput("call:1", `{"devices":[]}`),
		model.AssistantText("No devices yet."),
		model.Message("user", "continue"),
	}
	tools := []model.Tool{{Type: "function", Name: "device_read_file", Description: "read", Parameters: map[string]any{"type": "object"}}}
	response, err := client.Respond(context.Background(), model.Request{Instructions: "work", Input: input, Tools: tools})
	if err != nil {
		t.Fatal(err)
	}
	if len(body.Tools) != 1 || body.Tools[0]["input_schema"] == nil || body.OutputConfig != nil {
		t.Fatalf("tools=%v output_config=%v", body.Tools, body.OutputConfig)
	}
	roles := []string{}
	for _, message := range body.Messages {
		roles = append(roles, message.Role)
	}
	if strings.Join(roles, ",") != "user,assistant,user,assistant,user" {
		t.Fatalf("roles=%v", roles)
	}
	if body.Messages[1].Content[0]["type"] != "tool_use" || body.Messages[1].Content[0]["id"] != "call_1" || body.Messages[2].Content[0]["tool_use_id"] != "call_1" {
		t.Fatalf("tool turn=%v / %v", body.Messages[1].Content, body.Messages[2].Content)
	}
	text, calls, err := response.Parse()
	if err != nil || text != "Reading." || len(calls) != 1 || calls[0].ID != "toolu_1" || !strings.Contains(calls[0].Arguments, `"path":"go.mod"`) {
		t.Fatalf("text=%q calls=%+v err=%v", text, calls, err)
	}
}

func TestRespondReportsOutputLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"msg_3","stop_reason":"max_tokens","content":[{"type":"text","text":"partial"}]}`))
	}))
	defer server.Close()
	client, _ := NewEndpoint("key", "claude-test", server.URL, "")
	_, err := client.Respond(context.Background(), model.Request{Input: []json.RawMessage{model.Message("user", "x")}})
	if !errors.Is(err, model.ErrOutputLimit) || !model.LimitExceeded(err) {
		t.Fatalf("err=%v", err)
	}
}
