package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"paro/internal/inbox"
	"strings"
	"testing"
	"time"
)

const inboxPilotToken = "123456:abcdefghijklmnopqrstuvwxyz123456789"

func TestIntegrationInboxPilotSearchTagsAndImmutableExport(t *testing.T) {
	admin, app, ctx, other, p, p2 := alienIntegration(t)
	c := inboxTestConnection(t, app, ctx, p)
	var first InboxReceipt
	for n := 1; n <= 112; n++ {
		text := fmt.Sprintf("ordinary source %d", n)
		if n == 1 {
			text = "deep research </script>\n![remote](https://evil.test)"
		}
		r, e := app.ReceiveInboxUpdate(ctx, p, c.Connection.ID, inboxTestRaw(n, n, text, 0), "manual_import")
		if e != nil {
			t.Fatal(e)
		}
		if n == 1 {
			first = r
		}
	}
	page, e := app.InboxItems(ctx, p, InboxQuery{Limit: 50})
	if e != nil || page.Total != 112 || len(page.Items) != 50 || page.NextCursor == "" {
		t.Fatal(page, e)
	}
	next, e := app.InboxItems(ctx, p, InboxQuery{Limit: 50, Before: page.NextCursor})
	if e != nil || len(next.Items) != 50 || next.Items[0].ID == page.Items[0].ID {
		t.Fatal(next, e)
	}
	found, e := app.InboxItems(ctx, p, InboxQuery{Query: "deep research"})
	if e != nil || found.Total != 1 || found.Items[0].ID != first.ItemID {
		t.Fatal(found, e)
	}
	item := found.Items[0]
	in := InboxTagInput{Tags: []string{" Research ", "research"}, ExpectedRevision: 0, VersionID: item.LatestVersionID, Key: ID()}
	tagged, e := app.TagInboxItem(ctx, p, item.ID, in)
	if e != nil || tagged.AnnotationRevision != 1 || tagged.Status != "tagged" || len(tagged.Tags) != 1 {
		t.Fatal(tagged, e)
	}
	if _, e = app.TagInboxItem(ctx, p, item.ID, in); e != nil {
		t.Fatal("idempotent tag", e)
	}
	in.Key = ID()
	if _, e = app.TagInboxItem(ctx, p, item.ID, in); !errors.Is(e, ErrConflict) {
		t.Fatal("stale tags", e)
	}
	if _, e = app.TagInboxItem(other, p2, item.ID, in); !errors.Is(e, ErrNotFound) {
		t.Fatal("foreign tags", e)
	}
	filtered, e := app.InboxItems(ctx, p, InboxQuery{Tag: "research"})
	if e != nil || filtered.Total != 1 {
		t.Fatal(filtered, e)
	}
	exportIn := InboxExportInput{ItemIDs: []string{item.ID}, Key: ID()}
	exp, e := app.CreateInboxExport(ctx, p, exportIn)
	if e != nil || !strings.Contains(exp.Content, "    deep research </script>") || !strings.Contains(exp.Content, "Source history") {
		t.Fatal(exp, e)
	}
	if _, e = app.ReceiveInboxUpdate(ctx, p, c.Connection.ID, inboxTestRaw(200, 1, "changed after export", 1700001000), "manual_import"); e != nil {
		t.Fatal(e)
	}
	again, e := app.CreateInboxExport(ctx, p, exportIn)
	if e != nil || exp.Hash != again.Hash || exp.Content != again.Content || exp.ID != again.ID {
		t.Fatal("export changed", e)
	}
	if _, e = app.InboxExport(other, p2, exp.ID); !errors.Is(e, ErrNotFound) {
		t.Fatal("foreign export", e)
	}
	if _, e = admin.Pool.Exec(ctx, "UPDATE inbox_exports SET content='bad' WHERE id=$1", exp.ID); e == nil {
		t.Fatal("export mutable")
	}
}
func TestIntegrationInboxPilotPollLeaseRecoveryAndSourceBoundary(t *testing.T) {
	admin, app, ctx, other, p, _ := alienIntegration(t)
	c := inboxTestConnection(t, app, ctx, p)
	bot, e := app.SaveInboxBot(ctx, p, c.Connection.ID, inboxPilotToken, inbox.BotInfo{ID: ID(), Username: "fixture_bot"}, []byte("ciphertext"), []byte("nonce"), 1)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = app.InboxBotSecret(other, p, c.Connection.ID); !errors.Is(e, ErrNotFound) {
		t.Fatal("foreign secret", e)
	}
	bot, e = app.SetInboxBotEnabled(ctx, p, c.Connection.ID, true, bot.Bot.Revision)
	if e != nil {
		t.Fatal(e)
	}
	claim, e := app.ClaimInboxPoll(ctx)
	if e != nil || claim == nil {
		t.Fatal(claim, e)
	}
	otherClaim, e := app.ClaimInboxPoll(ctx)
	if e != nil || otherClaim != nil {
		t.Fatal("double poll", otherClaim, e)
	}
	raw := inboxTestRaw(1, 1, "real transport simulation, not real pilot evidence", 0)
	saved, e := app.ReceiveInboxPollUpdate(ctx, *claim, raw)
	if e != nil {
		t.Fatal(e)
	}
	duplicate, e := app.ReceiveInboxPollUpdate(ctx, *claim, raw)
	if e != nil || !duplicate.Duplicate || saved.ItemID != duplicate.ItemID {
		t.Fatal(duplicate, e)
	}
	// Simulate process death after commit, before completing its lease.
	if _, e = admin.Pool.Exec(ctx, "UPDATE inbox_bot_transports SET lease_until=now()-interval '1 second' WHERE connection_id=$1", c.Connection.ID); e != nil {
		t.Fatal(e)
	}
	resumed, e := app.ClaimInboxPoll(ctx)
	if e != nil || resumed == nil || resumed.Offset != 2 {
		t.Fatal(resumed, e)
	}
	if _, e = app.ReceiveInboxPollUpdate(ctx, *claim, inboxTestRaw(2, 2, "stale worker", 0)); !errors.Is(e, ErrConflict) {
		t.Fatal("stale worker admitted", e)
	}
	denied := strings.ReplaceAll(string(inboxTestRaw(2, 2, "private denied text", 0)), `42`, `99`)
	if _, e = app.ReceiveInboxPollUpdate(ctx, *resumed, []byte(denied)); e != nil {
		t.Fatal(e)
	}
	if e = app.FinishInboxPoll(ctx, *resumed, "", time.Second, false); e != nil {
		t.Fatal(e)
	}
	var offset, count int
	if e = admin.Pool.QueryRow(ctx, "SELECT next_offset FROM inbox_bot_transports WHERE connection_id=$1", c.Connection.ID).Scan(&offset); e != nil || offset != 3 {
		t.Fatal(offset, e)
	}
	if e = admin.Pool.QueryRow(ctx, "SELECT count(*) FROM inbox_rejections WHERE connection_id=$1", c.Connection.ID).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
	board, e := app.Inbox(ctx, p)
	if e != nil || len(board.Items) != 1 || board.Items[0].Origin != "telegram_polling" {
		t.Fatal(board, e)
	}
	if e = app.SetInboxConnectionStatus(ctx, p, c.Connection.ID, "disabled"); e != nil {
		t.Fatal(e)
	}
	if _, e = app.ReceiveInboxPollUpdate(ctx, *resumed, raw); !errors.Is(e, ErrConflict) {
		t.Fatal("disabled lease", e)
	}
}
func TestIntegrationInboxPilotEvidenceIsNotInvented(t *testing.T) {
	_, app, ctx, _, p, _ := alienIntegration(t)
	title := "Income experiment owner"
	raw, e := app.CreateProject(ctx, ProjectInput{Title: &title})
	if e != nil {
		t.Fatal(e)
	}
	var project struct{ ID string }
	json.Unmarshal(raw, &project)
	exp, e := app.EnsureInboxExperiment(ctx, p, InboxExperimentInput{IncomeProjectID: project.ID})
	if e != nil || exp.InterviewCount != 0 || exp.StarsEligible || exp.PaymentStatus != "not_connected" || exp.PlannedHoursLow != 40 {
		t.Fatal(exp, e)
	}
	if e = app.StartInboxPilot(ctx, p, "finding lost research"); !errors.Is(e, ErrConflict) {
		t.Fatal("early pilot", e)
	}
	if e = app.AddInboxParticipant(ctx, p, InboxParticipantInput{UserID: "owner", Alias: "owner", Consented: true}); !errors.Is(e, ErrInvalid) {
		t.Fatal("owner counted", e)
	}
	in := InboxExperimentRecordInput{Kind: "interview", Alias: "participant-a", InterviewDate: time.Now().UTC().Format("2006-01-02"), SavedMessagesGap: "Cannot retrieve source history", Notes: "Test fixture only", Evidence: "test evidence", Key: ID()}
	id, e := app.AddInboxExperimentRecord(ctx, p, in)
	if e != nil {
		t.Fatal(e)
	}
	same, e := app.AddInboxExperimentRecord(ctx, p, in)
	if e != nil || id != same {
		t.Fatal(e)
	}
	in.Notes = "changed"
	if _, e = app.AddInboxExperimentRecord(ctx, p, in); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	if _, e = app.AddInboxExperimentRecord(ctx, p, InboxExperimentRecordInput{Kind: "expense", AmountMinor: 1234, Notes: "Test expense", Evidence: "fixture", Key: ID()}); e != nil {
		t.Fatal(e)
	}
	exp, e = app.InboxExperiment(ctx, p)
	if e != nil || exp.InterviewCount != 1 || exp.ExpenseMinor != 1234 || exp.ReturningTesters != 0 || exp.VerifiedPayingUsers != 0 || exp.StarsEligible {
		t.Fatal(exp, e)
	}
}
func TestIntegrationInboxPilotFourteenDayRetentionExcludesFixturesAndInactiveMembers(t *testing.T) {
	admin, app, ctx, _, p, _ := alienIntegration(t)
	title := "Income"
	raw, e := app.CreateProject(ctx, ProjectInput{Title: &title})
	if e != nil {
		t.Fatal(e)
	}
	var income struct{ ID string }
	json.Unmarshal(raw, &income)
	exp, e := app.EnsureInboxExperiment(ctx, p, InboxExperimentInput{IncomeProjectID: income.ID})
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 5; i++ {
		_, e = app.AddInboxExperimentRecord(ctx, p, InboxExperimentRecordInput{Kind: "interview", Alias: fmt.Sprintf("fixture-%d", i), InterviewDate: time.Now().UTC().Format("2006-01-02"), SavedMessagesGap: "test gap", Notes: "Synthetic test, never customer validation", Evidence: "test", Key: ID()})
		if e != nil {
			t.Fatal(e)
		}
	}
	users := []string{ID(), ID(), ID()}
	for i, id := range users {
		if _, e = admin.Pool.Exec(ctx, "INSERT INTO users(id,name,email) VALUES($1,'Test participant',$2)", id, id+"@example.test"); e != nil {
			t.Fatal(e)
		}
		if _, e = admin.Pool.Exec(ctx, "INSERT INTO organization_memberships(organization_id,user_id,role,status) VALUES($1,$2,'viewer','active')", OrganizationID(ctx), id); e != nil {
			t.Fatal(e)
		}
		if e = app.AddInboxParticipant(ctx, p, InboxParticipantInput{UserID: id, Alias: fmt.Sprintf("tester-%d", i), Consented: true}); e != nil {
			t.Fatal(e)
		}
	}
	if e = app.StartInboxPilot(ctx, p, "test gap"); !errors.Is(e, ErrConflict) {
		t.Fatal("unhealthy bot admitted", e)
	}
	c := inboxTestConnection(t, app, ctx, p)
	bot, e := app.SaveInboxBot(ctx, p, c.Connection.ID, inboxPilotToken, inbox.BotInfo{ID: ID(), Username: "fixture_bot"}, []byte("cipher"), []byte("nonce"), 1)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = app.SetInboxBotEnabled(ctx, p, c.Connection.ID, true, bot.Bot.Revision); e != nil {
		t.Fatal(e)
	}
	// Only an isolated test database gets synthetic dates. No production record is modified.
	if _, e = admin.Pool.Exec(ctx, "UPDATE inbox_bot_transports SET last_poll_at=now() WHERE connection_id=$1", c.Connection.ID); e != nil {
		t.Fatal(e)
	}
	if e = app.StartInboxPilot(ctx, p, "test gap"); e != nil {
		t.Fatal(e)
	}
	if e = app.StartInboxPilot(ctx, p, "different gap"); !errors.Is(e, ErrConflict) {
		t.Fatal("pilot definition mutable", e)
	}
	// A separate fixture can be inserted with an earlier start; started definitions cannot be edited.
	otherTitle := "Retention fixture"
	pr, e := app.CreateProject(ctx, ProjectInput{Title: &otherTitle})
	if e != nil {
		t.Fatal(e)
	}
	var earlier struct{ ID string }
	json.Unmarshal(pr, &earlier)
	start := time.Now().UTC().Add(-15 * 24 * time.Hour)
	pastID := ID()
	if _, e = admin.Pool.Exec(ctx, "INSERT INTO inbox_experiments(id,organization_id,project_id,income_project_id,title,offer,created_by,started_at) VALUES($1,$2,$3,$4,'Test','Test','owner',$5)", pastID, OrganizationID(ctx), earlier.ID, income.ID, start); e != nil {
		t.Fatal(e)
	}
	for i, id := range users {
		if _, e = admin.Pool.Exec(ctx, "INSERT INTO inbox_experiment_participants(id,organization_id,experiment_id,user_id,alias,consented_at,created_by) VALUES($1,$2,$3,$4,$5,$6,'owner')", ID(), OrganizationID(ctx), pastID, id, fmt.Sprintf("tester-%d", i), start); e != nil {
			t.Fatal(e)
		}
		for week := 0; week < 2; week++ {
			eligible := week == 0
			_, e = admin.Pool.Exec(ctx, "INSERT INTO inbox_activity(id,organization_id,project_id,user_id,operation,operation_key,eligible,created_at) VALUES($1,$2,$3,$4,'view',$5,$6,$7)", ID(), OrganizationID(ctx), earlier.ID, id, ID(), eligible, start.Add(time.Duration(week*7+1)*24*time.Hour))
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	view, e := app.InboxExperiment(ctx, earlier.ID)
	if e != nil || view.WeeksComplete != 2 || view.ReturningTesters != 0 || view.StarsEligible {
		t.Fatal(view, e)
	}
	// Real eligible second-week events count; fixture events above never did.
	for _, id := range users {
		_, e = admin.Pool.Exec(ctx, "INSERT INTO inbox_activity(id,organization_id,project_id,user_id,operation,operation_key,eligible,created_at) VALUES($1,$2,$3,$4,'view',$5,true,$6)", ID(), OrganizationID(ctx), earlier.ID, id, ID(), start.Add(8*24*time.Hour))
		if e != nil {
			t.Fatal(e)
		}
	}
	for i := 0; i < 5; i++ {
		_, e = app.AddInboxExperimentRecord(ctx, earlier.ID, InboxExperimentRecordInput{Kind: "interview", Alias: fmt.Sprintf("fixture-%d", i), InterviewDate: time.Now().UTC().Format("2006-01-02"), SavedMessagesGap: "test gap", Notes: "test", Evidence: "test", Key: ID()})
		if e != nil {
			t.Fatal(e)
		}
	}
	view, e = app.InboxExperiment(ctx, earlier.ID)
	if e != nil || view.ReturningTesters != 3 || !view.StarsEligible || view.PaymentStatus != "not_connected" {
		t.Fatal(view, e)
	}
	if _, e = admin.Pool.Exec(ctx, "UPDATE organization_memberships SET status='inactive' WHERE organization_id=$1 AND user_id=$2", OrganizationID(ctx), users[0]); e != nil {
		t.Fatal(e)
	}
	view, e = app.InboxExperiment(ctx, earlier.ID)
	if e != nil || view.ReturningTesters != 2 || view.StarsEligible {
		t.Fatal(view, e)
	}
	_ = exp
}
