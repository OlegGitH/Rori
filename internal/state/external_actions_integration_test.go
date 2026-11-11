package state

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

// An external action is journalled once per key, sent only after its approval
// is granted, dispatched at most once, and never changes outcome once settled.
func TestIntegrationExternalActions(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	run := specialistRun(t, s, "external actions")
	input := ExternalActionInput{Kind: ExternalMCP, Target: "srv1/create_note", Summary: "Call MCP tool create_note on Notes", Request: json.RawMessage(`{"tool":"create_note","arguments":{"title":"hello"}}`)}

	key := "jarvis/" + run.ID + "/tool/00/00/work/t00/call00"
	action, err := s.RequestExternalAction(ctx, run.ID, "JOB-1", key, input, "the user asked for a note", true)
	if err != nil || action.Status != "requested" || action.ApprovalStatus != "pending" || action.Ref == "" || action.Kind != ExternalMCP {
		t.Fatalf("action=%+v err=%v", action, err)
	}
	again, err := s.RequestExternalAction(ctx, run.ID, "JOB-1", key, input, "the user asked for a note", true)
	if err != nil || again.ID != action.ID || again.ApprovalRef != action.ApprovalRef {
		t.Fatalf("a redelivery created another action: %+v %v", again, err)
	}
	different := input
	different.Request = json.RawMessage(`{"tool":"create_note","arguments":{"title":"other"}}`)
	if _, err = s.RequestExternalAction(ctx, run.ID, "JOB-1", key, different, "", true); !errors.Is(err, ErrConflict) {
		t.Fatalf("a different request reused the key: %v", err)
	}
	if _, err = s.BeginExternalDispatch(ctx, run.ID, key); !errors.Is(err, ErrConflict) {
		t.Fatalf("an unapproved action was dispatched: %v", err)
	}
	approval, err := s.Approval(ctx, action.ApprovalRef)
	if err != nil || approval.ResourceType != "external_action" || approval.ResourceID != action.ID || approval.RequestedBy != "owner" || approval.Action != "mcp.call" {
		t.Fatalf("approval=%+v err=%v", approval, err)
	}
	decided, err := s.DecideApproval(ctx, approval.ID, "approve")
	if err != nil || decided.Status != "approved" || decided.DeviceJobID != nil {
		t.Fatalf("decided=%+v err=%v", decided, err)
	}
	first, err := s.BeginExternalDispatch(ctx, run.ID, key)
	if err != nil || !first {
		t.Fatalf("first dispatch: %v %v", first, err)
	}
	if first, err = s.BeginExternalDispatch(ctx, run.ID, key); err != nil || first {
		t.Fatalf("a second delivery was told it may send: %v %v", first, err)
	}
	if err = s.SettleExternalAction(ctx, run.ID, key, "completed", "", "", map[string]any{"text": "note 7 created"}); err != nil {
		t.Fatal(err)
	}
	if err = s.SettleExternalAction(ctx, run.ID, key, "completed", "", "", nil); err != nil {
		t.Fatalf("repeating the same outcome must be a no-op: %v", err)
	}
	if err = s.SettleExternalAction(ctx, run.ID, key, "unknown", "", "late", nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("a settled action changed outcome: %v", err)
	}
	settled, err := s.ExternalAction(ctx, key)
	if err != nil || settled.Status != "completed" || !settled.Settled() || settled.DispatchedAt == nil || settled.SettledAt == nil || string(settled.Evidence) != `{"text": "note 7 created"}` {
		t.Fatalf("settled=%+v evidence=%s err=%v", settled, settled.Evidence, err)
	}
	// The database itself refuses to rewrite a request or a settled outcome.
	if _, err = s.Pool.Exec(ctx, "UPDATE external_actions SET request='{}' WHERE id=$1", action.ID); err == nil {
		t.Fatal("the request was rewritten")
	}
	if _, err = s.Pool.Exec(ctx, "UPDATE external_actions SET status='failed' WHERE id=$1", action.ID); err == nil {
		t.Fatal("a settled outcome was rewritten")
	}

	// A denied approval can never be dispatched, and an action that needs no
	// approval can be dispatched at once and verified by the provider.
	deniedKey := "jarvis/" + run.ID + "/tool/00/00/work/t00/call01"
	denied, err := s.RequestExternalAction(ctx, run.ID, "JOB-1", deniedKey, input, "again", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.DecideApproval(ctx, denied.ApprovalRef, "deny"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.BeginExternalDispatch(ctx, run.ID, deniedKey); !errors.Is(err, ErrConflict) {
		t.Fatalf("a denied action was dispatched: %v", err)
	}
	if err = s.SettleExternalAction(ctx, run.ID, deniedKey, "denied", "", "the human operator denied this action", nil); err != nil {
		t.Fatal(err)
	}
	verifiedKey := "jarvis/" + run.ID + "/tool/00/00/work/t00/call02"
	refund := ExternalActionInput{Kind: ExternalReconcile, Target: "stripe/refund.create", Summary: "Refund 500 of pi_1", Request: json.RawMessage(`{"provider":"stripe","operation_type":"refund.create","payload":{"payment_intent":"pi_1","amount":500}}`)}
	open, err := s.RequestExternalAction(ctx, run.ID, "JOB-1", verifiedKey, refund, "", false)
	if err != nil || open.ApprovalRef != "" {
		t.Fatalf("open=%+v err=%v", open, err)
	}
	if first, err = s.BeginExternalDispatch(ctx, run.ID, verifiedKey); err != nil || !first {
		t.Fatalf("dispatch without approval: %v %v", first, err)
	}
	if err = s.NoteExternalID(ctx, verifiedKey, "op-1"); err != nil {
		t.Fatal(err)
	}
	if err = s.SettleExternalAction(ctx, run.ID, verifiedKey, "verified", "op-1", "", map[string]any{"entities": []string{"re_9"}}); err != nil {
		t.Fatal(err)
	}
	verified, err := s.ExternalActions(ctx, "verified", 10)
	if err != nil || len(verified) == 0 || verified[0].ExternalID != "op-1" || verified[0].Target != "stripe/refund.create" {
		t.Fatalf("verified=%+v err=%v", verified, err)
	}
	if _, err = s.RequestExternalAction(ctx, run.ID, "JOB-1", "k", ExternalActionInput{Kind: "shell", Target: "x", Request: json.RawMessage(`{}`)}, "", false); !errors.Is(err, ErrInvalid) {
		t.Fatalf("an unknown kind was journalled: %v", err)
	}
	if _, err = s.ExternalAction(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing action: %v", err)
	}
}
