package main

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/state"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestIntegrationMigrationAndSchemaReadiness(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	dependencies := defaultServiceDependencies()
	if err := runMigration(context.Background(), databaseURL, dependencies); err != nil {
		t.Fatalf("migration lifecycle: %v", err)
	}
	store, err := openInitializedStore(context.Background(), databaseURL, dependencies)
	if err != nil {
		t.Fatalf("schema readiness: %v", err)
	}
	store.Close()
	store, err = dependencies.openStore(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if err := verifyRuntimeDatabaseRole(context.Background(), store); err == nil {
		t.Fatal("migration administrator accepted as production runtime role")
	}
	var explicitConnect bool
	if err := store.Pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_database d, LATERAL aclexplode(d.datacl) a JOIN pg_roles r ON r.oid=a.grantee WHERE d.datname=current_database() AND r.rolname='jarvis' AND a.privilege_type='CONNECT')`).Scan(&explicitConnect); err != nil || !explicitConnect {
		t.Fatalf("actual migrated database lacks explicit application CONNECT grant: %v", err)
	}
	ctx := context.Background()
	roleStore := func(role string) *state.Store {
		t.Helper()
		config, err := pgxpool.ParseConfig(databaseURL)
		if err != nil {
			t.Fatal(err)
		}
		config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
			_, err := conn.Exec(ctx, "SET ROLE "+pgx.Identifier{role}.Sanitize())
			return err
		}
		pool, err := pgxpool.NewWithConfig(ctx, config)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return &state.Store{Pool: pool}
	}
	if err := verifyRuntimeDatabaseRole(ctx, roleStore("jarvis")); err != nil {
		t.Fatalf("restricted application role rejected: %v", err)
	}
	// Unique temporary roles avoid changing the live application's cluster role.
	owner := fmt.Sprintf("p0_owner_%d", time.Now().UnixNano())
	member := owner + "_member"
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, sql := range []string{"DROP TABLE IF EXISTS public.p0_role_guard_fixture", "DROP ROLE IF EXISTS " + member, "DROP ROLE IF EXISTS " + owner} {
			if _, err := store.Pool.Exec(cleanup, sql); err != nil {
				t.Errorf("fixture cleanup: %v", err)
			}
		}
	})
	for _, sql := range []string{"CREATE ROLE " + owner, "CREATE ROLE " + member + " NOINHERIT", "GRANT " + owner + " TO " + member, "CREATE TABLE public.p0_role_guard_fixture(id int)", "ALTER TABLE public.p0_role_guard_fixture OWNER TO " + owner} {
		if _, err := store.Pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	if err := verifyRuntimeDatabaseRole(ctx, roleStore(owner)); err == nil {
		t.Fatal("table owner accepted")
	}
	if err := verifyRuntimeDatabaseRole(ctx, roleStore(member)); err == nil {
		t.Fatal("role able to SET ROLE to table owner accepted")
	}
}
