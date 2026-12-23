package gemini

import (
	"context"
	"encoding/json"
	"github.com/OlegGitH/Rori/internal/model"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRespondUsesSchemaAndConvertsOutput(t *testing.T) {
	var apiKey, path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiKey, path = r.Header.Get("x-goog-api-key"), r.URL.Path
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Error("invalid request")
		}
		config, _ := body["generationConfig"].(map[string]any)
		if config["responseJsonSchema"] == nil {
			t.Error("response schema missing")
		}
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"responseId":"response-1","candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"{\"summary\":\"ok\"}"}]}}],"usageMetadata":{"promptTokenCount":8,"candidatesTokenCount":4}}`))
	}))
	defer server.Close()
	client, err := NewEndpoint("gemini-key", "gemini-test", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Respond(context.Background(), model.Request{Instructions: "research", Input: []json.RawMessage{model.Message("user", "work")}, Format: &model.Format{Schema: map[string]any{"type": "object"}}})
	if err != nil {
		t.Fatal(err)
	}
	text, _, err := response.Parse()
	if err != nil || text != `{"summary":"ok"}` || apiKey != "gemini-key" || path != "/models/gemini-test:generateContent" {
		t.Fatalf("response/request = %#v %q %q %v", response, apiKey, path, err)
	}
}

// Function calls keep their thought signature for the next turn, function
// responses carry the originating call name, and calls without an ID receive
// a stable generated one.
func TestRespondTranslatesFunctionCallsAndSignatures(t *testing.T) {
	var body struct {
		Contents []struct {
			Role  string           `json:"role"`
			Parts []map[string]any `json:"parts"`
		} `json:"contents"`
		Tools            []map[string][]map[string]any `json:"tools"`
		GenerationConfig map[string]any                `json:"generationConfig"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		_, _ = w.Write([]byte(`{"responseId":"r-2","candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"hidden","thought":true},{"functionCall":{"name":"device_list_files","args":{"device_id":"DEV-1","path":"."}},"thoughtSignature":"sig-2"}]}}]}`))
	}))
	defer server.Close()
	client, err := NewEndpoint("key", "gemini-test", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	input := []json.RawMessage{
		model.Message("user", "job"),
		model.FunctionCall("call-1", "list_devices", `{}`, map[string]string{"thought_signature": "sig-1"}),
		model.ToolOutput("call-1", `{"devices":[]}`),
	}
	tools := []model.Tool{{Type: "function", Name: "device_list_files", Parameters: map[string]any{"type": "object", "additionalProperties": false}}}
	response, err := client.Respond(context.Background(), model.Request{Instructions: "work", Input: input, Tools: tools})
	if err != nil {
		t.Fatal(err)
	}
	if len(body.Contents) != 3 || body.Contents[1].Role != "model" || body.Contents[1].Parts[0]["thoughtSignature"] != "sig-1" {
		t.Fatalf("contents=%+v", body.Contents)
	}
	if response := body.Contents[2].Parts[0]["functionResponse"].(map[string]any); response["name"] != "list_devices" {
		t.Fatalf("function response=%v", response)
	}
	if body.Tools[0]["functionDeclarations"][0]["parametersJsonSchema"] == nil || body.GenerationConfig["responseJsonSchema"] != nil {
		t.Fatalf("tools=%v config=%v", body.Tools, body.GenerationConfig)
	}
	text, calls, err := response.Parse()
	if err != nil || text != "" || len(calls) != 1 || !strings.HasPrefix(calls[0].ID, "call_") {
		t.Fatalf("text=%q calls=%+v err=%v", text, calls, err)
	}
	items, _ := model.Items(response.Output)
	if items[0].Raw["thought_signature"] != "sig-2" {
		t.Fatalf("signature was not preserved: %v", items[0].Raw)
	}
}

func TestRespondRejectsOrphanFunctionOutput(t *testing.T) {
	client, _ := NewEndpoint("key", "gemini-test", "http://127.0.0.1:1")
	_, err := client.Respond(context.Background(), model.Request{Input: []json.RawMessage{model.Message("user", "x"), model.ToolOutput("unknown", "{}")}})
	if err == nil || !strings.Contains(err.Error(), "does not follow its call") {
		t.Fatalf("err=%v", err)
	}
}
