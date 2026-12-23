package state

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestIntegrationWorkOSWebhookIsIdempotentAndOrdered(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	if err := Migrate(ctx, url); err != nil {
		t.Fatal(err)
	}
	store, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	suffix := ID()
	data, _ := json.Marshal(map[string]any{
		"id": "membership_" + suffix, "user_id": "user_" + suffix,
		"organization_id": "organization_" + suffix, "role": map[string]string{"slug": "operator"},
	})
	now := time.Now().UTC()
	deleted := WorkOSEvent{ID: "event-delete-" + suffix, Event: "organization_membership.deleted", CreatedAt: now, Data: data}
	if err = store.ApplyWorkOSEvent(ctx, deleted, []byte("delete-"+suffix)); err != nil {
		t.Fatal(err)
	}
	// An older creation delivered after deletion must not reactivate access.
	created := WorkOSEvent{ID: "event-create-" + suffix, Event: "organization_membership.created", CreatedAt: now.Add(-time.Minute), Data: data}
	if err = store.ApplyWorkOSEvent(ctx, created, []byte("create-"+suffix)); err != nil {
		t.Fatal(err)
	}
	if err = store.ApplyWorkOSEvent(ctx, created, []byte("create-"+suffix)); err != nil {
		t.Fatalf("duplicate delivery was not idempotent: %v", err)
	}
	var status string
	if err = store.Pool.QueryRow(ctx, "SELECT status FROM organization_memberships WHERE external_id=$1", "membership_"+suffix).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "inactive" {
		t.Fatalf("older membership event changed status to %q", status)
	}
	updated := WorkOSEvent{ID: "event-update-" + suffix, Event: "organization_membership.updated", CreatedAt: now.Add(time.Minute), Data: data}
	if err = store.ApplyWorkOSEvent(ctx, updated, []byte("update-"+suffix)); err != nil {
		t.Fatal(err)
	}
	if err = store.Pool.QueryRow(ctx, "SELECT status FROM organization_memberships WHERE external_id=$1", "membership_"+suffix).Scan(&status); err != nil || status != "active" {
		t.Fatalf("newer membership status=%q err=%v", status, err)
	}
}
