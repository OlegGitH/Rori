package openai

import (
	"context"
	"encoding/json"
	"github.com/OlegGitH/Rori/internal/model"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNonReasoningModelsOmitReasoningParameters(t *testing.T) {
	for _, name := range []string{"gpt-4.1", "gpt-4.1-mini", "gpt-4.1-2025-04-14", "gpt-4o", "gpt-4o-mini", "gpt-4-turbo", "gpt-3.5-turbo"} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				if _, ok := body["reasoning"]; ok {
					t.Error("non-reasoning model received reasoning parameter")
				}
				if _, ok := body["include"]; ok {
					t.Error("non-reasoning model requested encrypted reasoning")
				}
				if string(body["model"]) != `"`+name+`"` {
					t.Error("model was changed")
				}
				if r.Header.Get("X-Client-Request-Id") != "stable-step" {
					t.Error("request correlation lost")
				}
				_ = json.NewEncoder(w).Encode(model.Response{Status: "completed", Output: []json.RawMessage{outputText("ok")}})
			}))
			defer server.Close()
			client, err := NewEndpoint("test-key", name, server.URL)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = client.Respond(context.Background(), model.Request{ReasoningEffort: "low", RequestID: "stable-step", Input: []json.RawMessage{model.Message("user", "hi")}}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestReasoningModelRetainsEffortAndEncryptedContinuity(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		var reasoning struct {
			Effort string `json:"effort"`
		}
		_ = json.Unmarshal(body["reasoning"], &reasoning)
		if reasoning.Effort != "high" {
			t.Error("reasoning effort lost")
		}
		var include []string
		_ = json.Unmarshal(body["include"], &include)
		if len(include) != 1 || include[0] != "reasoning.encrypted_content" {
			t.Error("encrypted continuity lost")
		}
		_ = json.NewEncoder(w).Encode(model.Response{Status: "completed", Output: []json.RawMessage{outputText("ok")}})
	}))
	defer server.Close()
	client, _ := NewEndpoint("test-key", "o3", server.URL)
	if _, err := client.Respond(context.Background(), model.Request{ReasoningEffort: "high", Input: []json.RawMessage{model.Message("user", "hi")}}); err != nil {
		t.Fatal(err)
	}
}
