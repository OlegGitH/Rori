package state

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestIntegrationOrganizationUserAdministration(t *testing.T) {
	admin := integrationStore(t)
	if _, err := admin.Pool.Exec(t.Context(), `GRANT USAGE ON SCHEMA public TO jarvis; GRANT SELECT,INSERT,UPDATE ON ALL TABLES IN SCHEMA public TO jarvis; GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO jarvis; GRANT EXECUTE ON FUNCTION jarvis_authenticate_token(bytea) TO jarvis`); err != nil {
		t.Fatal(err)
	}
	config, err := pgxpool.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, "SET ROLE jarvis")
		return err
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	app := &Store{Pool: pool}
	first, second := integrationOrganization(t, admin), integrationOrganization(t, admin)
	a, b := WithOrganization(t.Context(), first), WithOrganization(t.Context(), second)
	shared, err := app.CreateUser(a, "Shared user", ID()+"@example.test", "operator")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Pool.Exec(t.Context(), `INSERT INTO organization_memberships(organization_id,user_id,role) VALUES($1,$2,'viewer')`, second, shared.ID); err != nil {
		t.Fatal(err)
	}
	foreign, err := app.CreateUser(b, "Other organization only", ID()+"@example.test", "viewer")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = app.UpdateUser(a, foreign.ID, "admin", "suspended"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign user update must return not found, got %v", err)
	}
	var globalStatus string
	if err = admin.Pool.QueryRow(t.Context(), `SELECT status FROM users WHERE id=$1`, foreign.ID).Scan(&globalStatus); err != nil || globalStatus != "active" {
		t.Fatalf("foreign user changed: %s, %v", globalStatus, err)
	}
	expires := time.Now().Add(time.Hour)
	firstToken, err := app.IssueUserToken(a, shared.ID, "First organization", &expires)
	if err != nil {
		t.Fatal(err)
	}
	secondToken, err := app.IssueUserToken(b, shared.ID, "Second organization", &expires)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := app.UpdateUser(a, shared.ID, "admin", "suspended")
	if err != nil || updated.Role != "admin" || updated.Status != "suspended" {
		t.Fatalf("local suspension: %+v %v", updated, err)
	}
	if _, err = app.AuthenticateUserToken(t.Context(), firstToken.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("suspended membership can authenticate: %v", err)
	}
	other, err := app.AuthenticateUserToken(t.Context(), secondToken.Token)
	if err != nil || other.Role != "viewer" || other.Status != "active" {
		t.Fatalf("other organization's access changed: %+v %v", other, err)
	}
	listed, err := app.Users(a)
	if err != nil || len(listed) != 1 || listed[0].ID != shared.ID || listed[0].Status != "suspended" {
		t.Fatalf("suspended membership must remain manageable: %+v %v", listed, err)
	}
	updated, err = app.UpdateUser(a, shared.ID, "", "active")
	if err != nil || updated.Role != "admin" || updated.Status != "active" {
		t.Fatalf("membership restoration: %+v %v", updated, err)
	}
	if _, err = app.AuthenticateUserToken(t.Context(), firstToken.Token); err != nil {
		t.Fatalf("restored membership cannot authenticate: %v", err)
	}
	if err = admin.Pool.QueryRow(t.Context(), `SELECT status FROM users WHERE id=$1`, shared.ID).Scan(&globalStatus); err != nil || globalStatus != "active" {
		t.Fatalf("global identity changed: %s %v", globalStatus, err)
	}
	// Global identity suspension remains authoritative and is not undone by
	// a local membership administrator.
	if _, err = admin.Pool.Exec(t.Context(), `UPDATE users SET status='suspended' WHERE id=$1`, shared.ID); err != nil {
		t.Fatal(err)
	}
	updated, err = app.UpdateUser(a, shared.ID, "", "active")
	if err != nil || updated.Status != "suspended" {
		t.Fatalf("global identity suspension overridden: %+v %v", updated, err)
	}
}

