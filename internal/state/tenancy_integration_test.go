package state

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"testing"
)

func TestIntegrationForcedRLSIsolation(t *testing.T) {
	admin := integrationStore(t)
	ctx := context.Background()
	organizationID := "org_" + ID()
	if _, err := admin.Pool.Exec(ctx, `INSERT INTO organizations(id,slug,name) VALUES($1,$2,'Isolation test')`, organizationID, "isolation-"+ID()); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Pool.Exec(ctx, `INSERT INTO organization_memberships(organization_id,user_id,role) VALUES($1,'owner','admin')`, organizationID); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Pool.Exec(ctx, `GRANT CONNECT ON DATABASE paro TO jarvis; GRANT USAGE ON SCHEMA public TO jarvis;
	 GRANT SELECT,INSERT,UPDATE ON ALL TABLES IN SCHEMA public TO jarvis;
	 GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO jarvis;
	 GRANT EXECUTE ON FUNCTION jarvis_authenticate_token(bytea),jarvis_device_identity(text),jarvis_enrollment_identity(text) TO jarvis;
	 REVOKE UPDATE,DELETE,TRUNCATE ON events,identity_webhook_events FROM jarvis`); err != nil {
		t.Fatal(err)
	}

	parsed, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	parsed.User = url.UserPassword("jarvis", os.Getenv("JARVIS_DB_PASSWORD"))
	app, err := Open(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	bootstrapRaw, err := app.CreateSession(WithOrganization(ctx, BootstrapOrganizationID), "bootstrap only")
	if err != nil {
		t.Fatal(err)
	}
	secondRaw, err := app.CreateSession(WithOrganization(ctx, organizationID), "second only")
	if err != nil {
		t.Fatal(err)
	}
	var bootstrap, second struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(bootstrapRaw, &bootstrap) != nil || json.Unmarshal(secondRaw, &second) != nil {
		t.Fatal("decode sessions")
	}
	if _, err = app.Get(WithOrganization(ctx, BootstrapOrganizationID), "sessions", second.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant read returned %v", err)
	}
	if _, err = app.Get(WithOrganization(ctx, organizationID), "sessions", bootstrap.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("reverse cross-tenant read returned %v", err)
	}
	projectTitle := "Bootstrap private project"
	projectRaw, err := app.CreateProject(WithOrganization(ctx, BootstrapOrganizationID), ProjectInput{Title: &projectTitle})
	if err != nil {
		t.Fatal(err)
	}
	var project struct {
		ID  string `json:"id"`
		Ref string `json:"ref"`
	}
	if err = json.Unmarshal(projectRaw, &project); err != nil {
		t.Fatal(err)
	}
	changed := "cross-organization mutation"
	if _, err = app.UpdateProject(WithOrganization(ctx, organizationID), project.ID, ProjectInput{Description: &changed}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant project update returned %v", err)
	}
	objectiveTitle := "Cross-organization objective"
	if _, err = app.CreateObjective(WithOrganization(ctx, organizationID), ObjectiveInput{Title: &objectiveTitle, ProjectID: project.Ref}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant objective association returned %v", err)
	}
	var count int
	if err = app.Pool.QueryRow(ctx, "SELECT count(*) FROM sessions").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("unscoped query exposed %d sessions", count)
	}
	var bypass, super bool
	if err = admin.Pool.QueryRow(ctx, "SELECT rolbypassrls,rolsuper FROM pg_roles WHERE rolname='jarvis'").Scan(&bypass, &super); err != nil {
		t.Fatal(err)
	}
	if bypass || super {
		t.Fatalf("application role has elevated flags bypass=%v super=%v", bypass, super)
	}
	var missing int
	if err = admin.Pool.QueryRow(ctx, `SELECT count(*) FROM (VALUES
	 ('projects'),('objectives'),('sessions'),('runs'),('messages'),('jobs'),('generations'),('job_attempts'),('results'),('evidence'),('artifacts'),('tool_outputs'),('decisions'),('decision_evidence'),('decision_results'),('events'),('outbox'),('provider_credentials'),('devices'),('device_auth_nonces'),('device_jobs'),('device_receipts'),('device_outbox'),('device_enrollments'),('approvals'),('user_tokens'),('work_items'),('radar_watchlists'),('radar_watchlist_items'),('radar_analysis_runs'),('radar_refresh_runs'),('radar_live_news'),('radar_weekly_reports')) expected(name)
	 LEFT JOIN pg_class c ON c.relname=expected.name LEFT JOIN pg_namespace n ON n.oid=c.relnamespace AND n.nspname='public'
	 WHERE c.oid IS NULL OR NOT c.relrowsecurity OR NOT c.relforcerowsecurity`).Scan(&missing); err != nil {
		t.Fatal(err)
	}
	if missing != 0 {
		t.Fatalf("%d private tables lack forced RLS", missing)
	}
}
