package state

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"testing"
)

func TestIntegrationReadinessCountsOnlyFreshOrganizationDevices(t *testing.T) {
	admin, app, ctx, other, _, _ := alienIntegration(t)
	add := func(scope context.Context, name, status, age string) {
		public, _, err := ed25519.GenerateKey(nil)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := app.RegisterDevice(scope, RegisterDeviceInput{Name: name, Hostname: "readiness.local", Platform: "linux", Version: "test", PublicKey: base64.RawStdEncoding.EncodeToString(public), Capabilities: []string{"command.run"}})
		if err != nil {
			t.Fatal(err)
		}
		var record struct {
			ID string `json:"id"`
		}
		if err = json.Unmarshal(raw, &record); err != nil {
			t.Fatal(err)
		}
		if _, err = admin.Pool.Exec(t.Context(), `UPDATE devices SET status=$2,last_seen_at=CASE WHEN $3::text IS NULL THEN NULL ELSE now()-$3::interval END WHERE id=$1`, record.ID, status, func() any {
			if age == "" {
				return nil
			}
			return age
		}()); err != nil {
			t.Fatal(err)
		}
	}
	add(ctx, "fresh", "active", "10 seconds")
	add(ctx, "stale", "active", "91 seconds")
	add(ctx, "never seen", "active", "")
	add(ctx, "future heartbeat", "active", "-10 minutes")
	add(ctx, "suspended", "suspended", "10 seconds")
	add(ctx, "revoked", "revoked", "10 seconds")
	add(other, "another organization", "active", "10 seconds")
	facts, err := app.ReadinessFacts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if facts.ActiveDevices != 4 || facts.OnlineDevices != 1 {
		t.Fatalf("active=%d online=%d; stale/unseen/future/disabled/cross-org devices must not appear online", facts.ActiveDevices, facts.OnlineDevices)
	}
	otherFacts, err := app.ReadinessFacts(other)
	if err != nil {
		t.Fatal(err)
	}
	if otherFacts.ActiveDevices != 1 || otherFacts.OnlineDevices != 1 {
		t.Fatalf("other organization=%+v", otherFacts)
	}
}
