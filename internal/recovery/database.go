// Package recovery inspects restored application truth without running
// migrations, reconciling workflows or issuing external effects.
package recovery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SnapshotVersion changes when the recovery inventory gains security fields.
// Old baselines must be captured again, never treated as equivalent evidence.
const SnapshotVersion = 2

// Table keys use PostgreSQL-quoted, schema-qualified names. Counts use ONLY,
// so partition rows are counted once in their own relation, not in every parent.
type Table struct {
	Rows           int64    `json:"rows"`
	Private        bool     `json:"private"`
	RLSEnabled     bool     `json:"rls_enabled"`
	ForcedRLS      bool     `json:"forced_rls"`
	Unscoped       int64    `json:"unscoped"`
	Kind           string   `json:"kind"`
	Partition      bool     `json:"partition"`
	Parents        []string `json:"parents"`
	PartitionBound string   `json:"partition_bound"`
	PolicyHash     string   `json:"policy_hash"`
}

type Snapshot struct {
	SourceInstance      string           `json:"source_instance"`
	Version             int              `json:"version"`
	Database            string           `json:"database"`
	ObservedAt          time.Time        `json:"observed_at"`
	SchemaVersion       int64            `json:"schema_version"`
	ApplicationRoleSafe bool             `json:"application_role_safe"`
	Tables              map[string]Table `json:"tables"`
	EventWatermark      *time.Time       `json:"event_watermark"`
}

// Include every application schema. Foreign tables and materialized views are
// also discovered and rejected explicitly, rather than silently omitted.
const inventorySQL = `SELECT n.nspname,c.relname,c.relkind::text,c.relispartition,
 EXISTS(SELECT 1 FROM pg_attribute a WHERE a.attrelid=c.oid AND a.attname='organization_id' AND NOT a.attisdropped),
 c.relrowsecurity,c.relforcerowsecurity,
 ARRAY(SELECT quote_ident(pn.nspname)||'.'||quote_ident(pc.relname) FROM pg_inherits i JOIN pg_class pc ON pc.oid=i.inhparent JOIN pg_namespace pn ON pn.oid=pc.relnamespace WHERE i.inhrelid=c.oid ORDER BY pn.nspname COLLATE "C",pc.relname COLLATE "C"),
 COALESCE(pg_get_expr(c.relpartbound,c.oid),''),
 COALESCE((SELECT jsonb_agg(jsonb_build_object('name',p.polname,'command',p.polcmd,'permissive',p.polpermissive,
 'roles',ARRAY(SELECT role_name FROM (SELECT CASE WHEN r=0 THEN 'PUBLIC' ELSE pg_get_userbyid(r)::text END AS role_name FROM unnest(p.polroles) r) names ORDER BY role_name COLLATE "C"),
 'using',pg_get_expr(p.polqual,p.polrelid),'check',pg_get_expr(p.polwithcheck,p.polrelid)) ORDER BY p.polname COLLATE "C")::text FROM pg_policy p WHERE p.polrelid=c.oid),'[]')
 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname<>'information_schema' AND n.nspname !~ '^pg_' AND c.relkind IN ('r','p','f','m')
 ORDER BY n.nspname COLLATE "C",c.relname COLLATE "C"`

