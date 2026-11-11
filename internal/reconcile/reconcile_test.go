package reconcile

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

func TestKeyIsStableTenantScopedAndAcceptedByTheAPI(t *testing.T) {
	a, b := Key("org-1", "jarvis/run/step/call00"), Key("org-2", "jarvis/run/step/call00")
	if a == b || a != Key("org-1", "jarvis/run/step/call00") || !regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`).MatchString(a) {
		t.Fatalf("keys %q %q", a, b)
	}
}

func TestOutcomeNeverTreatsAnUnverifiedStateAsDone(t *testing.T) {
	want := map[string]string{"COMPLETED": "verified", "CONFIRMED_NOT_APPLIED": "not_applied", "CANCELLED": "not_applied", "MANUAL_REVIEW": "unknown",
		"DUPLICATE_DETECTED": "unknown", "READY": "", "DISPATCHING": "", "UNKNOWN": "", "VERIFYING": "", "something new": ""}
	for state, outcome := range want {
		if got := Outcome(state); got != outcome {
			t.Errorf("Outcome(%q) = %q, want %q", state, got, outcome)
		}
	}
}

func TestNewRejectsUnsafeAddresses(t *testing.T) {
	token := "0123456789abcdef"
	for _, base := range []string{"", "ftp://reconcile", "http://reconcile.example.com", "https://user:pw@reconcile.example.com", "https://reconcile.example.com?x=1"} {
		if _, err := New(base, token, ""); err == nil {
			t.Errorf("accepted %q", base)
		}
	}
	for _, base := range []string{"https://reconcile.example.com/", "http://127.0.0.1:8091", "http://agentreconcile:8091"} {
		if client, err := New(base, token, ""); err != nil || client.TicketProvider != "github" {
			t.Errorf("rejected %q: %v", base, err)
		}
	}
	if _, err := New("http://127.0.0.1:8091", "short", ""); err == nil {
		t.Error("accepted a short token")
	}
}

func TestClientRegistersAndReadsEvidence(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer 0123456789abcdef" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/operations":
			var in Request
			if json.NewDecoder(r.Body).Decode(&in) != nil || in.OperationType != RefundCreate || in.Payload.Amount != 500 || in.Payload.Title != "" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid payload"}`))
				return
			}
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"id":"op-1","state":"READY","version":1}`))
		case "GET /v1/operations/op-1":
			_, _ = w.Write([]byte(`{"id":"op-1","state":"COMPLETED","attempts":1,"version":5}`))
		case "GET /v1/operations/op-1/observations":
			_, _ = w.Write([]byte(`[{"evidence":{"entities":[{"id":"re_1"}],"source":"provider_lookup"},"evidence_digest":"abc","verification_result":"exactly_one"}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	client, err := New(server.URL, "0123456789abcdef", "")
	if err != nil {
		t.Fatal(err)
	}
	operation, err := client.Register(t.Context(), Request{WorkflowID: "rori-run", IdempotencyKey: Key("o", "k"), Provider: "stripe", OperationType: RefundCreate, Payload: Payload{PaymentIntent: "pi_1", Amount: 500}})
	if err != nil || operation.ID != "op-1" {
		t.Fatalf("register: %+v %v", operation, err)
	}
	if operation, err = client.Get(t.Context(), "op-1"); err != nil || Outcome(operation.State) != "verified" {
		t.Fatalf("get: %+v %v", operation, err)
	}
	observations, err := client.Observations(t.Context(), "op-1")
	if err != nil || len(observations) != 1 || observations[0].Evidence.Entities[0].ID != "re_1" || observations[0].Digest != "abc" {
		t.Fatalf("observations: %+v %v", observations, err)
	}
	_, err = client.Register(t.Context(), Request{OperationType: TicketCreate})
	if !Refused(err) {
		t.Fatalf("a 400 must be a refusal: %v", err)
	}
	if _, err = client.Get(t.Context(), "missing"); !Refused(err) {
		t.Fatalf("a 404 must be a refusal: %v", err)
	}
	server.Close()
	if _, err = client.Get(t.Context(), "op-1"); err == nil || Refused(err) || errors.As(err, new(*Error)) {
		t.Fatalf("a transport failure must not be a refusal: %v", err)
	}
}
