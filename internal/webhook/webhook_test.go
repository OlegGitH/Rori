package webhook

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestDeliverSignsBody(t *testing.T) {
	var verified bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		timestamp, _ := strconv.ParseInt(r.Header.Get("Jarvis-Timestamp"), 10, 64)
		verified = r.Header.Get("Jarvis-Signature") == Sign("secret", timestamp, body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	status, err := Deliver(context.Background(), server.Client(), server.URL, "secret", Payload{ID: "evt"})
	if err != nil || status != "HTTP 204" || !verified {
		t.Fatalf("status=%q err=%v verified=%v", status, err, verified)
	}
}

func TestDeliverRejectsServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer server.Close()
	if status, err := Deliver(context.Background(), server.Client(), server.URL, "secret", Payload{}); err == nil || status != "HTTP 502" {
		t.Fatalf("status=%q err=%v", status, err)
	}
}
