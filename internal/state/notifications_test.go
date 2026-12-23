package state

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/OlegGitH/Rori/internal/model"
	"github.com/jackc/pgx/v5"
	"strconv"
	"strings"
	"testing"
)

func TestNotificationValidation(t *testing.T) {
	for _, in := range []NotificationPreferences{{}, {Categories: []string{"unknown"}}, {Categories: []string{"tasks", "tasks"}}} {
		if validNotificationPreferences(in) {
			t.Fatal(in)
		}
	}
	if !validNotificationPreferences(NotificationPreferences{Categories: []string{}}) {
		t.Fatal("cannot mute all")
	}
	s := &Store{}
	if e := s.ReadNotifications(context.Background(), "owner", []string{"not-an-id"}); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	if _, e := s.EventFeed(context.Background(), "owner", EventFeedFilter{Limit: 101}); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
}
func TestIntegrationNotificationsProvenanceAndIsolation(t *testing.T) {
	admin, app, ctx, other, project, _ := alienIntegration(t)
	user := ID()
	if _, e := admin.Pool.Exec(ctx, "INSERT INTO users(id,name,email,role) VALUES($1,'Viewer',$2,'viewer')", user, user+"@fixture.local"); e != nil {
		t.Fatal(e)
	}
	if _, e := admin.Pool.Exec(ctx, "INSERT INTO organization_memberships(organization_id,user_id,role) VALUES($1,$2,'viewer')", OrganizationID(ctx), user); e != nil {
		t.Fatal(e)
	}
	credential := ID()
	if _, e := app.CreateCredential(ctx, credential, CredentialInput{Provider: "openai", Label: "Task key", Ciphertext: []byte("SECRET-ENVELOPE"), Nonce: []byte("fixture"), LastFour: "ABCD", KeyVersion: 1}); e != nil {
		t.Fatal(e)
	}
	run := specialistRunIn(t, app, ctx, "Notification fixture")
	if _, e := admin.Pool.Exec(ctx, "UPDATE runs SET project_id=$1 WHERE id=$2", project, run.ID); e != nil {
		t.Fatal(e)
	}
	job, e := app.EnsureJob(ctx, run.ID, "work", "engineering", "", Assignment{Objective: "fixture", SuccessCriteria: []string{"done"}})
	if e != nil {
		t.Fatal(e)
	}
	completeAttempt(t, ctx, app, run.ID, "generation", job, AttemptPlan{ModelRef: "openai::gpt-4.1", CredentialRef: credential, EstimatedUSD: .1}, 1000, 200)
	if e = app.SaveGeneration(ctx, run.ID, "generation", "duplicate", &model.Response{ID: "saved"}, "", false); e != nil {
		t.Fatal(e)
	}
	if e = app.tx(ctx, func(tx pgx.Tx) error {
		return event(ctx, tx, run.ID, "worker", "fixture.private", run.ID, map[string]string{"api_key": "NEVER-EXPOSE", "prompt": "PRIVATE-PROMPT"})
	}); e != nil {
		t.Fatal(e)
	}
	f := EventFeedFilter{Limit: 100, RunID: run.ID}
	feed, e := app.EventFeed(ctx, "owner", f)
	if e != nil {
		t.Fatal(e)
	}
	var done, started FeedEvent
	count := 0
	for _, v := range feed.Items {
		if v.ProjectID != project {
			t.Fatal("missing project", v)
		}
		if v.Type == "model.completed" {
			done = v
			count++
		}
		if v.Type == "model.started" {
			started = v
		}
	}
	if count != 1 || done.JobID != job || done.JobRef == "" || done.CredentialRef != credential || done.CredentialLabel != "Task key" || done.Model != "openai::gpt-4.1" || done.InputTokens == nil || *done.InputTokens != 1000 || done.OutputTokens == nil || *done.OutputTokens != 200 || done.CostUSD == nil || *done.CostUSD <= 0 {
		t.Fatalf("bad completion %+v", done)
	}
	if started.InputTokens != nil || started.CostUSD != nil || started.ReservedUSD == nil || *started.ReservedUSD != .1 {
		t.Fatalf("start confused with consumption %+v", started)
	}
	raw, _ := json.Marshal(feed)
	for _, secret := range []string{"SECRET-ENVELOPE", "NEVER-EXPOSE", "PRIVATE-PROMPT", "ciphertext", "ABCD"} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("unsafe projection", secret)
		}
	}
	if e = app.ReadNotifications(ctx, "owner", []string{done.ID, done.ID}); e != nil {
		t.Fatal(e)
	}
	if e = app.ReadNotifications(ctx, "owner", []string{done.ID}); e != nil {
		t.Fatal(e)
	}
	unread := f
	unread.UnreadOnly = true
	first, e := app.EventFeed(ctx, "owner", unread)
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range first.Items {
		if v.ID == done.ID {
			t.Fatal("read not persisted")
		}
	}
	second, e := app.EventFeed(ctx, user, unread)
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, v := range second.Items {
		if v.ID == done.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("another user's read state leaked")
	}

	if e = app.ReadNotifications(ctx, user, []string{started.ID}); e != nil {
		t.Fatal(e)
	}
	if e = app.tx(ctx, func(tx pgx.Tx) error {
		if e := bindNotificationUser(ctx, tx, "owner"); e != nil {
			return e
		}
		var count int
		if e := tx.QueryRow(ctx, "SELECT count(*) FROM notification_reads WHERE user_id=$1", user).Scan(&count); e != nil {
			return e
		}
		if count != 0 {
			t.Fatal("database RLS exposed another user's reads")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if e = app.tx(ctx, func(tx pgx.Tx) error {
		var count int
		if e := tx.QueryRow(ctx, "SELECT count(*) FROM notification_reads").Scan(&count); e != nil {
			return e
		}
		if count != 0 {
			t.Fatal("user context leaked across transactions")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	foreign, e := app.EventFeed(other, "owner", EventFeedFilter{Limit: 10})
	if e != nil || len(foreign.Items) == 0 {
		t.Fatal(foreign, e)
	}
	if e = app.ReadNotifications(ctx, "owner", []string{started.ID, foreign.Items[0].ID}); !errors.Is(e, ErrNotFound) {
		t.Fatal("cross-tenant read receipt", e)
	}
	check, e := app.EventFeed(ctx, "owner", f)
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range check.Items {
		if v.ID == started.ID && v.Read {
			t.Fatal("partial read committed")
		}
	}
	if _, e = app.SetNotificationPreferences(ctx, "owner", NotificationPreferences{Categories: []string{}}); e != nil {
		t.Fatal(e)
	}
	muted, e := app.EventFeed(ctx, "owner", EventFeedFilter{Limit: 10, NotificationsOnly: true})
	if e != nil || len(muted.Items) != 0 || muted.UnreadCount != 0 {
		t.Fatal(muted, e)
	}
	unchanged, e := app.EventFeed(ctx, user, EventFeedFilter{Limit: 10, NotificationsOnly: true})
	if e != nil || len(unchanged.Items) == 0 {
		t.Fatal("preferences leaked", unchanged, e)
	}
	reopened, e := Open(t.Context(), app.Pool.Config().ConnString())
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	persisted, e := reopened.EventFeed(ctx, "owner", f)
	if e != nil || len(persisted.Preferences.Categories) != 0 || len(persisted.Items) != len(feed.Items) {
		t.Fatal(persisted, e)
	}
	page, e := app.EventFeed(ctx, user, EventFeedFilter{Limit: 2, RunID: run.ID})
	if e != nil || !page.HasMore {
		t.Fatal(page, e)
	}
	before, _ := strconv.ParseInt(page.NextBefore, 10, 64)
	next, e := app.EventFeed(ctx, user, EventFeedFilter{Limit: 2, RunID: run.ID, Before: before})
	if e != nil {
		t.Fatal(e)
	}
	for _, a := range page.Items {
		for _, b := range next.Items {
			if a.ID == b.ID {
				t.Fatal("duplicate page")
			}
		}
	}
	for _, table := range []string{"notification_reads", "notification_preferences"} {
		var enabled, forced bool
		if e = admin.Pool.QueryRow(ctx, "SELECT relrowsecurity,relforcerowsecurity FROM pg_class WHERE relname=$1", table).Scan(&enabled, &forced); e != nil || !enabled || !forced {
			t.Fatal("RLS", table, e)
		}
	}
}

func TestIntegrationNotificationsCredentialTenantConstraint(t *testing.T) {
	admin, app, ctx, other, _, _ := alienIntegration(t)
	foreignID := ID()
	if _, e := app.CreateCredential(other, foreignID, CredentialInput{Provider: "openai", Label: "Foreign", Ciphertext: []byte("sealed"), Nonce: []byte("n"), LastFour: "test", KeyVersion: 1}); e != nil {
		t.Fatal(e)
	}
	run := specialistRunIn(t, app, ctx, "credential isolation")
	if e := app.PrepareGeneration(ctx, run.ID, "foreign", "jarvis", "", model.Request{}); e != nil {
		t.Fatal(e)
	}
	if _, e := app.BeginAttemptOn(ctx, run.ID, "foreign", AttemptPlan{ModelRef: "openai::gpt-4.1", CredentialRef: foreignID}); !errors.Is(e, ErrNotFound) {
		t.Fatal("cross-organization credential selected", e)
	}
	token, e := app.BeginAttemptOn(ctx, run.ID, "foreign", AttemptPlan{ModelRef: "openai::gpt-4.1", CredentialRef: "environment:openai"})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = admin.Pool.Exec(ctx, "UPDATE job_attempts SET credential_ref=$1 WHERE id=$2", foreignID, token); e == nil {
		t.Fatal("database allowed foreign credential provenance")
	}
}

func TestIntegrationNotificationsAlienHandoff(t *testing.T) {
	_, app, ctx, _, project, _ := alienIntegration(t)
	agent, identity, _ := mustAlien(t, app, ctx, project)
	id, e := app.CreateAlienTask(ctx, testAlienTask(agent, project))
	if e != nil {
		t.Fatal(e)
	}
	claim, e := app.ClaimAlienTask(ctx, identity, id)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = app.SaveAlienProgress(ctx, identity, id, "report", AlienProgress{Key: "handoff", Lease: claim.Lease, Summary: "Ready for user review", Tests: []string{"fixture only"}}); e != nil {
		t.Fatal(e)
	}
	feed, e := app.EventFeed(ctx, "owner", EventFeedFilter{Limit: 10, Kind: "alien.report_saved", NotificationsOnly: true})
	if e != nil || len(feed.Items) != 1 {
		t.Fatal(feed, e)
	}
	item := feed.Items[0]
	if item.AlienTaskID != id || item.AlienTaskRef != claim.Task.Ref || item.ProjectID != project || item.Category != "tasks" {
		t.Fatalf("handoff lost task identity: %+v", item)
	}
}
