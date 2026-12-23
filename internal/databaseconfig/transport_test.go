package databaseconfig

import "testing"

func TestVerifiedTransport(t *testing.T) {
	for _, endpoint := range []string{"", "://bad", "postgres://host/db", "postgres://host/db?sslmode=require", "postgres://host/db?sslmode=verify-full", "postgres://host/db?sslmode=verify-ca&sslrootcert=/ca.pem", "postgres:///db?sslmode=verify-full&sslrootcert=/ca.pem", "https://host/db?sslmode=verify-full&sslrootcert=/ca.pem", "host=host sslmode=verify-full"} {
		if RequireVerifiedTLS(endpoint) == nil {
			t.Fatal("unverified transport accepted")
		}
	}
	for _, scheme := range []string{"postgres", "postgresql"} {
		if err := RequireVerifiedTLS(scheme + "://host/db?sslmode=verify-full&sslrootcert=/ca.pem"); err != nil {
			t.Fatal(err)
		}
	}
}
