package model

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func raw(value string) json.RawMessage { return json.RawMessage(value) }

func TestResponseParseExtractsTextCallsAndIgnoresReasoning(t *testing.T) {
	response := Response{Output: []json.RawMessage{
		raw(`{"type":"reasoning","summary":[{"text":"private"}]}`),
		raw(`{"type":"message","content":[{"type":"output_text","text":"  first "},{"type":"metadata","text":"ignored"}]}`),
		raw(`{"type":"function_call","call_id":"call-1","name":"delegate_research","arguments":"{\"objective\":\"test\"}"}`),
		raw(`{"type":"message","content":[{"type":"output_text","text":"second  "}]}`),
	}}
	text, calls, err := response.Parse()
	if err != nil {
		t.Fatal(err)
	}
	if text != "first second" {
		t.Fatalf("text = %q", text)
	}
	if len(calls) != 1 || calls[0].ID != "call-1" || calls[0].Name != "delegate_research" {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestResponseParseRejectsUnsafeOrMalformedOutput(t *testing.T) {
	tests := []struct {
		name     string
		output   []json.RawMessage
		contains string
	}{
		{"malformed JSON", []json.RawMessage{raw(`{`)}, "unexpected"},
		{"unsupported item", []json.RawMessage{raw(`{"type":"image"}`)}, "unsupported"},
		{"missing call id", []json.RawMessage{raw(`{"type":"function_call","name":"tool","arguments":"{}"}`)}, "invalid"},
		{"missing call name", []json.RawMessage{raw(`{"type":"function_call","call_id":"one","arguments":"{}"}`)}, "invalid"},
		{"duplicate call", []json.RawMessage{raw(`{"type":"function_call","call_id":"one","name":"tool","arguments":"{}"}`), raw(`{"type":"function_call","call_id":"one","name":"tool","arguments":"{}"}`)}, "duplicate"},
		{"refusal", []json.RawMessage{raw(`{"type":"message","content":[{"type":"refusal","text":"no"}]}`)}, "refused"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text, calls, err := (Response{Output: tt.output}).Parse()
			if err == nil || !strings.Contains(err.Error(), tt.contains) {
				t.Fatalf("parse = %q, %+v, %v", text, calls, err)
			}
			if text != "" || calls != nil {
				t.Fatalf("partial output leaked: %q %+v", text, calls)
			}
		})
	}
}

func TestMessageAndToolOutputContracts(t *testing.T) {
	var message map[string]string
	if err := json.Unmarshal(Message("user", "hello"), &message); err != nil {
		t.Fatal(err)
	}
	if message["role"] != "user" || message["content"] != "hello" {
		t.Fatalf("message = %#v", message)
	}
	var output map[string]string
	if err := json.Unmarshal(ToolOutput("call-7", `{"ok":true}`), &output); err != nil {
		t.Fatal(err)
	}
	if output["type"] != "function_call_output" || output["call_id"] != "call-7" || output["output"] != `{"ok":true}` {
		t.Fatalf("tool output = %#v", output)
	}
}

func TestItemsDecodeCanonicalTranscript(t *testing.T) {
	items, err := Items([]json.RawMessage{
		Message("user", "hi"),
		AssistantText("hello"),
		raw(`{"type":"message","content":[{"type":"output_text","text":"a"},{"type":"output_text","text":"b"}]}`),
		FunctionCall("c1", "tool", `{"x":1}`, map[string]string{"thought_signature": "s", "name": "ignored"}),
		ToolOutput("c1", "ok"),
		raw(`{"type":"reasoning","encrypted_content":"x"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if items[0].Role != "user" || items[1].Role != "assistant" || items[2].Text != "ab" || items[2].Role != "assistant" {
		t.Fatalf("messages=%+v", items[:3])
	}
	if items[3].Name != "tool" || items[3].Raw["thought_signature"] != "s" || items[4].Output != "ok" || items[5].Type != "reasoning" {
		t.Fatalf("calls=%+v", items[3:])
	}
	if _, err := Items([]json.RawMessage{raw(`{"type":"function_call","name":"x"}`)}); err == nil {
		t.Fatal("incomplete function call accepted")
	}
	if kept := WithoutReasoning([]json.RawMessage{Message("user", "x"), raw(`{"type":"reasoning"}`)}); len(kept) != 1 {
		t.Fatalf("kept=%s", kept)
	}
}

func TestLimitAndExhaustionClassification(t *testing.T) {
	if !LimitExceeded(ErrOutputLimit) || !LimitExceeded(ErrContextOverflow) || LimitExceeded(errors.New("other")) || Exhausted(errors.New("other")) {
		t.Fatal("sentinel classification is wrong")
	}
}
