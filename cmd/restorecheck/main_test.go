package main

import (
	"context"
	"strings"
	"testing"
)

func TestRecoveryModesFailBeforeImplicitDatabaseAccess(t *testing.T) {
	t.Setenv("JARVIS_ENV", "development")
	t.Setenv("CLOUD_RUN_JOB", "")
	for _, test := range []struct{ mode, url, instance, target, want string }{
		{"migrate", "", "", "", "snapshot|verify"},
		{"snapshot", "", "source", "", "DATABASE_URL is required"},
		{"snapshot", "postgres://invalid", "", "", "RESTORE_SOURCE_INSTANCE"},
		{"verify", "postgres://invalid", "source", "paro", "isolated rori_restore_"},
		{"verify", "postgres://invalid", "source", "rori_restore_", "isolated rori_restore_"},
	} {
		t.Run(test.mode+test.want, func(t *testing.T) {
			t.Setenv("DATABASE_URL", test.url)
			t.Setenv("RESTORE_SOURCE_INSTANCE", test.instance)
			t.Setenv("RESTORE_EXPECT_DATABASE", test.target)
			err := run(context.Background(), test.mode)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("unsafe recovery configuration: %v", err)
			}
		})
	}
}

func TestManagedRecoveryRequiresVerifiedTransport(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://host/db?sslmode=disable")
	t.Setenv("RESTORE_SOURCE_INSTANCE", "source")
	t.Setenv("CLOUD_RUN_JOB", "recovery")
	t.Setenv("JARVIS_ENV", "")
	if err := run(context.Background(), "snapshot"); err == nil || !strings.Contains(err.Error(), "JARVIS_ENV=production") {
		t.Fatal("managed recovery defaulted to development", err)
	}
	t.Setenv("JARVIS_ENV", "production")
	if err := run(context.Background(), "snapshot"); err == nil || !strings.Contains(err.Error(), "verify-full") {
		t.Fatal("managed recovery accepted unverified connection", err)
	}
}
