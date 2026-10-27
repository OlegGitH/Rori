package state

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"
)

func quarantineDevice(t *testing.T, app *Store, ctx context.Context) string {
	t.Helper()
	public, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := app.RegisterDevice(ctx, RegisterDeviceInput{Name: "Containment fixture", Hostname: "fixture.local", Platform: "linux", Version: "test", Capabilities: []string{"command.run"}, PublicKey: base64.RawStdEncoding.EncodeToString(public)})
	if err != nil {
		t.Fatal(err)
	}
	var out struct{ ID string }
	if err = json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out.ID
}

func TestIntegrationQuarantineExplicitTenantBoundaryWithoutRLS(t *testing.T) {
	admin, app, ctx, other, _, _ := alienIntegration(t)
	device := quarantineDevice(t, app, other)
	token, err := app.IssueUserToken(other, "owner", "Foreign fixture", nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := app.CreateSession(other, "Foreign containment fixture")
	if err != nil {
		t.Fatal(err)
	}
	var conversation struct{ ID string }
	if err = json.Unmarshal(session, &conversation); err != nil {
		t.Fatal(err)
	}
	run, err := app.Submit(other, Submit{SessionID: conversation.ID, Message: "Foreign containment fixture", Key: ID()}, integrationConfig())
	if err != nil {
		t.Fatal(err)
	}
	// Deliberately use the privileged test pool: the predicates must protect
	// tenant authority independently of PostgreSQL's runtime RLS role.
	for _, tc := range []struct{ kind, id string }{{"device", device}, {"run", run.ID}, {"token", token.ID}} {
		t.Run(tc.kind, func(t *testing.T) {
			if _, err := admin.Quarantine(ctx, tc.kind, tc.id, "Foreign containment must be denied", ""); !errors.Is(err, ErrNotFound) {
				t.Fatalf("foreign %s must return not found, got %v", tc.kind, err)
			}
		})
	}
	var status string
	if err = admin.Pool.QueryRow(t.Context(), "SELECT status FROM devices WHERE id=$1", device).Scan(&status); err != nil || status != "active" {
		t.Fatal("foreign device changed", status, err)
	}
	if err = admin.Pool.QueryRow(t.Context(), "SELECT status FROM runs WHERE id=$1", run.ID).Scan(&status); err != nil || status != run.Status {
		t.Fatal("foreign run changed", status, err)
	}
	var revoked bool
	if err = admin.Pool.QueryRow(t.Context(), "SELECT revoked_at IS NOT NULL FROM user_tokens WHERE id=$1", token.ID).Scan(&revoked); err != nil || revoked {
		t.Fatal("foreign token changed", err)
	}
}

func TestIntegrationQuarantineOwnTenantAndIrreversibleActions(t *testing.T) {
	admin, app, ctx, other, _, _ := alienIntegration(t)
	device := quarantineDevice(t, app, ctx)
	quarantine, err := admin.Quarantine(ctx, "device", device, "Own device containment", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = admin.ReleaseQuarantine(other, quarantine.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("another organization released containment", err)
	}
	if _, err = admin.ReleaseQuarantine(ctx, quarantine.ID); err != nil {
		t.Fatal(err)
	}
	var status string
	if err = admin.Pool.QueryRow(t.Context(), "SELECT status FROM devices WHERE id=$1", device).Scan(&status); err != nil || status != "active" {
		t.Fatal("device state was not restored", status, err)
	}
	token, err := app.IssueUserToken(ctx, "owner", "Own fixture", nil)
	if err != nil {
		t.Fatal(err)
	}
	quarantine, err = admin.Quarantine(ctx, "token", token.ID, "Own token containment", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = admin.ReleaseQuarantine(ctx, quarantine.ID); !errors.Is(err, ErrConflict) {
		t.Fatal("revoked token was reversible", err)
	}
}
