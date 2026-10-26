// Package openai implements the Responses API using Go's standard HTTP client.
package openai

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

	"paro/internal/model"
	runtimeprovider "paro/internal/provider"
)

type Client struct {
	key      string
	model    string
	endpoint string
	http     *http.Client
}

type HTTPError = runtimeprovider.Error

func New(key, modelName string) (*Client, error) {
	return NewEndpoint(key, modelName, "https://api.openai.com/v1/responses")
}

func NewEndpoint(key, modelName, endpoint string) (*Client, error) {
	if strings.TrimSpace(key) == "" {
		return nil, errors.New("OPENAI_API_KEY is required")
	}
	if strings.TrimSpace(modelName) == "" {
		return nil, errors.New("model must not be empty")
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.User != nil {
		return nil, errors.New("OpenAI endpoint must be an HTTP(S) URL without credentials")
	}
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && (parsed.Hostname() == "127.0.0.1" || parsed.Hostname() == "localhost" || parsed.Hostname() == "mock-openai")) {
		return nil, errors.New("OpenAI endpoint must use HTTPS except for local test endpoints")
	}
	return &Client{key: key, model: modelName, endpoint: strings.TrimRight(endpoint, "/"), http: &http.Client{Timeout: 190 * time.Second}}, nil
}

// UseTransport sends the client's requests through rt, such as the
// organization egress guard. The timeout and redirect policy are kept.
func (c *Client) UseTransport(rt http.RoundTripper) { c.http.Transport = rt }

func (c *Client) Respond(ctx context.Context, req model.Request) (model.Response, error) {
	body := struct {
		Model             string            `json:"model"`
		Instructions      string            `json:"instructions"`
		Input             []json.RawMessage `json:"input"`
		Tools             []model.Tool      `json:"tools,omitempty"`
		Text              any               `json:"text,omitempty"`
		Store             bool              `json:"store"`
		Include           []string          `json:"include,omitempty"`
		MaxOutputTokens   int               `json:"max_output_tokens"`
		ParallelToolCalls bool              `json:"parallel_tool_calls"`
		PromptCacheKey    string            `json:"prompt_cache_key,omitempty"`
		Reasoning         any               `json:"reasoning,omitempty"`
	}{Model: c.model, Instructions: req.Instructions, Input: portableInput(req.Input), Tools: req.Tools,
		ParallelToolCalls: req.ParallelToolCalls && len(req.Tools) > 0,
		Include:           []string{"reasoning.encrypted_content"}, MaxOutputTokens: outputBudget(req.ReasoningEffort), PromptCacheKey: runtimeprovider.PromptCacheKey("openai", c.model, req.Instructions)}
	if req.Format != nil {
		body.Text = map[string]any{"format": req.Format}
	}
	// GPT-4.x and GPT-3.5 are non-reasoning models. Keep the frozen
	// orchestration effort, but omit unsupported wire parameters for them.
	if nonReasoningModel(c.model) {
		body.Include = nil
	}
	if req.ReasoningEffort != "" && !nonReasoningModel(c.model) {
		body.Reasoning = map[string]any{"effort": req.ReasoningEffort, "summary": "auto"}
	}
	data, err := json.Marshal(body)
	if err != nil {
		return model.Response{}, fmt.Errorf("encode request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(data))
	if err != nil {
		return model.Response{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.key)
	httpReq.Header.Set("Content-Type", "application/json")
	if req.RequestID != "" {
		httpReq.Header.Set("X-Client-Request-Id", req.RequestID)
	}
	resp, err := c.http.Do(httpReq)
	if err != nil {
		return model.Response{}, fmt.Errorf("OpenAI request: %w", err)
	}
	defer resp.Body.Close()
	// Limit both successful and error bodies; do not log raw provider content.
	const maxBody = 4 << 20
	data, err = io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return model.Response{}, fmt.Errorf("read OpenAI response: %w", err)
	}
	if len(data) > maxBody {
		return model.Response{}, errors.New("OpenAI response exceeds 4 MiB")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return model.Response{}, runtimeprovider.NewHTTPError("openai", resp.StatusCode, resp.Header.Get("X-Request-ID"), resp.Header, data)
	}
	var result model.Response
	if err := json.Unmarshal(data, &result); err != nil {
		return result, fmt.Errorf("decode OpenAI response: %w", err)
	}
	if result.Status == "incomplete" {
		var detail struct {
			IncompleteDetails struct {
				Reason string `json:"reason"`
			} `json:"incomplete_details"`
		}
		_ = json.Unmarshal(data, &detail)
		if detail.IncompleteDetails.Reason == "max_output_tokens" {
			return model.Response{}, fmt.Errorf("OpenAI: %w", model.ErrOutputLimit)
		}
	}
	if result.Status != "completed" {
		return result, fmt.Errorf("OpenAI response was %q, expected completed", result.Status)
	}
	if len(result.Output) == 0 {
		return result, errors.New("OpenAI returned no output")
	}
	return result, nil
}

// portableInput removes continuity fields that another provider attached to a
// replayed function call. Responses API items pass through unchanged.
func portableInput(input []json.RawMessage) []json.RawMessage {
	result := make([]json.RawMessage, 0, len(input))
	for _, raw := range input {
		var item map[string]any
		if json.Unmarshal(raw, &item) != nil || item["type"] != "function_call" {
			result = append(result, raw)
			continue
		}
		clean := map[string]any{}
		for _, key := range []string{"type", "id", "call_id", "name", "arguments", "status"} {
			if value, ok := item[key]; ok {
				clean[key] = value
			}
		}
		encoded, _ := json.Marshal(clean)
		result = append(result, encoded)
	}
	return result
}

// Reasoning tokens count against the Responses API output budget. Hard runs
// therefore need enough room for both internal reasoning and the final report.
func outputBudget(effort string) int {
	switch strings.ToLower(strings.TrimSpace(effort)) {
	case "max":
		return 8192
	case "xhigh":
		return 8192
	case "medium":
		return 8192
	case "high":
		return 6144
	default:
		return 4096
	}
}

func nonReasoningModel(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	return strings.HasPrefix(name, "gpt-4") || strings.HasPrefix(name, "chatgpt-4o") || strings.HasPrefix(name, "gpt-3.5")
}
