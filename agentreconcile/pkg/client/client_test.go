package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestErrorsCarryStatusAndMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Error("missing credential")
		}
		w.WriteHeader(409)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "idempotency key belongs to a different request"})
	}))
	defer server.Close()
	_, e := New(server.URL, "token").Register(context.Background(), OperationRequest{IdempotencyKey: "k"})
	if StatusOf(e) != 409 || e.(*Error).Message == "" {
		t.Fatal(e)
	}
	if StatusOf(context.Canceled) != 0 {
		t.Fatal("non-API error has status")
	}
}

func TestWaitStopsAtSettledState(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state := "VERIFYING"
		if calls.Add(1) >= 3 {
			state = "MANUAL_REVIEW"
		}
		_ = json.NewEncoder(w).Encode(Operation{ID: "op", State: state})
	}))
	defer server.Close()
	o, e := New(server.URL, "token").Wait(context.Background(), "op", time.Millisecond)
	if e != nil || o.State != "MANUAL_REVIEW" || calls.Load() != 3 {
		t.Fatal(o, e, calls.Load())
	}
}

func TestWaitReturnsLastStateOnDeadline(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Operation{ID: "op", State: "UNKNOWN"})
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	o, e := New(server.URL, "token").Wait(ctx, "op", 5*time.Millisecond)
	if e == nil || o.State != "UNKNOWN" {
		t.Fatal(o, e)
	}
}

func TestSettled(t *testing.T) {
	for state, want := range map[string]bool{"COMPLETED": true, "MANUAL_REVIEW": true, "CANCELLED": true, "UNKNOWN": false, "VERIFYING": false, "RETRY_SCHEDULED": false} {
		if Settled(state) != want {
			t.Fatal(state)
		}
	}
}
