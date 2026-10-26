// Package databaseconfig validates shared database transport requirements.
package databaseconfig

import (
	"errors"
	"net/url"
)

// RequireVerifiedTLS rejects libpq fallback, opportunistic encryption, and
// unverified server identities. pgx validates and reads the root file itself.
func RequireVerifiedTLS(databaseURL string) error {
	database, err := url.Parse(databaseURL)
	if err != nil || (database.Scheme != "postgres" && database.Scheme != "postgresql") || database.Hostname() == "" || database.Query().Get("sslmode") != "verify-full" || database.Query().Get("sslrootcert") == "" {
		return errors.New("production DATABASE_URL requires PostgreSQL verify-full TLS and an explicit sslrootcert; use the certificate's verified DNS host")
	}
	return nil
}
