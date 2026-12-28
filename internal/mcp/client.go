// Package mcp speaks to MCP servers over the Streamable HTTP transport.
// Discover reads a server's tool contract so an operator can review and pin
// it. Call runs one tool, and only after the caller accepted the contract the
// server advertises at that moment.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	protocolVersion = "2025-06-18"
	maxResponse     = 4 << 20
	maxTools        = 500
)

// Tool is one advertised tool.
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// Discovery is what a server reported.
type Discovery struct {
	ServerInfo json.RawMessage
	Tools      []Tool
}

type client struct {
	http    *http.Client
	url     string
	session string
	nextID  int
}

// Discover initializes a session and lists every tool, following pagination.
func Discover(ctx context.Context, httpClient *http.Client, url string) (Discovery, error) {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}
	c := &client{http: httpClient, url: url}
	var initialized struct {
		ProtocolVersion string          `json:"protocolVersion"`
		ServerInfo      json.RawMessage `json:"serverInfo"`
		Capabilities    struct {
			Tools json.RawMessage `json:"tools"`
		} `json:"capabilities"`
	}
	if err := c.call(ctx, "initialize", map[string]any{"protocolVersion": protocolVersion, "capabilities": map[string]any{},
		"clientInfo": map[string]string{"name": "rori-control-plane", "version": "0.3"}}, &initialized); err != nil {
		return Discovery{}, fmt.Errorf("initialize: %w", err)
	}
	if err := c.notify(ctx, "notifications/initialized"); err != nil {
		return Discovery{}, fmt.Errorf("initialized notification: %w", err)
	}
	discovery := Discovery{ServerInfo: initialized.ServerInfo}
	if len(discovery.ServerInfo) == 0 {
		discovery.ServerInfo = json.RawMessage("{}")
	}
	if len(initialized.Capabilities.Tools) == 0 {
		return discovery, nil
	}
	cursor := ""
	for page := 0; page < 20; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		var listed struct {
			Tools      []Tool `json:"tools"`
			NextCursor string `json:"nextCursor"`
		}
		if err := c.call(ctx, "tools/list", params, &listed); err != nil {
			return discovery, fmt.Errorf("tools/list: %w", err)
		}
		discovery.Tools = append(discovery.Tools, listed.Tools...)
		if len(discovery.Tools) > maxTools {
			return discovery, fmt.Errorf("server advertises more than %d tools", maxTools)
		}
		if listed.NextCursor == "" {
			break
		}
		cursor = listed.NextCursor
	}
	for _, tool := range discovery.Tools {
		if strings.TrimSpace(tool.Name) == "" {
			return discovery, errors.New("server advertised a tool without a name")
		}
	}
	return discovery, nil
}

// HTTPError is a non-2xx answer from the server.
type HTTPError struct{ Status int }

func (e *HTTPError) Error() string { return fmt.Sprintf("HTTP %d", e.Status) }

// RPCError is a JSON-RPC error the server returned for a request.
type RPCError struct {
	Code    int
	Message string
}

func (e *RPCError) Error() string { return fmt.Sprintf("server error %d: %s", e.Code, e.Message) }

// ErrNotSent matches every Call failure that happened before the tool call
// left this process, so the tool cannot have run.
var ErrNotSent = errors.New("the tool call was not sent")

// ErrRejected matches a Call the server answered with a refusal (a JSON-RPC
// error or a 4xx status): the server received the call and did not run it.
var ErrRejected = errors.New("the server rejected the tool call")

const maxResultText = 12000

// CallResult is a tool's answer. IsError is the tool's own failure report.
type CallResult struct {
	Text      string `json:"text"`
	IsError   bool   `json:"is_error"`
	Truncated bool   `json:"truncated,omitempty"`
}

