// Package perplexity implements the Perplexity Agent API. Provider-owned web
// search is enabled only when the frozen run grants perplexity.web_search.
package perplexity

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

const defaultEndpoint = "https://api.perplexity.ai/v1/agent"

type Client struct {
	key, model, endpoint string
	http                 *http.Client
}

func NewEndpoint(key, modelName, endpoint string) (*Client, error) {
	if strings.TrimSpace(key) == "" || strings.TrimSpace(modelName) == "" {
		return nil, errors.New("Perplexity key and model are required")
	}
	if endpoint == "" {
		endpoint = defaultEndpoint
	} else if !strings.HasSuffix(strings.TrimRight(endpoint, "/"), "/agent") && !strings.HasSuffix(strings.TrimRight(endpoint, "/"), "/responses") {
		endpoint = strings.TrimRight(endpoint, "/") + "/agent"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.User != nil || (parsed.Scheme != "https" && !(parsed.Scheme == "http" && (parsed.Hostname() == "localhost" || parsed.Hostname() == "127.0.0.1"))) {
		return nil, errors.New("Perplexity endpoint must use HTTPS")
	}
	return &Client{key: key, model: modelName, endpoint: endpoint, http: &http.Client{Timeout: 190 * time.Second}}, nil
}

// UseTransport sends the client's requests through rt, such as the
// organization egress guard. The timeout and redirect policy are kept.
func (c *Client) UseTransport(rt http.RoundTripper) { c.http.Transport = rt }

func (c *Client) Respond(ctx context.Context, req model.Request) (model.Response, error) {
	if len(req.Tools) != 0 {
		return model.Response{}, errors.New("Perplexity specialist adapter does not permit Rori function tools")
	}
	providerTools := make([]map[string]string, 0, len(req.ProviderTools))
	for _, capability := range req.ProviderTools {
		switch capability {
		case "perplexity.web_search":
			providerTools = append(providerTools, map[string]string{"type": "web_search"})
		default:
			return model.Response{}, fmt.Errorf("Perplexity capability %q is not allowed", capability)
		}
	}
	body := map[string]any{
		"model": c.model, "instructions": req.Instructions, "input": req.Input,
		"store": false, "parallel_tool_calls": false, "max_output_tokens": 4096,
		"prompt_cache_key": runtimeprovider.PromptCacheKey("perplexity", c.model, req.Instructions),
	}
	if len(providerTools) > 0 {
		body["tools"] = providerTools
	}
	if req.Format != nil {
		body["text"] = map[string]any{"format": req.Format}
	}
	if req.ReasoningEffort != "" {
		body["reasoning"] = map[string]string{"effort": req.ReasoningEffort}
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
		return model.Response{}, fmt.Errorf("Perplexity request: %w", err)
	}
	defer resp.Body.Close()
	data, err = io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil {
		return model.Response{}, fmt.Errorf("read Perplexity response: %w", err)
	}
	if len(data) > 4<<20 {
		return model.Response{}, errors.New("Perplexity response exceeds 4 MiB")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return model.Response{}, runtimeprovider.NewHTTPError("perplexity", resp.StatusCode, resp.Header.Get("X-Request-ID"), resp.Header, data)
	}
	var result model.Response
	if err = json.Unmarshal(data, &result); err != nil {
		return result, fmt.Errorf("decode Perplexity response: %w", err)
	}
	if result.Status != "completed" || len(result.Output) == 0 {
		return result, errors.New("Perplexity returned no completed output")
	}
	return result, nil
}
