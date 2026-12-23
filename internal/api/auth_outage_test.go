package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OlegGitH/Rori/internal/state"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAuthenticationDatabaseOutageIsNotExpiredCredential(t *testing.T) {
	// No database is required: a refused connection reproduces the outage.
	pool, err := pgxpool.New(context.Background(), "postgres://unused:unused@127.0.0.1:1/unused?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	handler := (&Server{Store: &state.Store{Pool: pool}, Token: "1234"}).Handler()
	for _, tc := range []struct {
		name, token string
		status      int
	}{
		{"bootstrap during outage", "1234", http.StatusServiceUnavailable},
		{"personal token during outage", "jv_pat_" + strings.Repeat("a", 40), http.StatusServiceUnavailable},
		{"wrong local password", "4321", http.StatusUnauthorized},
		{"missing credential", "", http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/v1/auth/me", nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			if response.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", response.Code, tc.status, response.Body.String())
			}
			if tc.status == http.StatusServiceUnavailable && response.Header().Get("Retry-After") != "5" {
				t.Fatal("outage response must allow retry without discarding the credential")
			}
			if strings.Contains(response.Body.String(), "postgres") || strings.Contains(response.Body.String(), "unused") {
				t.Fatal("authentication response leaked connection details")
			}
		})
	}
}
