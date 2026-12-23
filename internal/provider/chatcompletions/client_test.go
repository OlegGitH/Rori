package chatcompletions

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OlegGitH/Rori/internal/model"
)

func TestRespondConvertsCompatibleCompletion(t *testing.T) {
	var request map[string]json.RawMessage
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gateway-key" {
			t.Error("missing bearer token")
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		_, _ = w.Write([]byte(`{"id":"gen_1","choices":[{"finish_reason":"stop","message":{"content":"{\"summary\":\"ok\"}"}}],"usage":{"prompt_tokens":9,"completion_tokens":3}}`))
	}))
	defer server.Close()
	client, err := NewEndpoint("openrouter", "gateway-key", "provider/model", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client.http = server.Client()
	response, err := client.Respond(context.Background(), model.Request{Instructions: "report", Input: []json.RawMessage{model.Message("user", "work")}, Format: &model.Format{Name: "report", Strict: true, Schema: map[string]any{"type": "object"}}})
	if err != nil {
		t.Fatal(err)
	}
	text, _, err := response.Parse()
	if err != nil || text != `{"summary":"ok"}` || response.Usage.InputTokens != 9 {
		t.Fatalf("response = %#v text=%q error=%v", response, text, err)
	}
	if len(request["response_format"]) == 0 {
		t.Fatal("structured output request is missing")
	}
	if len(request["max_completion_tokens"]) == 0 {
		t.Fatal("completion limit is missing")
	}
}

func TestRejectsToolsAndUnknownProviders(t *testing.T) {
	if _, err := NewEndpoint("custom", "key-key-key", "model", "https://example.com"); err == nil {
		t.Fatal("unapproved provider accepted")
	}
	client, err := NewEndpoint("groq", "key-key-key", "model", "https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = client.Respond(context.Background(), model.Request{ProviderTools: []string{"web_search"}}); err == nil {
		t.Fatal("provider tool accepted")
	}
}
func TestAPINexCompletionContract(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Fatal("request")
		}
		if body["model"] != "free/kimi-k3" || body["max_tokens"] != float64(4096) || body["max_completion_tokens"] != nil {
			t.Error("APINex token/model contract", body)
		}
		w.Write([]byte(`{"id":"apx-1","choices":[{"finish_reason":"stop","message":{"content":"OK"}}],"usage":{"prompt_tokens":3,"completion_tokens":1}}`))
	}))
	defer server.Close()
	client, e := NewEndpoint("apinex", "key", "free/kimi-k3", server.URL)
	if e != nil {
		t.Fatal(e)
	}
	response, e := client.Respond(t.Context(), model.Request{Instructions: "Reply OK", Input: []json.RawMessage{model.Message("user", "Test")}})
	if e != nil || response.Usage.InputTokens != 3 {
		t.Fatal(response, e)
	}
}
