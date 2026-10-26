package client_test

import (
	"agentreconcile/internal/domain"
	"agentreconcile/pkg/client"
	"encoding/json"
	"testing"
	"time"
)

// keys returns the JSON object keys of v, recursing into nested objects.
func keys(t *testing.T, v any, prefix string, out map[string]bool) {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	var m map[string]any
	if e = json.Unmarshal(b, &m); e != nil {
		t.Fatal(e)
	}
	walk(m, prefix, out)
}
func walk(m map[string]any, prefix string, out map[string]bool) {
	for k, v := range m {
		out[prefix+k] = true
		if child, ok := v.(map[string]any); ok {
			walk(child, prefix+k+".", out)
		}
	}
}

// TestSDKMatchesServerContract fails when a public client field has no
// counterpart in the server's JSON, which would silently decode as zero.
func TestSDKMatchesServerContract(t *testing.T) {
	now := time.Now()
	for _, pair := range []struct {
		name           string
		server, public any
	}{
		{"operation", domain.Operation{ID: "x", Input: domain.Input{Deadline: "d", TenantID: "t", CorrelationID: "c"}, Deadline: now}, client.Operation{Request: client.OperationRequest{TenantID: "t", Deadline: "d", CorrelationID: "c", Policy: client.Policy{MaxAttempts: 1, MaxChecks: 1}}}},
		{"attempt", domain.Attempt{CompletedAt: &now}, client.Attempt{CompletedAt: &now}},
		{"observation", domain.Observation{Evidence: domain.Evidence{Category: "c"}}, client.Observation{Evidence: client.Evidence{Category: "c"}}},
		{"decision", domain.Decision{}, client.Decision{}},
		{"event", domain.Audit{Data: json.RawMessage(`{}`)}, client.Event{Data: json.RawMessage(`{}`)}},
		{"approval", domain.Approval{Reason: "r", ProviderEntityID: "e"}, client.Approval{Reason: "r", ProviderEntityID: "e"}},
	} {
		server, public := map[string]bool{}, map[string]bool{}
		keys(t, pair.server, "", server)
		keys(t, pair.public, "", public)
		for k := range public {
			if !server[k] {
				t.Errorf("%s: client field %q is not produced by the server", pair.name, k)
			}
		}
	}
}
