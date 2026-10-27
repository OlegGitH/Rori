package egress

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func allowOnly(hosts ...string) Checker {
	return CheckerFunc(func(_ context.Context, host string) error {
		for _, allowed := range hosts {
			if host == allowed {
				return nil
			}
		}
		return &BlockedError{Host: host}
	})
}

func TestClientAllowsPermittedHost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }))
	defer server.Close()
	response, err := Client(nil, allowOnly("127.0.0.1"), Options{LocalEndpoints: []string{server.URL}}).Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if body, _ := io.ReadAll(response.Body); string(body) != "ok" {
		t.Fatalf("body=%q", body)
	}
}

func TestClientRefusesHostBeforeSending(t *testing.T) {
	reached := false
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer server.Close()
	body := &closeRecorder{Reader: strings.NewReader("payload")}
	request, _ := http.NewRequest(http.MethodPost, server.URL, body)
	_, err := Client(nil, allowOnly("api.example.com")).Do(request)
	var blocked *BlockedError
	if !errors.Is(err, ErrBlocked) || !errors.As(err, &blocked) || blocked.Host != "127.0.0.1" {
		t.Fatalf("err=%v", err)
	}
	if reached {
		t.Fatal("a refused request reached the server")
	}
	if !body.closed {
		t.Fatal("refused request body was not closed")
	}
}

// A permitted host must not be able to redirect a workload to a refused one.
// The two servers share an address, so the hosts differ only by name.
func TestClientChecksEveryRedirectHop(t *testing.T) {
	reached := false
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer target.Close()
	parsed, _ := url.Parse(target.URL)
	redirect := "http://localhost:" + parsed.Port() + "/"
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, redirect, http.StatusFound) }))
	defer origin.Close()

	_, err := Client(nil, allowOnly("127.0.0.1"), Options{LocalEndpoints: []string{origin.URL}}).Get(origin.URL)
	if !errors.Is(err, ErrBlocked) || !strings.Contains(err.Error(), "localhost") {
		t.Fatalf("redirect err=%v", err)
	}
	if reached {
		t.Fatal("redirect reached a refused host")
	}
}

func TestClientPreservesConfiguration(t *testing.T) {
	refuse := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	base := &http.Client{Timeout: 7 * time.Second, CheckRedirect: refuse}
	guarded := Client(base, allowOnly())
	if guarded == base || guarded.Timeout != base.Timeout || guarded.CheckRedirect == nil {
		t.Fatalf("guarded=%+v", guarded)
	}
	if base.Transport != nil {
		t.Fatal("the original client was modified")
	}
	if transport, ok := guarded.Transport.(*Transport); !ok || transport.Base != nil {
		t.Fatalf("transport=%#v", guarded.Transport)
	}
}

func TestBlockedErrorIsTerminal(t *testing.T) {
	var temporary interface{ Temporary() bool }
	err := &url.Error{Op: "Get", URL: "https://evil.test", Err: &BlockedError{Host: "evil.test"}}
	if !errors.Is(err, ErrBlocked) || !errors.As(err, &temporary) || temporary.Temporary() {
		t.Fatalf("err=%v", err)
	}
}

type closeRecorder struct {
	io.Reader
	closed bool
}

func (c *closeRecorder) Close() error { c.closed = true; return nil }
