package main

import "testing"

func TestDatabaseGrantUsesActualQuotedDatabase(t *testing.T) {
	for name, want := range map[string]string{
		"jarvis":                          `GRANT CONNECT ON DATABASE "jarvis" TO jarvis`,
		"restored database":               `GRANT CONNECT ON DATABASE "restored database" TO jarvis`,
		`restore"; DROP DATABASE paro;--`: `GRANT CONNECT ON DATABASE "restore""; DROP DATABASE paro;--" TO jarvis`,
	} {
		if got := databaseConnectGrant(name); got != want {
			t.Errorf("grant for %q: %q, want %q", name, got, want)
		}
	}
}
