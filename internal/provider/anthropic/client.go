// Package anthropic adapts Claude Messages responses to the runtime's common
// provider-neutral model boundary, including function calls declared by the
// runtime. Provider-owned tools remain unavailable through this adapter.
package anthropic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/model"
	runtimeprovider "github.com/OlegGitH/Rori/internal/provider"
)

type Client struct {
	key, model, endpoint, workspace string
	http                            *http.Client
}
type HTTPError = runtimeprovider.Error

func NewEndpoint(key, modelName, endpoint, workspace string) (*Client, error) {
	if strings.TrimSpace(key) == "" || strings.TrimSpace(modelName) == "" {
		return nil, errors.New("Anthropic key and model are required")
	}
	if endpoint == "" {
		endpoint = "https://api.anthropic.com/v1/messages"
	} else if !strings.HasSuffix(strings.TrimRight(endpoint, "/"), "/messages") {
		endpoint = strings.TrimRight(endpoint, "/") + "/messages"
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil || (u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"))) {
		return nil, errors.New("Anthropic endpoint must use HTTPS")
	}
	return &Client{key: key, model: modelName, endpoint: endpoint, workspace: workspace, http: &http.Client{Timeout: 190 * time.Second}}, nil
}

// UseTransport sends the client's requests through rt, such as the
// organization egress guard. The timeout and redirect policy are kept.
func (c *Client) UseTransport(rt http.RoundTripper) { c.http.Transport = rt }

func (c *Client) Respond(ctx context.Context, req model.Request) (model.Response, error) {
	if len(req.ProviderTools) != 0 {
		return model.Response{}, errors.New("Anthropic adapter does not permit provider tools")
	}
	messages, err := anthropicMessages(req.Input)
	if err != nil {
		return model.Response{}, err
	}
	body := map[string]any{"model": c.model, "max_tokens": 4096, "system": req.Instructions, "messages": messages}
	if len(req.Tools) != 0 {
		tools := make([]map[string]any, 0, len(req.Tools))
		for _, tool := range req.Tools {
			tools = append(tools, map[string]any{"name": tool.Name, "description": tool.Description, "input_schema": tool.Parameters})
		}
		body["tools"] = tools
	}
	if req.Format != nil {
		body["output_config"] = map[string]any{"format": map[string]any{"type": "json_schema", "schema": req.Format.Schema}}
	}
	data, err := json.Marshal(body)
	if err != nil {
		return model.Response{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(data))
	if err != nil {
		return model.Response{}, err
	}
	httpReq.Header.Set("content-type", "application/json")
	httpReq.Header.Set("x-api-key", c.key)
	httpReq.Header.Set("anthropic-version", "2023-06-01")
	if c.workspace != "" {
		httpReq.Header.Set("anthropic-workspace-id", c.workspace)
	}
	if req.RequestID != "" {
		httpReq.Header.Set("X-Client-Request-Id", req.RequestID)
	}
	resp, err := c.http.Do(httpReq)
	if err != nil {
		return model.Response{}, fmt.Errorf("Anthropic request: %w", err)
	}
	defer resp.Body.Close()
	data, err = io.ReadAll(io.LimitReader(resp.Body, 4<<20+1))
	if err != nil {
		return model.Response{}, err
	}
	if len(data) > 4<<20 {
		return model.Response{}, errors.New("Anthropic response exceeds 4 MiB")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return model.Response{}, runtimeprovider.NewHTTPError("anthropic", resp.StatusCode, resp.Header.Get("request-id"), resp.Header, data)
	}
	var raw struct {
		ID         string `json:"id"`
		StopReason string `json:"stop_reason"`
		Content    []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			ID    string          `json:"id"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
		Usage struct {
			Input  int `json:"input_tokens"`
			Output int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err = json.Unmarshal(data, &raw); err != nil {
		return model.Response{}, fmt.Errorf("decode Anthropic response: %w", err)
	}
	if raw.StopReason == "refusal" {
		return model.Response{}, errors.New("model refused the request")
	}
	if raw.StopReason == "max_tokens" {
		return model.Response{}, fmt.Errorf("Anthropic: %w", model.ErrOutputLimit)
	}
	if raw.StopReason == "model_context_window_exceeded" {
		return model.Response{}, fmt.Errorf("Anthropic: %w", model.ErrContextOverflow)
	}
	var text strings.Builder
	var calls []json.RawMessage
	for _, block := range raw.Content {
		switch block.Type {
		case "text":
			text.WriteString(block.Text)
		case "tool_use":
			if block.ID == "" || block.Name == "" {
				return model.Response{}, errors.New("Anthropic returned an incomplete tool call")
			}
			arguments := string(block.Input)
			if arguments == "" || arguments == "null" {
				arguments = "{}"
			}
			calls = append(calls, model.FunctionCall(block.ID, block.Name, arguments, nil))
		}
	}
	if text.Len() == 0 && len(calls) == 0 {
		return model.Response{}, errors.New("Anthropic returned no output")
	}
	output := make([]json.RawMessage, 0, len(calls)+1)
	if text.Len() > 0 {
		output = append(output, model.AssistantText(text.String()))
	}
	output = append(output, calls...)
	return model.Response{ID: raw.ID, Status: "completed", Output: output, Usage: model.Usage{InputTokens: raw.Usage.Input, OutputTokens: raw.Usage.Output}}, nil
}

// anthropicMessages translates the canonical transcript into alternating
// Messages API turns. Consecutive items for one role share a turn so tool
// results immediately follow the assistant turn that requested them.
func anthropicMessages(input []json.RawMessage) ([]map[string]any, error) {
	items, err := model.Items(input)
	if err != nil {
		return nil, err
	}
	var messages []map[string]any
	add := func(role string, block map[string]any) {
		if n := len(messages); n > 0 && messages[n-1]["role"] == role {
			messages[n-1]["content"] = append(messages[n-1]["content"].([]map[string]any), block)
			return
		}
		messages = append(messages, map[string]any{"role": role, "content": []map[string]any{block}})
	}
	for _, item := range items {
		switch item.Type {
		case "message":
			if item.Role != "user" && item.Role != "assistant" {
				return nil, errors.New("unsupported message role")
			}
			if item.Text != "" {
				add(item.Role, map[string]any{"type": "text", "text": item.Text})
			}
		case "function_call":
			arguments := json.RawMessage(item.Arguments)
			if !json.Valid(arguments) {
				arguments = json.RawMessage("{}")
			}
			add("assistant", map[string]any{"type": "tool_use", "id": toolID(item.CallID), "name": item.Name, "input": arguments})
		case "function_call_output":
			add("user", map[string]any{"type": "tool_result", "tool_use_id": toolID(item.CallID), "content": item.Output})
		default:
			// Provider-private reasoning and evidence records are not portable.
		}
	}
	if len(messages) == 0 || messages[0]["role"] != "user" {
		return nil, errors.New("model input must start with a user message")
	}
	return messages, nil
}

// toolID maps any provider's call identifier to Anthropic's identifier
// alphabet while keeping the mapping stable for a call and its result.
func toolID(id string) string {
	var out strings.Builder
	for _, r := range id {
		if r == '_' || r == '-' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			out.WriteRune(r)
		} else {
			out.WriteByte('_')
		}
	}
	return out.String()
}
