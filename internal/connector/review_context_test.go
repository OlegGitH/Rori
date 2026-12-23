package connector

import (
	rp "github.com/OlegGitH/Rori/internal/runtimeprotocol"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClaimReviewNotesReachBoundedModelContext(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"claim":{"lease":"task-secret","task":{"id":"task","instructions":"Revise the proposal"},"entries":[{"id":"review","kind":"review","actor":"owner","payload":{"decision":"request_changes","report_id":"report-one","note":"D1: preserve producer provenance. D4: deny credentials before reading.","lease":"entry-secret"}},{"id":"handover","kind":"handover","payload":{"note":"Continue the portable checkpoint","source_worker_id":"codex-worker","target_worker_id":"claude-worker","checkpoint_id":"checkpoint-one","reason":"quota"}}]}}`))
	}))
	defer server.Close()
	client, err := NewClient(server.URL, "jv_alien_fixture")
	if err != nil {
		t.Fatal(err)
	}
	var claim rp.RuntimeClaim
	if err := client.Call(t.Context(), "POST", "/v1/alien/runtime/worker/claim", nil, &claim); err != nil {
		t.Fatal(err)
	}
	prompt, err := BuildPrompt(claim.Claim, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{"D1: preserve producer provenance", "D4: deny credentials before reading", "request_changes", "report-one", "Continue the portable checkpoint", "codex-worker", "claude-worker", "checkpoint-one", "owner"} {
		if !strings.Contains(prompt, required) {
			t.Errorf("saved review/handover context lost: %s", required)
		}
	}
	for _, secret := range []string{"task-secret", "entry-secret", "jv_alien_fixture"} {
		if strings.Contains(prompt, secret) {
			t.Error("model context contains a protocol credential")
		}
	}
}