func TestIntegrationLastLocalAdminCannotBeRemoved(t *testing.T) {
	app := integrationStore(t)
	org := integrationOrganization(t, app)
	ctx := WithOrganization(t.Context(), org)
	// The bootstrap owner is a fixture member of every test organization. Keep
	// the real bootstrap organization intact while creating an isolated case.
	if _, err := app.Pool.Exec(ctx, `DELETE FROM organization_memberships WHERE organization_id=$1 AND user_id='owner'`, org); err != nil {
		t.Fatal(err)
	}
	one, err := app.CreateUser(ctx, "Only administrator", ID()+"@example.test", "admin")
	if err != nil {
		t.Fatal(err)
	}
	otherOrg := integrationOrganization(t, app)
	if _, err := app.Pool.Exec(ctx, `INSERT INTO organization_memberships(organization_id,user_id,role) VALUES($1,$2,'admin')`, otherOrg, one.ID); err != nil {
		t.Fatal(err)
	}
	for _, change := range []struct{ role, status string }{{"viewer", ""}, {"operator", ""}, {"", "suspended"}, {"viewer", "suspended"}} {
		if _, err := app.UpdateUser(ctx, one.ID, change.role, change.status); !errors.Is(err, ErrConflict) {
			t.Fatalf("last administrator removed: %+v %v", change, err)
		}
	}
	got, err := app.User(ctx, one.ID)
	if err != nil || got.Role != "admin" || got.Status != "active" {
		t.Fatalf("last administrator changed: %+v %v", got, err)
	}
	var updated int
	if err := app.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM events WHERE type='user.updated' AND record_id=$1`, one.ID).Scan(&updated)
	}); err != nil {
		t.Fatal(err)
	}
	if updated != 0 {
		t.Fatal("rejected change left an audit success", updated)
	}
	// Another organization's administrator never satisfies the local invariant.
	second, err := app.CreateUser(ctx, "Second administrator", ID()+"@example.test", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.UpdateUser(ctx, second.ID, "", "suspended"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.UpdateUser(ctx, one.ID, "viewer", ""); !errors.Is(err, ErrConflict) {
		t.Fatal("inactive admin counted", err)
	}
	if _, err := app.UpdateUser(ctx, second.ID, "", "active"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Pool.Exec(ctx, `UPDATE users SET status='suspended' WHERE id=$1`, second.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.UpdateUser(ctx, one.ID, "viewer", ""); !errors.Is(err, ErrConflict) {
		t.Fatal("globally suspended admin counted", err)
	}
}

func TestIntegrationConcurrentAdminDemotionsKeepOneAdministrator(t *testing.T) {
	app := integrationStore(t)
	org := integrationOrganization(t, app)
	ctx := WithOrganization(t.Context(), org)
	if _, err := app.Pool.Exec(ctx, `DELETE FROM organization_memberships WHERE organization_id=$1 AND user_id='owner'`, org); err != nil {
		t.Fatal(err)
	}
	first, err := app.CreateUser(ctx, "First administrator", ID()+"@example.test", "admin")
	if err != nil {
		t.Fatal(err)
	}
	second, err := app.CreateUser(ctx, "Second administrator", ID()+"@example.test", "admin")
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, id := range []string{first.ID, second.ID} {
		go func(id string) { <-start; _, err := app.UpdateUser(ctx, id, "viewer", ""); results <- err }(id)
	}
	close(start)
	success, conflicts := 0, 0
	for range 2 {
		err := <-results
		if err == nil {
			success++
		} else if errors.Is(err, ErrConflict) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatalf("concurrent results success=%d conflict=%d", success, conflicts)
	}
	members, err := app.Users(ctx)
	if err != nil {
		t.Fatal(err)
	}
	admins := 0
	for _, m := range members {
		if m.Role == "admin" && m.Status == "active" {
			admins++
		}
	}
	if admins != 1 {
		t.Fatalf("active administrator count=%d", admins)
	}
}
