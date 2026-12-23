package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/databaseconfig"
	"github.com/OlegGitH/Rori/internal/envcompat"
	"github.com/OlegGitH/Rori/internal/recovery"
	"github.com/jackc/pgx/v5/pgxpool"
)

func run(ctx context.Context, mode string) error {
	if mode != "snapshot" && mode != "verify" {
		return errors.New("use restorecheck snapshot|verify")
	}
	if os.Getenv("DATABASE_URL") == "" {
		return errors.New("DATABASE_URL is required; recovery never uses libpq defaults")
	}
	if os.Getenv("CLOUD_RUN_JOB") != "" && os.Getenv("RORI_ENV") != "production" {
		return errors.New("managed recovery requires explicit RORI_ENV=production")
	}
	if os.Getenv("RORI_ENV") == "production" {
		if err := databaseconfig.RequireVerifiedTLS(os.Getenv("DATABASE_URL")); err != nil {
			return err
		}
	}
	if mode == "snapshot" && os.Getenv("RESTORE_SOURCE_INSTANCE") == "" {
		return errors.New("RESTORE_SOURCE_INSTANCE is required for a source baseline")
	}
	expected := os.Getenv("RESTORE_EXPECT_DATABASE")
	if mode == "verify" && (!strings.HasPrefix(expected, "rori_restore_") || len(expected) <= len("rori_restore_")) {
		return errors.New("an explicitly named isolated rori_restore_ database is required")
	}
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return errors.New("invalid recovery database configuration")
	}
	defer pool.Close()
	if mode == "verify" {
		var actual string
		if err := pool.QueryRow(ctx, "SELECT current_database()").Scan(&actual); err != nil || actual != expected {
			return errors.New("recovery connection does not match the isolated database; no table scan performed")
		}
	}
	current, err := recovery.Inspect(ctx, pool)
	if err != nil {
		return errors.New("database inspection failed; inspect schema, recovery-role privileges and connectivity")
	}
	if mode == "snapshot" {
		current.SourceInstance = os.Getenv("RESTORE_SOURCE_INSTANCE")
		return json.NewEncoder(os.Stdout).Encode(current)
	}
	file, err := os.Open(os.Getenv("RESTORE_BASELINE_FILE"))
	if err != nil {
		return errors.New("frozen RESTORE_BASELINE_FILE is required")
	}
	defer file.Close()
	var baseline recovery.Snapshot
	decoder := json.NewDecoder(io.LimitReader(file, 1024*1024))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&baseline); err != nil {
		return errors.New("invalid restore baseline")
	}
	if err = decoder.Decode(new(any)); err != io.EOF {
		return errors.New("restore baseline must contain exactly one JSON document")
	}
	point, err := time.Parse(time.RFC3339, os.Getenv("RESTORE_POINT"))
	if err != nil || baseline.ObservedAt.IsZero() || baseline.ObservedAt.After(point) {
		return errors.New("source baseline must be captured before the explicit timezone-qualified restore point")
	}
	if baseline.SourceInstance == "" || baseline.SourceInstance != os.Getenv("RESTORE_SOURCE_INSTANCE") || baseline.Database != os.Getenv("RESTORE_SOURCE_DATABASE") {
		return errors.New("baseline source instance/database does not match the approved restore source")
	}
	if err = recovery.Validate(baseline, current, os.Getenv("RESTORE_EXPECT_DATABASE")); err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"database_structure_and_counts": "passed", "snapshot": current, "recovery_certified": false, "remaining_checks": []string{"credential decryption with actual recovered key access", "Temporal/application reconciliation and receipt consistency", "two-organization access tests", "authenticated workflow acceptance", "measured service RPO and RTO"}})
}

func main() {
	envcompat.Apply()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	mode := ""
	if len(os.Args) == 2 {
		mode = os.Args[1]
	}
	if err := run(ctx, mode); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
