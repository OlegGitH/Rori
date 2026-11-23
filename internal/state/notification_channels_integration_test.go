package state

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
)

func channelProject(t *testing.T, s *Store, title string) (id, ref string) {
	t.Helper()
	raw, err := s.CreateProject(context.Background(), ProjectInput{Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	var project struct{ ID, Ref string }
	if err = json.Unmarshal(raw, &project); err != nil {
		t.Fatal(err)
	}
	return project.ID, project.Ref
}

func newChannel(t *testing.T, s *Store, project string, categories ...string) NotificationChannel {
	t.Helper()
	channel, err := s.CreateNotificationChannel(context.Background(), project, NotificationChannelInput{ID: ID(), Kind: ChannelWebhook, Name: "Hook",
		Config: json.RawMessage(`{"url":"https://hooks.example.com/x"}`), Categories: categories})
	if err != nil {
		t.Fatal(err)
	}
	return channel
}

// A channel sees the events of its own project in the categories it chose,
// including approvals that belong to the project only through the run that
// asked for them, and never the events of another project.
func TestIntegrationNotificationChannelEventRouting(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	projectID, projectRef := channelProject(t, s, "Routed project")
	otherID, _ := channelProject(t, s, "Other project")

	// Other suites seed events with timestamp-sized IDs; start below them.
	var before int64
	if err := s.Pool.QueryRow(ctx, "SELECT COALESCE(max(id),0) FROM events WHERE id<1000000000000000").Scan(&before); err != nil {
		t.Fatal(err)
	}
	attention := newChannel(t, s, projectRef, "approvals", "attention")
	everything := newChannel(t, s, projectID, notificationCategories...)
	other := newChannel(t, s, otherID, notificationCategories...)
	if attention.ProjectID != projectID || attention.ProjectRef != projectRef || attention.Ref == "" {
		t.Fatalf("channel = %+v", attention)
	}

	raw, err := s.CreateSession(ctx, "routing")
	if err != nil {
		t.Fatal(err)
	}
	var session struct{ ID string }
	_ = json.Unmarshal(raw, &session)
	config := integrationConfig()
	run, err := s.Submit(ctx, Submit{SessionID: session.ID, Message: "routing", ProjectID: projectID, Key: ID()}, config)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.StartRun(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Finish(ctx, run.ID, "failed", "", "integration fixture closed") })

	// An external action asks for approval; its approval event carries no run,
	// so the project is found through the approval's operation key.
	key := "jarvis/" + run.ID + "/tool/00/00/work/t00/call00"
	action, err := s.RequestExternalAction(ctx, run.ID, "JOB-1", key, ExternalActionInput{Kind: ExternalMCP, Target: "srv/tool", Request: json.RawMessage(`{"tool":"t"}`)}, "needed", true)
	if err != nil || action.ApprovalRef == "" {
		t.Fatalf("action=%+v err=%v", action, err)
	}
	if _, err = s.DecideApproval(ctx, action.ApprovalRef, "approve"); err != nil {
		t.Fatal(err)
	}
	if err = s.SettleExternalAction(ctx, run.ID, key, "unknown", "", "answer lost", nil); err != nil {
		t.Fatal(err)
	}

	types := func(c NotificationChannel) []string {
		events, _, err := s.PendingChannelEvents(ctx, c, 100)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, e := range events {
			out = append(out, e.Type+"/"+e.Category)
		}
		return out
	}
	// The channels were created before these events, so they are all pending.
	for _, c := range []*NotificationChannel{&attention, &everything, &other} {
		c.CursorEventID = before
	}
	got := types(attention)
	for _, want := range []string{"approval.requested/approvals", "approval.approved/approvals", "external_action.unknown/attention"} {
		if !slices.Contains(got, want) {
			t.Errorf("attention channel missed %s: %v", want, got)
		}
	}
	for _, event := range got {
		if event == "run.started/tasks" || event == "external_action.requested/" {
			t.Errorf("attention channel received %s", event)
		}
	}
	if all := types(everything); !slices.Contains(all, "run.started/tasks") {
		t.Errorf("all-categories channel missed the run: %v", all)
	}
	if got = types(other); slices.ContainsFunc(got, func(e string) bool { return e[:8] == "approval" || e[:8] == "external" }) {
		t.Errorf("another project's events leaked into a channel: %v", got)
	}
}

func TestIntegrationNotificationChannelLifecycle(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	_, projectRef := channelProject(t, s, "Lifecycle project")
	c := newChannel(t, s, projectRef, "attention")

	cursor, claimed, err := s.ClaimNotificationChannel(ctx, c.ID)
	if err != nil || !claimed || cursor != c.CursorEventID {
		t.Fatalf("claim = %d %v %v", cursor, claimed, err)
	}
	if _, claimed, _ = s.ClaimNotificationChannel(ctx, c.ID); claimed {
		t.Fatal("a leased channel was claimed twice")
	}
	due, err := s.DueNotificationChannels(ctx)
	if err != nil || slices.ContainsFunc(due, func(d NotificationChannel) bool { return d.ID == c.ID }) {
		t.Fatalf("a leased channel is due: %v", err)
	}
	if err = s.RecordChannelScan(ctx, c.ID, cursor+500); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.NotificationChannel(ctx, projectRef, c.Ref); got.CursorEventID != cursor+500 || got.NextAttemptAt != nil {
		t.Fatalf("scan: %+v", got)
	}
	if err = s.RecordChannelDelivery(ctx, c.ID, cursor+10, false, "HTTP 500"); err != nil {
		t.Fatal(err)
	}
	failed, _ := s.NotificationChannel(ctx, projectRef, c.ID)
	if failed.ConsecutiveFailures != 1 || failed.NextAttemptAt == nil || failed.LastStatus != "HTTP 500" || failed.CursorEventID != cursor+500 {
		t.Fatalf("failure: %+v", failed)
	}
	paused, resumed := "paused", "active"
	if _, err = s.UpdateNotificationChannel(ctx, projectRef, c.ID, NotificationChannelPatch{Status: &paused}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.UpdateNotificationChannel(ctx, projectRef, c.ID, NotificationChannelPatch{Status: &resumed}); err != nil || got.ConsecutiveFailures != 0 || got.NextAttemptAt != nil {
		t.Fatalf("resume must clear the back-off: %+v %v", got, err)
	}
	interval := 600
	if err = s.RecordChannelDelivery(ctx, c.ID, cursor+600, true, "HTTP 200"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.UpdateNotificationChannel(ctx, projectRef, c.ID, NotificationChannelPatch{MinIntervalSeconds: &interval}); err != nil || got.MinIntervalSeconds != 600 || got.CursorEventID != cursor+600 {
		t.Fatalf("update: %+v %v", got, err)
	}

	// Limits, validation and removal.
	bad := []NotificationChannelInput{
		{ID: ID(), Kind: "sms", Name: "x", Config: json.RawMessage(`{}`), Categories: []string{"tasks"}},
		{ID: ID(), Kind: ChannelWebhook, Name: "x", Config: json.RawMessage(`{}`), Categories: []string{}},
		{ID: ID(), Kind: ChannelWebhook, Name: "x", Config: json.RawMessage(`{}`), Categories: []string{"tasks", "tasks"}},
		{ID: ID(), Kind: ChannelWebhook, Name: "x", Config: json.RawMessage(`not json`), Categories: []string{"tasks"}},
	}
	for i, in := range bad {
		if _, err = s.CreateNotificationChannel(ctx, projectRef, in); !errors.Is(err, ErrInvalid) {
			t.Errorf("invalid input %d: %v", i, err)
		}
	}
	if _, err = s.CreateNotificationChannel(ctx, "no-such-project", NotificationChannelInput{ID: ID(), Kind: ChannelWebhook, Name: "x", Config: json.RawMessage(`{}`), Categories: []string{"tasks"}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown project: %v", err)
	}
	for i := 1; i < maxChannelsPerProject; i++ {
		newChannel(t, s, projectRef, "tasks")
	}
	if _, err = s.CreateNotificationChannel(ctx, projectRef, NotificationChannelInput{ID: ID(), Kind: ChannelWebhook, Name: "one too many", Config: json.RawMessage(`{}`), Categories: []string{"tasks"}}); !errors.Is(err, ErrConflict) {
		t.Errorf("channel limit: %v", err)
	}
	if err = s.DeleteNotificationChannel(ctx, projectRef, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.NotificationChannel(ctx, projectRef, c.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted channel: %v", err)
	}
	if _, err = s.NotificationChannels(ctx, "no-such-project"); !errors.Is(err, ErrNotFound) {
		t.Errorf("list of an unknown project: %v", err)
	}
}
