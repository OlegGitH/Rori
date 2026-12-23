package perplexity

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OlegGitH/Rori/internal/model"
)

func TestRespondUsesExplicitWebSearchCapability(t *testing.T) {
	var request map[string]json.RawMessage
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/agent" || r.Header.Get("Authorization") != "Bearer pplx-key" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(`{"id":"resp_1","status":"completed","output":[{"type":"search_results","results":[{"url":"https://example.com"}]},{"type":"message","content":[{"type":"output_text","text":"{\"summary\":\"ok\"}"}]}],"usage":{"input_tokens":10,"output_tokens":4}}`))
	}))
	defer server.Close()
	client, err := NewEndpoint("pplx-key", "openai/test", server.URL+"/v1")
	if err != nil {
		t.Fatal(err)
	}
	client.http = server.Client()
	response, err := client.Respond(context.Background(), model.Request{
		Instructions: "research", Input: []json.RawMessage{model.Message("user", "latest")},
		ProviderTools: []string{"perplexity.web_search"}, Format: &model.Format{Type: "json_schema", Name: "report", Schema: map[string]any{"type": "object"}, Strict: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	text, calls, err := response.Parse()
	if err != nil || text != `{"summary":"ok"}` || len(calls) != 0 {
		t.Fatalf("parsed response = %q %#v %v", text, calls, err)
	}
	if len(request["tools"]) == 0 || len(request["text"]) == 0 || string(request["store"]) != "false" {
		t.Fatalf("missing guarded request controls: %#v", request)
	}
}

func TestRespondRejectsUnknownProviderCapability(t *testing.T) {
	client, err := NewEndpoint("pplx-key", "openai/test", "https://api.perplexity.ai/v1/agent")
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Respond(context.Background(), model.Request{ProviderTools: []string{"perplexity.code_execution"}})
	if err == nil {
		t.Fatal("unknown provider capability was accepted")
	}
}
