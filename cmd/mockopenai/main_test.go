package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMockResponsesAPI(t *testing.T) {
	server := httptest.NewServer(newHandler(0))
	defer server.Close()

	response, err := http.Get(server.URL + "/healthz")
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("health = %v, %v", response, err)
	}
	_ = response.Body.Close()

	call := func(t *testing.T, authorization, body string) (int, map[string]any) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, server.URL+"/v1/responses", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
		result, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer result.Body.Close()
		payload := map[string]any{}
		if err = json.NewDecoder(result.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		return result.StatusCode, payload
	}

	if status, _ := call(t, "", `{}`); status != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d", status)
	}
	if status, _ := call(t, "Bearer test", `{`); status != http.StatusBadRequest {
		t.Fatalf("malformed status = %d", status)
	}

	status, initial := call(t, "Bearer test", `{"instructions":"executive","input":[]}`)
	if status != http.StatusOK || initial["status"] != "completed" {
		t.Fatalf("initial response = %d %#v", status, initial)
	}
	encoded, _ := json.Marshal(initial["output"])
	if !bytes.Contains(encoded, []byte(`"type":"reasoning"`)) || !bytes.Contains(encoded, []byte(`"name":"delegate_research"`)) {
		t.Fatalf("initial output = %s", encoded)
	}

	_, specialist := call(t, "Bearer test", `{"instructions":"You are a Research specialist","input":[],"text":{"format":"json"}}`)
	encoded, _ = json.Marshal(specialist["output"])
	if !bytes.Contains(encoded, []byte("Deterministic specialist report completed")) {
		t.Fatalf("specialist output = %s", encoded)
	}
	_, critic := call(t, "Bearer test", `{"instructions":"You are the Critic","input":[],"text":{"format":"json"}}`)
	encoded, _ = json.Marshal(critic["output"])
	if !bytes.Contains(encoded, []byte("Deterministic critic report completed")) {
		t.Fatalf("critic output = %s", encoded)
	}
	_, final := call(t, "Bearer test", `{"instructions":"executive","input":[{"type":"function_call_output"}]}`)
	encoded, _ = json.Marshal(final["output"])
	if !bytes.Contains(encoded, []byte("completed after the backend restart")) {
		t.Fatalf("final output = %s", encoded)
	}
}

func TestMockHelpers(t *testing.T) {
	t.Setenv("MOCK_VALUE", "configured")
	if got := value("MOCK_VALUE", "fallback"); got != "configured" {
		t.Fatal(got)
	}
	t.Setenv("MOCK_VALUE", "")
	if got := value("MOCK_VALUE", "fallback"); got != "fallback" {
		t.Fatal(got)
	}
	input := []json.RawMessage{json.RawMessage(`not-json`), json.RawMessage(`{"type":"function_call_output"}`)}
	if !hasToolOutput(input) || hasToolOutput([]json.RawMessage{json.RawMessage(`{"type":"message"}`)}) {
		t.Fatal("tool output detection failed")
	}
	encoded, err := json.Marshal(message("done"))
	if err != nil || !bytes.Contains(encoded, []byte(`"text":"done"`)) {
		t.Fatalf("message = %s, %v", encoded, err)
	}
}
