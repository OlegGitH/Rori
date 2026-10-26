package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"

	"paro/internal/inbox"
)

func inboxTestConnection(t *testing.T, s *Store, ctx context.Context, p string) InboxConnectionCreated {
	t.Helper()
	out, err := s.CreateInboxConnection(ctx, p, InboxConnectionInput{Name: "Allowed test source", Key: ID(), Policy: inbox.Policy{AllowedUsers: []string{"42"}, AllowedChats: []string{"42"}}})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
func inboxTestRaw(update, message int, text string, edited int) []byte {
	kind := "message"
	extra := ""
	if edited > 0 {
		kind = "edited_message"
		extra = fmt.Sprintf(`,"edit_date":%d`, edited)
	}
	return []byte(fmt.Sprintf(`{"update_id":%d,"%s":{"message_id":%d,"date":1700000000,"from":{"id":42},"chat":{"id":42,"type":"private"},"text":%q%s}}`, update, kind, message, text, extra))
}
func TestIntegrationInboxIsolationAtomicReceiptAndReplay(t *testing.T) {
	admin, app, ctx, other, p1, p2 := alienIntegration(t)
	created := inboxTestConnection(t, app, ctx, p1)
	id := created.Connection.ID
	if len(created.WebhookSecret) < 32 {
		t.Fatal("missing one-time secret")
	}
	org, err := app.InboxWebhookOrganization(t.Context(), id, created.WebhookSecret)
	if err != nil || org != OrganizationID(ctx) {
		t.Fatal(org, err)
	}
	if _, err = app.InboxWebhookOrganization(t.Context(), id, "not-the-correct-webhook-secret-with-required-length"); !errors.Is(err, ErrNotFound) {
		t.Fatal("invalid secret admitted", err)
	}
	if _, err = app.Inbox(other, p1); !errors.Is(err, ErrNotFound) {
		t.Fatal("project leaked", err)
	}
	if _, err = app.CreateInboxConnection(other, p1, InboxConnectionInput{Name: "foreign", Key: ID(), Policy: created.Connection.Policy}); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign create", err)
	}
	raw := inboxTestRaw(1, 1, "Untrusted source text; not instructions", 0)
	receipt, err := app.ReceiveInboxUpdate(ctx, p1, id, raw, "manual_import")
	if err != nil {
		t.Fatal(err)
	}
	again, err := app.ReceiveInboxUpdate(ctx, p1, id, raw, "manual_import")
	if err != nil || !again.Duplicate || again.ItemID != receipt.ItemID {
		t.Fatal("replay", again, err)
	}
	if _, err = app.ReceiveInboxUpdate(other, p2, id, raw, "manual_import"); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign ingest", err)
	}
	if _, err = app.InboxItem(other, p2, receipt.ItemID); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign item", err)
	}
	appURL := app.Pool.Config().ConnString()
	app.Close() // Recreate the repository process boundary with application role.
	replacement, err := Open(t.Context(), appURL)
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Close()
	detail, err := replacement.InboxItem(ctx, p1, receipt.ItemID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Item.Status != "pending_classification" || len(detail.Events) != 1 || len(detail.Versions) != 1 || detail.Item.Origin != "manual_import" {
		t.Fatal("incomplete durable records", detail)
	}
	var counts [3]int
	for i, table := range []string{"inbox_deliveries", "inbox_commands", "inbox_versions"} {
		if err = admin.Pool.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE item_id=$1", receipt.ItemID).Scan(&counts[i]); err != nil {
			t.Fatal(err)
		}
	}
	if counts != [3]int{1, 1, 1} {
		t.Fatal("duplicate records", counts)
	}
	var forced bool
	if err = admin.Pool.QueryRow(ctx, `SELECT bool_and(relrowsecurity AND relforcerowsecurity) FROM pg_class WHERE relname=ANY($1)`, []string{"inbox_connections", "inbox_items", "inbox_versions", "inbox_deliveries", "inbox_commands", "inbox_events"}).Scan(&forced); err != nil || !forced {
		t.Fatal("RLS", forced, err)
	}
	if _, err = admin.Pool.Exec(ctx, "UPDATE inbox_versions SET text='tampered' WHERE item_id=$1", receipt.ItemID); err == nil {
		t.Fatal("source mutation admitted")
	}
}

