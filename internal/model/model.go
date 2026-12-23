// Package model defines the boundary between the runtime and the model provider.
package model

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

type Tool struct {
	Type        string         `json:"type"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
	Strict      bool           `json:"strict"`
}

type Format struct {
	Type   string         `json:"type"`
	Name   string         `json:"name"`
	Schema map[string]any `json:"schema"`
	Strict bool           `json:"strict"`
}

type Request struct {
	RequestID    string `json:"request_id,omitempty"`
	Instructions string
	Input        []json.RawMessage
	Tools        []Tool
	// ProviderTools are externally executed, provider-owned capabilities. They
	// are separate from Rori function tools so an adapter cannot silently
	// turn a model credential into additional authority.
	ProviderTools   []string `json:"provider_tools,omitempty"`
	Format          *Format
	ReasoningEffort string
	// ParallelToolCalls lets the model request several function calls in one
	// response. Resumable runs execute such calls concurrently or in order.
	ParallelToolCalls bool `json:"parallel_tool_calls,omitempty"`
}

type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type Response struct {
	ID     string            `json:"id"`
	Status string            `json:"status"`
	Output []json.RawMessage `json:"output"`
	Usage  Usage             `json:"usage"`
}

type Client interface {
	Respond(context.Context, Request) (Response, error)
}

// ErrContextOverflow and ErrOutputLimit identify a request that the provider
// cannot complete at its current size. Neither is retried verbatim: the
// runtime saves a context checkpoint and continues with a smaller request.
var (
	ErrContextOverflow = errors.New("model context window exceeded")
	ErrOutputLimit     = errors.New("model output token limit exceeded")
)

// LimitExceeded reports whether a provider failure means the request must be
// reduced rather than retried unchanged.
func LimitExceeded(err error) bool {
	if errors.Is(err, ErrContextOverflow) || errors.Is(err, ErrOutputLimit) {
		return true
	}
	var classified interface{ ContextOverflow() bool }
	return errors.As(err, &classified) && classified.ContextOverflow()
}

// Exhausted reports a provider failure caused by exhausted credits or quota.
// Retrying the same credential cannot succeed until an operator intervenes.
func Exhausted(err error) bool {
	var classified interface{ Exhausted() bool }
	return errors.As(err, &classified) && classified.Exhausted()
}

type Call struct {
	ID        string `json:"call_id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// Parse keeps opaque output (including reasoning items) in Response.Output for
// replay while extracting only the text and calls understood by this runtime.
func (r Response) Parse() (string, []Call, error) {
	var result strings.Builder
	var calls []Call
	seen := map[string]bool{}
	for _, raw := range r.Output {
		var item struct {
			Type string `json:"type"`
			Call
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		}
		if err := json.Unmarshal(raw, &item); err != nil {
			return "", nil, err
		}
		switch item.Type {
		case "function_call":
			if item.ID == "" || item.Name == "" || seen[item.ID] {
				return "", nil, errors.New("invalid or duplicate function call")
			}
			seen[item.ID] = true
			calls = append(calls, item.Call)
		case "message":
			for _, content := range item.Content {
				if content.Type == "refusal" {
					return "", nil, errors.New("model refused the request")
				}
				if content.Type == "output_text" {
					result.WriteString(content.Text)
				}
			}
		case "reasoning", "search_results", "fetch_url_results":
			// Preserve provider reasoning and evidence acquisition records in the
			// durable checkpoint. They are not executable calls and are not mixed
			// into the answer text.
		default:
			return "", nil, errors.New("model returned an unsupported output item")
		}
	}
	return strings.TrimSpace(result.String()), calls, nil
}

func Message(role, content string) json.RawMessage {
	data, _ := json.Marshal(map[string]string{"role": role, "content": content})
	return data
}

func ToolOutput(id, output string) json.RawMessage {
	data, _ := json.Marshal(map[string]string{"type": "function_call_output", "call_id": id, "output": output})
	return data
}

// AssistantText is the canonical assistant output item produced by adapters
// that do not natively return Responses API items.
func AssistantText(text string) json.RawMessage {
	data, _ := json.Marshal(map[string]any{"type": "message", "role": "assistant", "content": []any{map[string]string{"type": "output_text", "text": text}}})
	return data
}

// FunctionCall is the canonical function-call output item. Extra carries
// provider continuity data (for example a Gemini thought signature) that only
// the producing adapter interprets.
func FunctionCall(id, name, arguments string, extra map[string]string) json.RawMessage {
	item := map[string]string{"type": "function_call", "call_id": id, "name": name, "arguments": arguments}
	for key, value := range extra {
		if _, reserved := item[key]; !reserved && value != "" {
			item[key] = value
		}
	}
	data, _ := json.Marshal(item)
	return data
}

// Item is the provider-neutral view of one transcript entry. Every adapter
// translates the same persisted transcript, so a job can continue on another
// provider after failover.
type Item struct {
	Type      string
	Role      string
	Text      string
	CallID    string
	Name      string
	Arguments string
	Output    string
	Raw       map[string]any
}

// Items decodes canonical input entries. Reasoning and provider evidence
// records are returned with their Type so an adapter can skip what it cannot
// replay.
func Items(input []json.RawMessage) ([]Item, error) {
	result := make([]Item, 0, len(input))
	for _, raw := range input {
		var fields map[string]any
		if err := json.Unmarshal(raw, &fields); err != nil {
			return nil, err
		}
		item := Item{Raw: fields}
		item.Type, _ = fields["type"].(string)
		item.Role, _ = fields["role"].(string)
		switch item.Type {
		case "", "message":
			item.Type = "message"
			if item.Role == "" {
				item.Role = "assistant"
			}
			switch content := fields["content"].(type) {
			case string:
				item.Text = content
			case []any:
				var text strings.Builder
				for _, part := range content {
					if block, ok := part.(map[string]any); ok {
						if value, ok := block["text"].(string); ok {
							text.WriteString(value)
						}
					}
				}
				item.Text = text.String()
			}
		case "function_call":
			item.CallID, _ = fields["call_id"].(string)
			item.Name, _ = fields["name"].(string)
			item.Arguments, _ = fields["arguments"].(string)
			if item.CallID == "" || item.Name == "" {
				return nil, errors.New("function call item is incomplete")
			}
		case "function_call_output":
			item.CallID, _ = fields["call_id"].(string)
			item.Output, _ = fields["output"].(string)
			if item.CallID == "" {
				return nil, errors.New("function call output item is incomplete")
			}
		}
		result = append(result, item)
	}
	return result, nil
}

// WithoutReasoning removes provider-private reasoning items. They are bound to
// the model that produced them and must not be replayed to a fallback model.
func WithoutReasoning(input []json.RawMessage) []json.RawMessage {
	result := make([]json.RawMessage, 0, len(input))
	for _, raw := range input {
		var item struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &item) == nil && item.Type == "reasoning" {
			continue
		}
		result = append(result, raw)
	}
	return result
}