func Inspect(ctx context.Context, pool *pgxpool.Pool) (Snapshot, error) {
	out := Snapshot{Version: SnapshotVersion, Tables: map[string]Table{}, ObservedAt: time.Now().UTC()}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	// Fix name resolution for canonical policy expressions and schema references.
	if _, err = tx.Exec(ctx, `SET LOCAL search_path = pg_catalog, public`); err != nil {
		return out, err
	}
	var canSeeAll bool
	if err = tx.QueryRow(ctx, `SELECT current_database(),rolsuper OR rolbypassrls FROM pg_roles WHERE rolname=current_user`).Scan(&out.Database, &canSeeAll); err != nil {
		return out, err
	}
	if !canSeeAll {
		return out, errors.New("restore inspection requires an approved read-all recovery role; do not use the application credential")
	}
	if err = tx.QueryRow(ctx, `SELECT COALESCE(max(version_id),0) FROM public.goose_db_version WHERE is_applied`).Scan(&out.SchemaVersion); err != nil {
		return out, err
	}
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis' AND NOT rolsuper AND NOT rolbypassrls AND NOT rolcreaterole AND NOT rolcreatedb AND NOT rolreplication
 AND NOT EXISTS(SELECT 1 FROM pg_roles p WHERE p.rolname<>'jarvis' AND (p.rolsuper OR p.rolbypassrls OR p.rolcreaterole OR p.rolcreatedb OR p.rolreplication OR p.rolname IN ('pg_execute_server_program','pg_write_server_files','pg_read_server_files','pg_write_all_data')) AND pg_has_role('jarvis',p.oid,'MEMBER'))
 AND NOT EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname<>'information_schema' AND n.nspname !~ '^pg_' AND pg_has_role('jarvis',c.relowner,'MEMBER'))
 AND NOT EXISTS(SELECT 1 FROM pg_namespace n WHERE n.nspname<>'information_schema' AND n.nspname !~ '^pg_' AND pg_has_role('jarvis',n.nspowner,'MEMBER')))`).Scan(&out.ApplicationRoleSafe); err != nil {
		return out, err
	}
	if err = inspectTables(ctx, tx, out.Tables); err != nil {
		return out, err
	}
	if err = tx.QueryRow(ctx, `SELECT max(created_at) FROM public.events`).Scan(&out.EventWatermark); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func inspectTables(ctx context.Context, tx pgx.Tx, tables map[string]Table) error {
	rows, err := tx.Query(ctx, inventorySQL)
	if err != nil {
		return err
	}
	for rows.Next() {
		var schema, name, policies string
		var table Table
		if err = rows.Scan(&schema, &name, &table.Kind, &table.Partition, &table.Private, &table.RLSEnabled, &table.ForcedRLS, &table.Parents, &table.PartitionBound, &policies); err != nil {
			rows.Close()
			return err
		}
		if table.Kind != "r" && table.Kind != "p" {
			rows.Close()
			return fmt.Errorf("unsupported recovery relation kind %s; explicit verification required", table.Kind)
		}
		hash := sha256.Sum256([]byte(policies))
		table.PolicyHash = hex.EncodeToString(hash[:])
		tables[pgx.Identifier{schema, name}.Sanitize()] = table
		if len(tables) > 1000 {
			rows.Close()
			return errors.New("restore schema exceeds bounded table inventory")
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for name, table := range tables {
		query := "SELECT count(*) FROM ONLY " + name
		if err = tx.QueryRow(ctx, query).Scan(&table.Rows); err != nil {
			return err
		}
		if table.Private {
			if err = tx.QueryRow(ctx, query+" WHERE organization_id IS NULL").Scan(&table.Unscoped); err != nil {
				return err
			}
		}
		tables[name] = table
	}
	return nil
}

func Validate(baseline, restored Snapshot, expectedDatabase string) error {
	if strings.HasPrefix(baseline.Database, "rori_restore_") {
		return errors.New("baseline must come from the frozen source, not the restore clone")
	}
	if restored.Database != expectedDatabase || !strings.HasPrefix(expectedDatabase, "rori_restore_") || len(expectedDatabase) <= len("rori_restore_") {
		return errors.New("verify only an explicitly named rori_restore_ isolated database")
	}
	if baseline.Version != SnapshotVersion || restored.Version != SnapshotVersion {
		return errors.New("recovery inventory version unsupported; capture a new v2 source baseline with policies and all application schemas")
	}
	if baseline.SchemaVersion <= 0 || baseline.SchemaVersion != restored.SchemaVersion {
		return errors.New("restore schema/version differs from frozen baseline")
	}
	if !baseline.ApplicationRoleSafe || !restored.ApplicationRoleSafe {
		return errors.New("application database role has unsafe or missing privileges")
	}
	for _, name := range []string{"organizations", "projects", "runs", "jobs", "results", "events", "artifacts", "decisions", "provider_credentials"} {
		if _, ok := baseline.Tables[pgx.Identifier{"public", name}.Sanitize()]; !ok {
			return fmt.Errorf("baseline missing required table %s", name)
		}
	}
	if len(baseline.Tables) != len(restored.Tables) {
		return errors.New("restore table inventory differs from frozen baseline")
	}
	for name, want := range baseline.Tables {
		got, ok := restored.Tables[name]
		if !ok || got.Rows != want.Rows || got.Private != want.Private {
			return fmt.Errorf("restore record inventory mismatch for %s", name)
		}
		if err := validateTable(name, want, got); err != nil {
			return err
		}
	}
	if (baseline.EventWatermark == nil) != (restored.EventWatermark == nil) || (baseline.EventWatermark != nil && !baseline.EventWatermark.Equal(*restored.EventWatermark)) {
		return errors.New("restore event watermark differs from frozen baseline")
	}
	return nil
}

func validateTable(name string, want, got Table) error {
	if (got.Kind != "r" && got.Kind != "p") || got.Kind != want.Kind || got.Partition != want.Partition || got.PartitionBound != want.PartitionBound || !equalParents(got.Parents, want.Parents) {
		return fmt.Errorf("restore relation structure differs for %s", name)
	}
	if len(want.PolicyHash) != 64 || got.PolicyHash != want.PolicyHash || got.RLSEnabled != want.RLSEnabled || got.ForcedRLS != want.ForcedRLS {
		return fmt.Errorf("restore RLS policy differs for %s", name)
	}
	if got.Private && (got.Unscoped != 0 || want.Unscoped != 0) {
		return fmt.Errorf("restore contains unscoped rows in %s", name)
	}
	// Memberships are the explicitly global identity registry. Only this exact
	// relation is exempt; an identically named table elsewhere is private.
	if got.Private && name != (pgx.Identifier{"public", "organization_memberships"}).Sanitize() && (!got.RLSEnabled || !got.ForcedRLS) {
		return fmt.Errorf("forced RLS missing for %s", name)
	}
	return nil
}

func equalParents(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
