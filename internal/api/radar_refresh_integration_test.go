package api

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"paro/internal/state"
)

type fixedRadarSearch struct{ items []state.RadarNewsItem }

func (search fixedRadarSearch) Search(context.Context) ([]state.RadarNewsItem, error) {
	return search.items, nil
}

func TestIntegrationRadarRefreshPersistsNewsAndLaunchesJarvis(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	if err := state.Migrate(context.Background(), databaseURL); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	token := "radar-refresh-integration-token-32-bytes"
	suffix := state.ID()
	search := fixedRadarSearch{items: []state.RadarNewsItem{{
		ID: state.ID(), URL: "https://news.example.test/" + suffix, Title: "Grid capacity expands", Summary: "A test source report.",
		Publisher: "Integration Publisher", Domain: "energy", Language: "en", PublishedAt: time.Now().UTC().Add(-time.Minute),
		ImageURL: "https://images.example.test/" + suffix + ".jpg", ImageAlt: "Power lines", ImageAttribution: "Integration Publisher",
		ImageSourceURL: "https://news.example.test/" + suffix, ImageLicense: "Test fixture", ImageValidated: true,
	}}}
	policy := ModelPolicy{Quick: "mock::quick", Standard: "mock::standard", Hard: "mock::hard"}
	server := httptest.NewServer((&Server{Store: store, Token: token, Model: "mock", Models: policy, RadarSearch: search, Log: slog.Default()}).Handler())
	defer server.Close()

	status, result := call(t, server.URL, token, http.MethodPost, "/v1/radar/refresh", map[string]any{}, nil)
	if status != http.StatusAccepted {
		t.Fatalf("refresh = %d %#v", status, result)
	}
	latest, ok := result["latest_refresh"].(map[string]any)
	if !ok || latest["status"] != "completed" || latest["item_count"] != float64(1) || latest["jarvis_run_id"] == nil {
		t.Fatalf("latest refresh = %#v", result["latest_refresh"])
	}
	news, ok := result["news"].([]any)
	if !ok || len(news) == 0 {
		t.Fatalf("news = %#v", result["news"])
	}
	first := news[0].(map[string]any)
	if first["image_validated"] != true || first["publisher"] != "Integration Publisher" {
		t.Fatalf("persisted news = %#v", first)
	}

	// The review is routed like any other run, not pinned to the default model.
	status, run := call(t, server.URL, token, http.MethodGet, "/v1/runs/"+latest["jarvis_run_id"].(string), nil, nil)
	if status != http.StatusOK || (run["model"] != policy.Quick && run["model"] != policy.Standard && run["model"] != policy.Hard) {
		t.Fatalf("review run = %d model %v", status, run["model"])
	}
}
