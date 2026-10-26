// Package mcp discovers the tools an MCP server advertises over the
// Streamable HTTP transport. It never calls a tool: discovery only reads the
// server's contract so an operator can review and pin it.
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
		"clientInfo": map[string]string{"name": "jarvis-control-plane", "version": "0.3"}}, &initialized); err != nil {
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

func (c *client) notify(ctx context.Context, method string) error {
	response, err := c.post(ctx, map[string]any{"jsonrpc": "2.0", "method": method})
	if err != nil {
		return err
	}
	response.Body.Close()
	if response.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", response.StatusCode)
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
		return fmt.Errorf("HTTP %d", response.StatusCode)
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
		return fmt.Errorf("server error %d: %s", envelope.Error.Code, envelope.Error.Message)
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