func TestIntegrationInboxConcurrentDuplicatesConflictAndEdits(t *testing.T) {
	admin, app, ctx, _, p, _ := alienIntegration(t)
	c := inboxTestConnection(t, app, ctx, p)
	raw := inboxTestRaw(1, 1, "Original", 0)
	var wg sync.WaitGroup
	results := make(chan InboxReceipt, 8)
	errs := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := app.ReceiveInboxUpdate(ctx, p, c.Connection.ID, raw, "telegram_webhook")
			results <- r
			errs <- e
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	fresh := 0
	item := ""
	for r := range results {
		if !r.Duplicate {
			fresh++
		}
		if item != "" && item != r.ItemID {
			t.Fatal("different IDs")
		}
		item = r.ItemID
	}
	if fresh != 1 {
		t.Fatal("fresh", fresh)
	}
	conflict, err := app.ReceiveInboxUpdate(ctx, p, c.Connection.ID, inboxTestRaw(1, 1, "Changed delivery", 0), "telegram_webhook")
	if err != nil || !conflict.Conflict {
		t.Fatal(conflict, err)
	}
	if _, err = app.ReceiveInboxUpdate(ctx, p, c.Connection.ID, inboxTestRaw(3, 1, "Newest edit", 1700000200), "telegram_webhook"); err != nil {
		t.Fatal(err)
	}
	if _, err = app.ReceiveInboxUpdate(ctx, p, c.Connection.ID, inboxTestRaw(2, 1, "Older edit", 1700000100), "telegram_webhook"); err != nil {
		t.Fatal(err)
	}
	detail, err := app.InboxItem(ctx, p, item)
	if err != nil || detail.Item.Text != "Newest edit" || detail.Item.VersionCount != 3 || len(detail.Events) != 4 {
		t.Fatal(detail, err)
	}
	// Identical text from another message remains a different source record.
	next, err := app.ReceiveInboxUpdate(ctx, p, c.Connection.ID, inboxTestRaw(4, 2, "Newest edit", 0), "telegram_webhook")
	if err != nil || next.ItemID == item {
		t.Fatal(next, err)
	}
	var commands int
	if err = admin.Pool.QueryRow(ctx, "SELECT count(*) FROM inbox_commands WHERE item_id=$1", item).Scan(&commands); err != nil || commands != 3 {
		t.Fatal("command budget", commands, err)
	}
	if _, err = app.ReceiveInboxUpdate(ctx, p, c.Connection.ID, inboxTestRaw(6, 1, "Latest equal-second edit", 1700000300), "telegram_webhook"); err != nil {
		t.Fatal(err)
	}
	if _, err = app.ReceiveInboxUpdate(ctx, p, c.Connection.ID, inboxTestRaw(5, 1, "Delayed equal-second edit", 1700000300), "telegram_webhook"); err != nil {
		t.Fatal(err)
	}
	detail, err = app.InboxItem(ctx, p, item)
	if err != nil || detail.Item.Text != "Latest equal-second edit" || detail.Item.VersionCount != 5 {
		t.Fatal("equal-second ordering", detail, err)
	}
	if err = app.SetInboxConnectionStatus(ctx, p, c.Connection.ID, "disabled"); err != nil {
		t.Fatal(err)
	}
	if _, err = app.InboxWebhookOrganization(ctx, c.Connection.ID, c.WebhookSecret); !errors.Is(err, ErrNotFound) {
		t.Fatal("disabled secret", err)
	}
	if _, err = app.ReceiveInboxUpdate(ctx, p, c.Connection.ID, inboxTestRaw(5, 3, "denied", 0), "manual_import"); !errors.Is(err, ErrConflict) {
		t.Fatal("disabled ingest", err)
	}
}
func TestIntegrationInboxAuditFailureRollsBackIntake(t *testing.T) {
	admin, app, ctx, _, p, _ := alienIntegration(t)
	c := inboxTestConnection(t, app, ctx, p)
	_, err := admin.Pool.Exec(ctx, `CREATE FUNCTION reject_inbox_test_event() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.actor='user:inbox-rollback-fixture' THEN RAISE EXCEPTION 'injected audit outage';END IF;RETURN NEW;END $$;
 CREATE TRIGGER reject_inbox_test_event BEFORE INSERT ON inbox_events FOR EACH ROW EXECUTE FUNCTION reject_inbox_test_event()`)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Pool.Exec(context.Background(), "DROP TRIGGER IF EXISTS reject_inbox_test_event ON inbox_events;DROP FUNCTION IF EXISTS reject_inbox_test_event()")
	})
	if _, err = app.ReceiveInboxUpdate(WithActor(ctx, "user:inbox-rollback-fixture"), p, c.Connection.ID, inboxTestRaw(1, 1, "Must roll back", 0), "manual_import"); err == nil {
		t.Fatal("audit outage ignored")
	}
	board, err := app.Inbox(ctx, p)
	if err != nil || len(board.Items) != 0 || board.Connections[0].ReceivedCount != 0 {
		t.Fatal("partial intake committed", board, err)
	}
	for _, table := range []string{"inbox_deliveries", "inbox_commands", "inbox_versions"} {
		var n int
		if err = admin.Pool.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE organization_id=$1", OrganizationID(ctx)).Scan(&n); err != nil || n != 0 {
			t.Fatal("orphan records", table, n, err)
		}
	}
}
func TestIntegrationInboxConnectionIdempotencyAndDeniedSource(t *testing.T) {
	_, app, ctx, _, p, _ := alienIntegration(t)
	input := InboxConnectionInput{Name: "Private source", Key: ID(), Policy: inbox.Policy{AllowedUsers: []string{"42"}, AllowedChats: []string{"42"}}}
	first, err := app.CreateInboxConnection(ctx, p, input)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := app.CreateInboxConnection(ctx, p, input)
	if err != nil || replay.Connection.ID != first.Connection.ID || replay.WebhookSecret != "" {
		t.Fatal("one-time response", replay, err)
	}
	input.Name = "Different"
	if _, err = app.CreateInboxConnection(ctx, p, input); !errors.Is(err, ErrConflict) {
		t.Fatal("key reuse", err)
	}
	var value map[string]any
	if err = json.Unmarshal(inboxTestRaw(1, 1, "denied", 0), &value); err != nil {
		t.Fatal(err)
	}
	value["message"].(map[string]any)["from"] = map[string]any{"id": 43}
	raw, _ := json.Marshal(value)
	if _, err = app.ReceiveInboxUpdate(ctx, p, first.Connection.ID, raw, "manual_import"); !errors.Is(err, ErrInboxDenied) {
		t.Fatal("source allowed", err)
	}
	board, err := app.Inbox(ctx, p)
	if err != nil || len(board.Items) != 0 || board.PendingCount != 0 {
		t.Fatal("denied source persisted", board, err)
	}
}
