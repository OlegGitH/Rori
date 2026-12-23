package openai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OlegGitH/Rori/internal/model"
)

// Local servers implement a subset of the Responses API. Sending anything else
// risks an error, for example reasoning for a model that cannot reason.
func TestLocalServerReceivesOnlyPortableFields(t *testing.T) {
	accepted := map[string]bool{"model": true, "instructions": true, "input": true, "tools": true, "text": true, "store": true, "max_output_tokens": true, "parallel_tool_calls": true}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		for field := range body {
			if !accepted[field] {
				t.Errorf("sent %q to a local server", field)
			}
		}
		if string(body["store"]) != "false" || string(body["model"]) != `"qwen3:8b"` || body["text"] == nil {
			t.Errorf("unexpected request %s", body)
		}
		_ = json.NewEncoder(w).Encode(model.Response{Status: "completed", Output: []json.RawMessage{outputText("ok")}})
	}))
	defer server.Close()
	client, err := NewLocal("local", "qwen3:8b", server.URL+"/v1/responses")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = client.Respond(context.Background(), model.Request{ReasoningEffort: "high", Format: &model.Format{}, Input: []json.RawMessage{model.Message("user", "hi")}}); err != nil {
		t.Fatal(err)
	}
}

func TestLocalServerAddress(t *testing.T) {
	for _, endpoint := range []string{"", "local-model:11434", "ftp://local-model/v1/responses", "http://user:secret@local-model/v1/responses", "http://local-model:11434", "http://local-model:11434/v1/chat/completions"} {
		if _, err := NewLocal("local", "m", endpoint); err == nil {
			t.Errorf("accepted %q", endpoint)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no such model", http.StatusNotFound) }))
	defer server.Close()
	client, _ := NewLocal("local", "m", server.URL+"/v1/responses")
	if _, err := client.Respond(context.Background(), model.Request{}); err == nil || strings.Contains(strings.ToLower(err.Error()), "openai") {
		t.Errorf("a local failure must not be blamed on OpenAI: %v", err)
	}
}
