// Package gemini adapts Google generateContent responses to the runtime's
// common provider-neutral model boundary, including runtime-declared function
// calls. Provider-owned tools remain unavailable through this adapter.
package gemini

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	key, model, endpoint string
	http                 *http.Client
}
type HTTPError = runtimeprovider.Error

func NewEndpoint(key, modelName, endpoint string) (*Client, error) {
	if strings.TrimSpace(key) == "" || strings.TrimSpace(modelName) == "" {
		return nil, errors.New("Gemini key and model are required")
	}
	root := strings.TrimRight(endpoint, "/")
	if root == "" {
		root = "https://generativelanguage.googleapis.com/v1beta"
	}
	if !strings.Contains(root, ":generateContent") {
		root += "/models/" + url.PathEscape(strings.TrimPrefix(modelName, "models/")) + ":generateContent"
	}
	u, err := url.Parse(root)
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil || (u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"))) {
		return nil, errors.New("Gemini endpoint must use HTTPS")
	}
	return &Client{key: key, model: modelName, endpoint: root, http: &http.Client{Timeout: 190 * time.Second}}, nil
}

// UseTransport sends the client's requests through rt, such as the
// organization egress guard. The timeout and redirect policy are kept.
func (c *Client) UseTransport(rt http.RoundTripper) { c.http.Transport = rt }

func (c *Client) Respond(ctx context.Context, req model.Request) (model.Response, error) {
	if len(req.ProviderTools) != 0 {
		return model.Response{}, errors.New("Gemini adapter does not permit provider tools")
	}
	contents, err := geminiContents(req.Input)
	if err != nil {
		return model.Response{}, err
	}
	generation := map[string]any{"maxOutputTokens": 4096}
	if req.Format != nil {
		generation["responseMimeType"] = "application/json"
		generation["responseJsonSchema"] = req.Format.Schema
	}
	body := map[string]any{"systemInstruction": map[string]any{"parts": []any{map[string]string{"text": req.Instructions}}}, "contents": contents, "generationConfig": generation}
	if len(req.Tools) != 0 {
		declarations := make([]map[string]any, 0, len(req.Tools))
		for _, tool := range req.Tools {
			declarations = append(declarations, map[string]any{"name": tool.Name, "description": tool.Description, "parametersJsonSchema": tool.Parameters})
		}
		body["tools"] = []any{map[string]any{"functionDeclarations": declarations}}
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
	httpReq.Header.Set("x-goog-api-key", c.key)
	if req.RequestID != "" {
		httpReq.Header.Set("X-Client-Request-Id", req.RequestID)
	}
	resp, err := c.http.Do(httpReq)
	if err != nil {
		return model.Response{}, fmt.Errorf("Gemini request: %w", err)
	}
	defer resp.Body.Close()
	data, err = io.ReadAll(io.LimitReader(resp.Body, 4<<20+1))
	if err != nil {
		return model.Response{}, err
	}
	if len(data) > 4<<20 {
		return model.Response{}, errors.New("Gemini response exceeds 4 MiB")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return model.Response{}, runtimeprovider.NewHTTPError("google-gemini", resp.StatusCode, resp.Header.Get("x-request-id"), resp.Header, data)
	}
	var raw struct {
		Candidates []struct {
			FinishReason string `json:"finishReason"`
			Content      struct {
				Parts []struct {
					Text             string `json:"text"`
					Thought          bool   `json:"thought"`
					ThoughtSignature string `json:"thoughtSignature"`
					FunctionCall     *struct {
						ID   string          `json:"id"`
						Name string          `json:"name"`
						Args json.RawMessage `json:"args"`
					} `json:"functionCall"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		Usage struct {
			Prompt     int `json:"promptTokenCount"`
			Candidates int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
		ModelVersion string `json:"modelVersion"`
		ResponseID   string `json:"responseId"`
	}
	if err = json.Unmarshal(data, &raw); err != nil {
		return model.Response{}, fmt.Errorf("decode Gemini response: %w", err)
	}
	if len(raw.Candidates) == 0 {
		return model.Response{}, errors.New("Gemini returned no candidates")
	}
	if raw.Candidates[0].FinishReason == "MAX_TOKENS" {
		return model.Response{}, fmt.Errorf("Gemini: %w", model.ErrOutputLimit)
	}
	var text strings.Builder
	var calls []json.RawMessage
	for index, part := range raw.Candidates[0].Content.Parts {
		if part.FunctionCall != nil {
			if part.FunctionCall.Name == "" {
				return model.Response{}, errors.New("Gemini returned an incomplete function call")
			}
			id := part.FunctionCall.ID
			if id == "" {
				digest := sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%s", raw.ResponseID, index, part.FunctionCall.Name)))
				id = "call_" + hex.EncodeToString(digest[:12])
			}
			arguments := string(part.FunctionCall.Args)
			if arguments == "" || arguments == "null" {
				arguments = "{}"
			}
			calls = append(calls, model.FunctionCall(id, part.FunctionCall.Name, arguments, map[string]string{"thought_signature": part.ThoughtSignature}))
			continue
		}
		if !part.Thought {
			text.WriteString(part.Text)
		}
	}
	if text.Len() == 0 && len(calls) == 0 {
		return model.Response{}, errors.New("Gemini returned no output")
	}
	output := make([]json.RawMessage, 0, len(calls)+1)
	if text.Len() > 0 {
		output = append(output, model.AssistantText(text.String()))
	}
	output = append(output, calls...)
	return model.Response{ID: raw.ResponseID, Status: "completed", Output: output, Usage: model.Usage{InputTokens: raw.Usage.Prompt, OutputTokens: raw.Usage.Candidates}}, nil
}

// geminiContents translates the canonical transcript. Function responses carry
// the originating call name, and a stored thought signature is returned on
// the function-call part because Gemini requires it to continue a tool turn.
func geminiContents(input []json.RawMessage) ([]map[string]any, error) {
	items, err := model.Items(input)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	var contents []map[string]any
	add := func(role string, part map[string]any) {
		if n := len(contents); n > 0 && contents[n-1]["role"] == role {
			contents[n-1]["parts"] = append(contents[n-1]["parts"].([]map[string]any), part)
			return
		}
		contents = append(contents, map[string]any{"role": role, "parts": []map[string]any{part}})
	}
	for _, item := range items {
		switch item.Type {
		case "message":
			role := "user"
			if item.Role == "assistant" {
				role = "model"
			} else if item.Role != "user" {
				return nil, errors.New("unsupported message role")
			}
			if item.Text != "" {
				add(role, map[string]any{"text": item.Text})
			}
		case "function_call":
			names[item.CallID] = item.Name
			arguments := json.RawMessage(item.Arguments)
			if !json.Valid(arguments) {
				arguments = json.RawMessage("{}")
			}
			part := map[string]any{"functionCall": map[string]any{"name": item.Name, "args": arguments}}
			if signature, _ := item.Raw["thought_signature"].(string); signature != "" {
				part["thoughtSignature"] = signature
			}
			add("model", part)
		case "function_call_output":
			name := names[item.CallID]
			if name == "" {
				return nil, errors.New("function output does not follow its call")
			}
			add("user", map[string]any{"functionResponse": map[string]any{"name": name, "response": map[string]any{"output": item.Output}}})
		default:
			// Provider-private reasoning and evidence records are not portable.
		}
	}
	if len(contents) == 0 {
		return nil, errors.New("model input is empty")
	}
	return contents, nil
}
