// Package chatcompletions adapts approved OpenAI-compatible specialist
// providers to Rori's provider-neutral response format.
package chatcompletions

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

	"github.com/OlegGitH/Rori/internal/apinex"
	"github.com/OlegGitH/Rori/internal/model"
	runtimeprovider "github.com/OlegGitH/Rori/internal/provider"
)

var defaults = map[string]string{
	"apinex":      apinex.BaseURL + "/chat/completions",
	"mistral":     "https://api.mistral.ai/v1/chat/completions",
	"groq":        "https://api.groq.com/openai/v1/chat/completions",
	"openrouter":  "https://openrouter.ai/api/v1/chat/completions",
	"huggingface": "https://router.huggingface.co/v1/chat/completions",
}

type Client struct {
	provider, key, model, endpoint string
	http                           *http.Client
}

func NewEndpoint(provider, key, modelName, endpoint string) (*Client, error) {
	if provider == "apinex" && !apinex.ValidEndpoint(endpoint) {
		return nil, errors.New("APINex requires its official API endpoint")
	}
	defaultURL, ok := defaults[provider]
	if !ok {
		return nil, errors.New("chat completions provider is not approved")
	}
	if strings.TrimSpace(key) == "" || strings.TrimSpace(modelName) == "" {
		return nil, errors.New("provider key and model are required")
	}
	if endpoint == "" {
		endpoint = defaultURL
	} else if !strings.HasSuffix(strings.TrimRight(endpoint, "/"), "/chat/completions") {
		endpoint = strings.TrimRight(endpoint, "/") + "/chat/completions"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.User != nil || (parsed.Scheme != "https" && !(parsed.Scheme == "http" && (parsed.Hostname() == "localhost" || parsed.Hostname() == "127.0.0.1"))) {
		return nil, errors.New("provider endpoint must use HTTPS")
	}
	clientHTTP := &http.Client{Timeout: 190 * time.Second}
	if provider == "apinex" {
		clientHTTP.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	return &Client{provider: provider, key: key, model: modelName, endpoint: endpoint, http: clientHTTP}, nil
}

// UseTransport sends the client's requests through rt, such as the
// organization egress guard. The timeout and redirect policy are kept.
func (c *Client) UseTransport(rt http.RoundTripper) { c.http.Transport = rt }

func (c *Client) Respond(ctx context.Context, req model.Request) (model.Response, error) {
	if len(req.Tools) != 0 || len(req.ProviderTools) != 0 {
		return model.Response{}, errors.New("chat completions specialist adapter does not permit tools")
	}
	messages := []map[string]string{{"role": "system", "content": req.Instructions}}
	for _, item := range req.Input {
		var message struct{ Role, Content string }
		if json.Unmarshal(item, &message) != nil || message.Content == "" || (message.Role != "user" && message.Role != "assistant") {
			return model.Response{}, errors.New("provider adapter accepts user and assistant text messages only")
		}
		messages = append(messages, map[string]string{"role": message.Role, "content": message.Content})
	}
	if len(messages) == 1 {
		return model.Response{}, errors.New("model input is empty")
	}
	body := map[string]any{"model": c.model, "messages": messages}
	if c.provider == "mistral" || c.provider == "apinex" {
		body["max_tokens"] = 4096
		if c.provider == "mistral" {
			body["prompt_cache_key"] = runtimeprovider.PromptCacheKey(c.provider, c.model, req.Instructions)
		}
	} else {
		body["max_completion_tokens"] = 4096
	}
	if req.Format != nil {
		body["response_format"] = map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": req.Format.Name, "strict": req.Format.Strict, "schema": req.Format.Schema}}
	}
	data, err := json.Marshal(body)
	if err != nil {
		return model.Response{}, err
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
		return model.Response{}, fmt.Errorf("%s request: %w", c.provider, err)
	}
	defer resp.Body.Close()
	data, err = io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil {
		return model.Response{}, err
	}
	if len(data) > 4<<20 {
		return model.Response{}, errors.New("provider response exceeds 4 MiB")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return model.Response{}, runtimeprovider.NewHTTPError(c.provider, resp.StatusCode, resp.Header.Get("X-Request-ID"), resp.Header, data)
	}
	var raw struct {
		ID      string `json:"id"`
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
				Refusal string `json:"refusal"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			Prompt int `json:"prompt_tokens"`
			Output int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err = json.Unmarshal(data, &raw); err != nil {
		return model.Response{}, fmt.Errorf("decode %s response: %w", c.provider, err)
	}
	if len(raw.Choices) == 0 || raw.Choices[0].Message.Content == "" {
		return model.Response{}, errors.New("provider returned no text output")
	}
	if raw.Choices[0].Message.Refusal != "" {
		return model.Response{}, errors.New("model refused the request")
	}
	if raw.Choices[0].FinishReason == "length" {
		return model.Response{}, errors.New("provider output exceeded token limit")
	}
	item, _ := json.Marshal(map[string]any{"type": "message", "content": []any{map[string]string{"type": "output_text", "text": raw.Choices[0].Message.Content}}})
	return model.Response{ID: raw.ID, Status: "completed", Output: []json.RawMessage{item}, Usage: model.Usage{InputTokens: raw.Usage.Prompt, OutputTokens: raw.Usage.Output}}, nil
}
