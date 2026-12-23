package state

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"strconv"
	"strings"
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
	parsed.User = url.UserPassword("jarvis", os.Getenv("RORI_DB_PASSWORD"))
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
	 ('projects'),('objectives'),('sessions'),('runs'),('messages'),('jobs'),('generations'),('job_attempts'),('results'),('evidence'),('artifacts'),('tool_outputs'),('decisions'),('decision_evidence'),('decision_results'),('events'),('outbox'),('provider_credentials'),('devices'),('device_auth_nonces'),('device_jobs'),('device_receipts'),('device_outbox'),('device_enrollments'),('approvals'),('user_tokens'),('work_items')) expected(name)
	 LEFT JOIN pg_class c ON c.relname=expected.name LEFT JOIN pg_namespace n ON n.oid=c.relnamespace AND n.nspname='public'
	 WHERE c.oid IS NULL OR NOT c.relrowsecurity OR NOT c.relforcerowsecurity`).Scan(&missing); err != nil {
		t.Fatal(err)
	}
	if missing != 0 {
		t.Fatalf("%d private tables lack forced RLS", missing)
	}
}

// globalTables are the only migrated tables without tenant row-level
// security. Each is either the identity registry that authentication reads
// before a tenant is known, platform-level data reached only through narrow
// SECURITY DEFINER functions, or shared reference data. Adding a table here is
// a security decision; every other table must isolate tenants.
var globalTables = map[string]string{
	"users":                    "identity registry; read during authentication before a tenant is bound",
	"organizations":            "identity registry; tenants themselves",
	"organization_memberships": "identity registry; maps users to tenants",
	"platform_admins":          "installation operators, above any tenant",
	"project_grants":           "cross-tenant sharing; tenants read it only through jarvis_shared_projects()",
	"auth_failures":            "refused logins, often before any tenant is known; read through jarvis_auth_failures()",
	"identity_webhook_events":  "signed identity-provider deliveries, before a tenant is resolved",
}

// The hardcoded list above TestIntegrationForcedRLSIsolation covers the
// original tables only. This checks every table the migrations create, so a
// new table cannot ship without tenant isolation unnoticed.
func TestIntegrationEveryMigratedTableIsolatesTenantsOrIsDeclaredGlobal(t *testing.T) {
	admin := integrationStore(t)
	ctx := context.Background()
	// Tables owned by the migration role, which owns goose_db_version. Fixture
	// tables other packages' tests create under other roles are not schema.
	rows, err := admin.Pool.Query(ctx, `SELECT c.relname,c.relrowsecurity,c.relforcerowsecurity,
	 EXISTS(SELECT 1 FROM pg_attribute a WHERE a.attrelid=c.oid AND a.attname='organization_id' AND NOT a.attisdropped),
	 COALESCE(array_agg(COALESCE(pg_get_expr(p.polqual,p.polrelid),'')||' | '||COALESCE(pg_get_expr(p.polwithcheck,p.polrelid),'')) FILTER (WHERE p.oid IS NOT NULL),'{}')
	 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
	 LEFT JOIN pg_policy p ON p.polrelid=c.oid
	 WHERE n.nspname='public' AND c.relkind IN ('r','p') AND c.relname<>'goose_db_version'
	  AND c.relowner=(SELECT relowner FROM pg_class WHERE oid='public.goose_db_version'::regclass)
	 GROUP BY c.oid,c.relname,c.relrowsecurity,c.relforcerowsecurity ORDER BY c.relname`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	retired := retiredTables(t, admin)
	seen := map[string]bool{}
	tenant := 0
	for rows.Next() {
		var name string
		var enabled, forced, hasOrganization bool
		var policies []string
		if err := rows.Scan(&name, &enabled, &forced, &hasOrganization, &policies); err != nil {
			t.Fatal(err)
		}
		seen[name] = true
		if _, global := globalTables[name]; global {
			continue
		}
		tenant++
		if !hasOrganization && retired(name) {
			t.Logf("%s was created by a migration this version no longer ships", name)
			continue
		}
		switch {
		case !hasOrganization:
			t.Errorf("%s has no organization_id: add one with forced RLS, or declare it in globalTables with a reason", name)
		case !enabled || !forced:
			t.Errorf("%s holds tenant rows without forced row-level security (enabled=%v forced=%v)", name, enabled, forced)
		case len(policies) == 0:
			t.Errorf("%s has row-level security but no policy", name)
		}
		// Policies are permissive and OR together: one that ignores the
		// tenant would open the table to every tenant.
		for _, policy := range policies {
			if !strings.Contains(policy, "jarvis_current_organization()") {
				t.Errorf("%s has a policy that does not filter by tenant: %s", name, policy)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for name := range globalTables {
		if !seen[name] {
			t.Errorf("globalTables lists %s, which the migrations no longer create; remove it", name)
		}
	}
	if tenant < 60 {
		t.Fatalf("only %d tenant tables found; the query no longer sees the schema", tenant)
	}
}

// retiredTables reports which tables an upgraded database kept from
// migrations that this version no longer ships. A database created by this
// version has none, so there every table must be isolated or declared global.
func retiredTables(t *testing.T, s *Store) func(string) bool {
	t.Helper()
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	var versions []int64
	var source strings.Builder
	for _, entry := range entries {
		version, err := strconv.ParseInt(strings.SplitN(entry.Name(), "_", 2)[0], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		versions = append(versions, version)
		body, err := migrations.ReadFile("migrations/" + entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		source.Write(body)
	}
	var extra int
	if err = s.Pool.QueryRow(t.Context(), "SELECT count(*) FROM goose_db_version WHERE version_id>0 AND NOT version_id=ANY($1)", versions).Scan(&extra); err != nil {
		t.Fatal(err)
	}
	return func(name string) bool {
		return extra > 0 && !strings.Contains(source.String(), "CREATE TABLE "+name+" (")
	}
}
