package egress

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientCloseIdleConnectionsReleasesTheGuardedPool(t *testing.T) {
	idle, closed := make(chan struct{}, 1), make(chan struct{}, 1)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		switch state {
		case http.StateIdle:
			select {
			case idle <- struct{}{}:
			default:
			}
		case http.StateClosed:
			select {
			case closed <- struct{}{}:
			default:
			}
		}
	}
	server.Start()
	defer server.Close()
	client := Client(server.Client(), allowOnly("127.0.0.1"), Options{LocalEndpoints: []string{server.URL}})
	response, err := client.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	select {
	case <-idle:
	case <-time.After(3 * time.Second):
		t.Fatal("fixture connection never became idle")
	}
	client.CloseIdleConnections()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("CloseIdleConnections did not reach the guarded transport")
	}
}

func TestCloseIdleConnectionsBeforeFirstRequestPreservesUsability(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }))
	defer server.Close()
	client := Client(server.Client(), allowOnly("127.0.0.1"), Options{LocalEndpoints: []string{server.URL}})
	client.CloseIdleConnections()
	response, err := client.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	client.CloseIdleConnections()
}
