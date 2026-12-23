package recovery

import (
	"context"
	"os"
	"testing"

	"github.com/OlegGitH/Rori/internal/state"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestIntegrationReadOnlyRestoreInspection(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not configured")
	}
	if err := state.Migrate(t.Context(), url); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	baseline, err := Inspect(t.Context(), pool)
	if err != nil {
		t.Fatal(err)
	}
	source := baseline
	source.Database = "source_fixture"
	if err = Validate(source, baseline, baseline.Database); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(t.Context(), `ALTER TABLE runs NO FORCE ROW LEVEL SECURITY`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `ALTER TABLE runs FORCE ROW LEVEL SECURITY`) })
	unsafe, err := Inspect(t.Context(), pool)
	if err != nil {
		t.Fatal(err)
	}
	if Validate(source, unsafe, baseline.Database) == nil {
		t.Fatal("real restored table without forced RLS passed")
	}
	if _, err = pool.Exec(context.Background(), `ALTER TABLE runs FORCE ROW LEVEL SECURITY`); err != nil {
		t.Fatal(err)
	}
	_, _ = pool.Exec(t.Context(), `DELETE FROM projects WHERE id='restore-extra-record'`)
	if _, err = pool.Exec(t.Context(), `INSERT INTO projects(id,title,organization_id) VALUES('restore-extra-record','Unexpected restored record','org_bootstrap')`); err != nil {
		t.Fatal(err)
	}
	changed, err := Inspect(t.Context(), pool)
	if err != nil {
		t.Fatal(err)
	}
	if Validate(source, changed, baseline.Database) == nil {
		t.Fatal("real row-count mismatch passed")
	}
}

// These fixtures are created only in the disposable integration database.
// No migrations or policy changes are made by Inspect itself.
func TestIntegrationRestoreInventoriesPoliciesSchemasAndPartitions(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not configured")
	}
	if err := state.Migrate(t.Context(), url); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE SCHEMA recovery_fixture;
 CREATE TABLE recovery_fixture.parent (organization_id text NOT NULL, bucket integer) PARTITION BY RANGE(bucket);
 CREATE TABLE recovery_fixture.child PARTITION OF recovery_fixture.parent FOR VALUES FROM (0) TO (10);
 ALTER TABLE recovery_fixture.parent ENABLE ROW LEVEL SECURITY; ALTER TABLE recovery_fixture.parent FORCE ROW LEVEL SECURITY;
 ALTER TABLE recovery_fixture.child ENABLE ROW LEVEL SECURITY; ALTER TABLE recovery_fixture.child FORCE ROW LEVEL SECURITY;
 CREATE POLICY tenant ON recovery_fixture.parent USING (organization_id=current_setting('jarvis.organization_id',true));
 CREATE POLICY tenant ON recovery_fixture.child USING (organization_id=current_setting('jarvis.organization_id',true));
 INSERT INTO recovery_fixture.parent VALUES ('org_bootstrap',1)`)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DROP SCHEMA IF EXISTS recovery_fixture CASCADE`) })
	baseline, err := Inspect(t.Context(), pool)
	if err != nil {
		t.Fatal(err)
	}
	source := baseline
	source.Database = "source_fixture"
	parent, ok := baseline.Tables[`"recovery_fixture"."parent"`]
	if !ok || parent.Kind != "p" || parent.Rows != 0 {
		t.Fatalf("partition parent not inventoried with ONLY count: %+v", parent)
	}
	child, ok := baseline.Tables[`"recovery_fixture"."child"`]
	if !ok || !child.Partition || child.Rows != 1 || len(child.Parents) != 1 || child.Parents[0] != "recovery_fixture.parent" || child.PartitionBound == "" {
		t.Fatalf("partition child not inventoried: %+v", child)
	}
	check := func(wantPass bool) {
		t.Helper()
		got, e := Inspect(t.Context(), pool)
		if e != nil {
			t.Fatal(e)
		}
		e = Validate(source, got, baseline.Database)
		if (e == nil) != wantPass {
			t.Fatalf("recovery pass=%v error=%v", wantPass, e)
		}
	}
	check(true)
	exec(`ALTER POLICY tenant ON recovery_fixture.child USING (true)`)
	check(false)
	exec(`ALTER POLICY tenant ON recovery_fixture.child USING (organization_id=current_setting('jarvis.organization_id',true))`)
	check(true)
	exec(`ALTER POLICY tenant ON recovery_fixture.child TO jarvis`)
	check(false)
	exec(`ALTER POLICY tenant ON recovery_fixture.child TO PUBLIC`)
	check(true)
	exec(`ALTER POLICY tenant ON recovery_fixture.child WITH CHECK (false)`)
	check(false)
	exec(`DROP POLICY tenant ON recovery_fixture.child; CREATE POLICY tenant ON recovery_fixture.child USING (organization_id=current_setting('jarvis.organization_id',true))`)
	check(true)
	exec(`ALTER TABLE recovery_fixture.parent DETACH PARTITION recovery_fixture.child`)
	check(false)
	exec(`ALTER TABLE recovery_fixture.parent ATTACH PARTITION recovery_fixture.child FOR VALUES FROM (0) TO (20)`)
	check(false)
	exec(`ALTER TABLE recovery_fixture.parent DETACH PARTITION recovery_fixture.child; ALTER TABLE recovery_fixture.parent ATTACH PARTITION recovery_fixture.child FOR VALUES FROM (0) TO (10)`)
	check(true)
	exec(`CREATE TABLE recovery_fixture.extra (id integer)`)
	check(false)
	exec(`DROP TABLE recovery_fixture.extra`)
	check(true)
	exec(`ALTER TABLE recovery_fixture.child OWNER TO jarvis`)
	check(false)
	exec(`ALTER TABLE recovery_fixture.child OWNER TO CURRENT_USER`)
	check(true)
	exec(`CREATE MATERIALIZED VIEW recovery_fixture.unsupported AS SELECT 1 AS id`)
	if _, err := Inspect(t.Context(), pool); err == nil {
		t.Fatal("materialized view silently omitted")
	}
	exec(`DROP MATERIALIZED VIEW recovery_fixture.unsupported`)
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error { _, e := c.Exec(ctx, `SET ROLE jarvis`); return e }
	restricted, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer restricted.Close()
	if _, err := Inspect(t.Context(), restricted); err == nil {
		t.Fatal("application credential accepted as recovery role")
	}
}
