package connector

import "testing"

func TestExpiredOAuthRequiresSignInRatherThanGenericRetry(t *testing.T) {
	for _, message := range []string{
		"Failed to authenticate: OAuth session expired and could not be refreshed",
		"OAuth session expired; quota status unavailable",
		"refresh token has expired",
	} {
		if got := ClassifyFailure(message); got != "sign_in" {
			t.Errorf("%q classified as %q; want sign_in", message, got)
		}
	}
	if got := ClassifyFailure("worker admission window expired"); got != "client_error" {
		t.Fatalf("an execution-window expiry must not request account sign-in: %s", got)
	}
}

func TestClaudeExpiredOAuthStreamRetainsTheSignInBlocker(t *testing.T) {
	var state Snapshot
	parseEvent("claude", []byte(`{"type":"result","is_error":true,"result":"Failed to authenticate: OAuth session expired and could not be refreshed"}`), &state)
	if state.ErrorCode != "sign_in" {
		t.Fatalf("expired Claude session must be shown as sign_in, got %q", state.ErrorCode)
	}
}
