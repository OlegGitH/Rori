package api

import (
	"encoding/json"
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"
)

func TestIntegrationHistoryHTTPPagesAndAuthority(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	if err := state.Migrate(t.Context(), databaseURL); err != nil {
		t.Fatal(err)
	}
	admin, err := state.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if _, err = admin.Pool.Exec(t.Context(), `GRANT USAGE ON SCHEMA public TO jarvis; GRANT SELECT,INSERT,UPDATE ON ALL TABLES IN SCHEMA public TO jarvis; GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO jarvis; REVOKE UPDATE,DELETE,TRUNCATE ON events FROM jarvis`); err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	parsed.User = url.UserPassword("jarvis", os.Getenv("RORI_DB_PASSWORD"))
	app, err := state.Open(t.Context(), parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	prefix := "http-history-" + state.ID()
	if _, err = admin.Pool.Exec(t.Context(), `INSERT INTO projects(id,organization_id,title,created_at) SELECT md5($1||g::text),$2,$1||g::text,$3 FROM generate_series(1,151) g`, prefix, state.BootstrapOrganizationID, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	token := "history-integration-token-long-enough"
	server := httptest.NewServer((&Server{Store: app, Token: token}).Handler())
	defer server.Close()
	get := func(path, credential string) (int, state.RecordPage) {
		t.Helper()
		request, _ := http.NewRequest("GET", server.URL+path, nil)
		if credential != "" {
			request.Header.Set("Authorization", "Bearer "+credential)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var page state.RecordPage
		if response.StatusCode == 200 {
			if err = json.NewDecoder(response.Body).Decode(&page); err != nil {
				t.Fatal(err)
			}
		}
		return response.StatusCode, page
	}
	path := "/v1/record-history/projects?limit=100&query=" + url.QueryEscape(prefix)
	if code, _ := get(path, ""); code != 401 {
		t.Fatalf("unauthenticated=%d", code)
	}
	code, first := get(path, token)
	if code != 200 || len(first.Items) != 100 || !first.HasMore {
		t.Fatalf("first code%d items%d", code, len(first.Items))
	}
	code, second := get(path+"&cursor="+url.QueryEscape(first.NextCursor), token)
	if code != 200 || len(second.Items) != 51 || second.HasMore {
		t.Fatalf("second code%d items%d", code, len(second.Items))
	}
	if code, _ := get(path+"&organization_id=foreign", token); code != 400 {
		t.Fatalf("organization override=%d", code)
	}
	if code, _ := get("/v1/record-history/provider_credentials", token); code != 400 {
		t.Fatalf("private collection=%d", code)
	}
}