// Call runs one tool. It lists the server's tools in the same session first
// and passes the advertised contract to accept, so a contract that changed
// since it was reviewed is refused before anything is sent. An error that
// matches neither ErrNotSent nor ErrRejected is ambiguous: the call was sent
// and its outcome is unknown, so the caller must not repeat it blindly.
func Call(ctx context.Context, httpClient *http.Client, url, name string, arguments json.RawMessage, accept func(Tool) error) (CallResult, error) {
	notSent := func(stage string, err error) (CallResult, error) {
		return CallResult{}, fmt.Errorf("%w: %s: %w", ErrNotSent, stage, err)
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 60 * time.Second}
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(arguments, &object) != nil || object == nil {
		return notSent("arguments", errors.New("must be a JSON object"))
	}
	c := &client{http: httpClient, url: url}
	var initialized struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if err := c.call(ctx, "initialize", map[string]any{"protocolVersion": protocolVersion, "capabilities": map[string]any{},
		"clientInfo": map[string]string{"name": "rori-control-plane", "version": "0.3"}}, &initialized); err != nil {
		return notSent("initialize", err)
	}
	if err := c.notify(ctx, "notifications/initialized"); err != nil {
		return notSent("initialized notification", err)
	}
	var advertised *Tool
	cursor := ""
	for page := 0; page < 20 && advertised == nil; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		var listed struct {
			Tools      []Tool `json:"tools"`
			NextCursor string `json:"nextCursor"`
		}
		if err := c.call(ctx, "tools/list", params, &listed); err != nil {
			return notSent("tools/list", err)
		}
		for i := range listed.Tools {
			if listed.Tools[i].Name == name {
				advertised = &listed.Tools[i]
			}
		}
		if cursor = listed.NextCursor; cursor == "" {
			break
		}
	}
	if advertised == nil {
		return notSent("tools/list", errors.New("the server no longer advertises this tool"))
	}
	if err := accept(*advertised); err != nil {
		return notSent("contract", err)
	}
	var result struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Structured json.RawMessage `json:"structuredContent"`
		IsError    bool            `json:"isError"`
	}
	err := c.call(ctx, "tools/call", map[string]any{"name": name, "arguments": object}, &result)
	var rpc *RPCError
	var status *HTTPError
	switch {
	case errors.As(err, &rpc), errors.As(err, &status) && status.Status >= 400 && status.Status < 500:
		return CallResult{}, fmt.Errorf("%w: %w", ErrRejected, err)
	case err != nil:
		return CallResult{}, err
	}
	var text strings.Builder
	for _, item := range result.Content {
		if text.Len() > 0 {
			text.WriteString("\n")
		}
		if item.Type == "text" {
			text.WriteString(item.Text)
		} else {
			text.WriteString("[" + item.Type + " content omitted]")
		}
	}
	if text.Len() == 0 && len(result.Structured) > 0 {
		text.Write(result.Structured)
	}
	out := CallResult{Text: text.String(), IsError: result.IsError}
	if runes := []rune(out.Text); len(runes) > maxResultText {
		out.Text, out.Truncated = string(runes[:maxResultText]), true
	}
	return out, nil
}

func (c *client) notify(ctx context.Context, method string) error {
	response, err := c.post(ctx, map[string]any{"jsonrpc": "2.0", "method": method})
	if err != nil {
		return err
	}
	_ = response.Body.Close()
	if response.StatusCode >= 300 {
		return &HTTPError{Status: response.StatusCode}
	}
	return nil
}

func (c *client) call(ctx context.Context, method string, params any, result any) error {
	c.nextID++
	id := c.nextID
	response, err := c.post(ctx, map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if session := response.Header.Get("Mcp-Session-Id"); session != "" {
		c.session = session
	}
	if response.StatusCode >= 300 {
		return &HTTPError{Status: response.StatusCode}
	}
	body := io.LimitReader(response.Body, maxResponse)
	var message []byte
	if strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
		message, err = sseResponse(body, id)
	} else {
		message, err = io.ReadAll(body)
	}
	if err != nil {
		return err
	}
	var envelope struct {
		ID     json.RawMessage `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err = json.Unmarshal(message, &envelope); err != nil {
		return fmt.Errorf("invalid JSON-RPC response: %w", err)
	}
	if envelope.Error != nil {
		return &RPCError{Code: envelope.Error.Code, Message: envelope.Error.Message}
	}
	return json.Unmarshal(envelope.Result, result)
}

func (c *client) post(ctx context.Context, payload any) (*http.Response, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("MCP-Protocol-Version", protocolVersion)
	if c.session != "" {
		request.Header.Set("Mcp-Session-Id", c.session)
	}
	return c.http.Do(request)
}

// sseResponse returns the data of the event that answers request id.
func sseResponse(body io.Reader, id int) ([]byte, error) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64<<10), maxResponse)
	var data strings.Builder
	flush := func() ([]byte, bool) {
		if data.Len() == 0 {
			return nil, false
		}
		payload := []byte(data.String())
		data.Reset()
		var probe struct {
			ID json.RawMessage `json:"id"`
		}
		if json.Unmarshal(payload, &probe) == nil && string(probe.ID) == fmt.Sprint(id) {
			return payload, true
		}
		return nil, false
	}
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if payload, ok := flush(); ok {
				return payload, nil
			}
			continue
		}
		if value, found := strings.CutPrefix(line, "data:"); found {
			data.WriteString(strings.TrimPrefix(value, " "))
		}
	}
	if payload, ok := flush(); ok {
		return payload, nil
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return nil, errors.New("event stream ended without a response")
}
