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

// A pinned MCP tool without a policy waits for approval, so releasing it must
// not leave it running on its own. A later administrator decision also stays.
func TestIntegrationReleasedToolKeepsItsApprovalStep(t *testing.T) {
	admin, _, ctx, _, _, _ := alienIntegration(t)
	mode := func(tool string) (mode string) {
		t.Helper()
		if err := admin.Pool.QueryRow(t.Context(), "SELECT mode FROM tool_policies WHERE tool=$1", tool).Scan(&mode); err != nil {
			t.Fatal(err)
		}
		return mode
	}
	for tool, want := range map[string]string{"mcp:" + ID() + ":delete_customer": "approval", "web_fetch_" + ID(): "auto"} {
		q, err := admin.Quarantine(ctx, "tool", tool, "Containment", "")
		if err != nil {
			t.Fatal(err)
		}
		if got := mode(tool); got != "disabled" {
			t.Fatalf("%s is %s while quarantined", tool, got)
		}
		if _, err = admin.ReleaseQuarantine(ctx, q.ID); err != nil {
			t.Fatal(err)
		}
		if got := mode(tool); got != want {
			t.Errorf("%s is %s after release, want %s", tool, got, want)
		}
	}
	tool := "mcp:" + ID() + ":send"
	q, err := admin.Quarantine(ctx, "tool", tool, "Containment", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Pool.Exec(t.Context(), "UPDATE tool_policies SET mode='disabled',note='kept off' WHERE tool=$1", tool); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.ReleaseQuarantine(ctx, q.ID); err != nil {
		t.Fatal(err)
	}
	if got := mode(tool); got != "disabled" {
		t.Errorf("release overrode a later decision: %s", got)
	}
}
