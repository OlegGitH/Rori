package api

import (
	"net/http"
	"paro/internal/state"
	"testing"
	"time"
)

func TestIntegrationRadarArticleAPI(t *testing.T) {
	server, token := integrationServer(t)
	status, p := call(t, server.URL, token, http.MethodPost, "/v1/projects", map[string]string{"title": "Science API fixture"}, nil)
	if status != 201 {
		t.Fatal(status, p)
	}
	slug := "science-" + state.ID()
	in := state.RadarArticleInput{Slug: slug, ProjectID: p["id"].(string), OperationKey: state.ID(), Content: state.RadarArticleContent{Title: "Evidence-backed article", Summary: "An explicit draft", Discipline: "physics", Format: "feature", Maturity: "Lab research", WhyImportant: "It can be tested", Limitations: "Needs replication", WatchNext: "New data", CheckedAt: time.Now().UTC().Add(-time.Second), Sections: []state.RadarArticleSection{{ID: "observation", Title: "Finding", Body: "A reported observation", Kind: "reported", SourceIDs: []string{"source"}}}, Sources: []state.RadarArticleSource{{ID: "source", Title: "Paper", URL: "https://nature.com/article", Publisher: "Nature", PublishedDate: "2026-04-03", Access: "abstract_only", Kind: "paper"}}}}
	status, a := call(t, server.URL, token, http.MethodPost, "/v1/radar/articles", in, nil)
	if status != 201 || a["version"] != float64(1) {
		t.Fatal(status, a)
	}
	status, b := call(t, server.URL, token, http.MethodPost, "/v1/radar/articles", in, nil)
	if status != 201 || b["version_id"] != a["version_id"] {
		t.Fatal("duplicate", status, b)
	}
	status, b = call(t, server.URL, token, http.MethodGet, "/v1/radar/articles/"+slug, nil, nil)
	if status != 200 || b["id"] != a["id"] {
		t.Fatal(status, b)
	}
	status, b = call(t, server.URL, token, http.MethodGet, "/v1/radar/articles/"+slug+"/history", nil, nil)
	if status != 200 || len(b["items"].([]any)) != 1 {
		t.Fatal("history", status, b)
	}
	status, _ = call(t, server.URL, "", http.MethodGet, "/v1/radar/articles", nil, nil)
	if status != 401 {
		t.Fatal("unauthenticated", status)
	}
	status, _ = call(t, server.URL, token, http.MethodGet, "/v1/radar/articles/unknown-slug", nil, nil)
	if status != 404 {
		t.Fatal("missing", status)
	}
	in.Content.Sections[0].SourceIDs = []string{"missing"}
	status, _ = call(t, server.URL, token, http.MethodPost, "/v1/radar/articles", in, nil)
	if status != 400 {
		t.Fatal("malformed", status)
	}
}
