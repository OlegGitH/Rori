package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A minimal MCP server: JSON for initialize, an event stream for tools/list,
// two pages of tools, and a session that must be echoed.
func TestDiscoverFollowsTheProtocol(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var message struct {
			ID     *int            `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&message)
		if r.Header.Get("Accept") != "application/json, text/event-stream" {
			t.Errorf("accept header=%q", r.Header.Get("Accept"))
		}
		switch message.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "session-1")
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"files","version":"1.2"},"capabilities":{"tools":{}}}}`, *message.ID)
		case "notifications/initialized":
			if r.Header.Get("Mcp-Session-Id") != "session-1" {
				t.Error("session was not echoed")
			}
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			w.Header().Set("Content-Type", "text/event-stream")
			if string(message.Params) == "{}" {
				fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\ndata: {\"jsonrpc\":\"2.0\",\"id\":%d,\"result\":{\"tools\":[{\"name\":\"read\",\"description\":\"Read a file\",\"inputSchema\":{\"type\":\"object\"}}],\"nextCursor\":\"p2\"}}\n\n", *message.ID)
				return
			}
			fmt.Fprintf(w, "data: {\"jsonrpc\":\"2.0\",\"id\":%d,\"result\":{\"tools\":[{\"name\":\"write\",\"inputSchema\":{\"type\":\"object\"}}]}}\n\n", *message.ID)
		default:
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"error":{"code":-32601,"message":"unknown"}}`, *message.ID)
		}
	}))
	defer server.Close()
	discovery, err := Discover(t.Context(), nil, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if len(discovery.Tools) != 2 || discovery.Tools[0].Name != "read" || discovery.Tools[1].Name != "write" || string(discovery.ServerInfo) != `{"name":"files","version":"1.2"}` {
		t.Fatalf("discovery=%+v", discovery)
	}
}

func TestDiscoverReportsServerErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"error":{"code":-32600,"message":"unsupported protocol"}}`)
	}))
	defer server.Close()
	if _, err := Discover(t.Context(), nil, server.URL); err == nil {
		t.Fatal("server error was ignored")
	}
}
