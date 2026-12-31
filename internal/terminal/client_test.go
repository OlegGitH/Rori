package terminal

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWaitReconnectsAndCollectsFinalEvents(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Error("missing token")
		}
		if strings.HasSuffix(r.URL.Path, "/events") {
			if calls.Load() > 0 && r.URL.Query().Get("after") == "0" {
				_, _ = w.Write([]byte(`[{"id":1,"seq":1,"type":"run.completed","data":{}}]`))
			} else {
				_, _ = w.Write([]byte(`[]`))
			}
			return
		}
		calls.Add(1)
		_, _ = w.Write([]byte(`{"id":"run","status":"completed","answer":"saved result"}`))
	}))
	defer server.Close()
	c, _ := New(server.URL, "token")
	var trace bytes.Buffer
	run, err := c.Wait(context.Background(), "run", &trace)
	if err != nil || run == nil || run.Status != "completed" || run.Answer != "saved result" || !strings.Contains(trace.String(), "run.completed") {
		t.Fatalf("run %+v trace %q error %v", run, trace.String(), err)
	}
}
func TestWaitTimeoutNeverCancelsBackend(t *testing.T) {
	var cancellation atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			cancellation.Store(true)
		}
		_, _ = w.Write([]byte(`{"status":"running"}`))
	}))
	defer server.Close()
	c, _ := New(server.URL, "token")
	c.PollInterval = time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := c.Wait(ctx, "run", nil)
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "detached") {
		t.Fatalf("got %v", err)
	}
	if cancellation.Load() {
		t.Fatal("wait cancellation modified backend")
	}
}
