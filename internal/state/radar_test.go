package state

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestRadarSinceUsesBoundedPeriods(t *testing.T) {
	now := time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC)
	tests := map[string]time.Time{
		"": now.AddDate(0, 0, -7), "24h": now.Add(-24 * time.Hour), "7d": now.AddDate(0, 0, -7),
		"30d": now.AddDate(0, 0, -30), "6m": now.AddDate(0, -6, 0), "1y": now.AddDate(-1, 0, 0),
	}
	for period, expected := range tests {
		actual, err := radarSince(period, now)
		if err != nil || !actual.Equal(expected) {
			t.Fatalf("radarSince(%q) = %v, %v; want %v", period, actual, err, expected)
		}
	}
	if _, err := radarSince("forever", now); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unsupported period error = %v", err)
	}
}

func TestRadarPageBounds(t *testing.T) {
	filter := RadarFilter{}
	if err := radarPage(&filter); err != nil || filter.Limit != 50 {
		t.Fatalf("default filter = %#v, %v", filter, err)
	}
	for _, invalid := range []RadarFilter{{Limit: 101}, {Limit: 10, Offset: -1}, {Limit: 10, Query: string(make([]byte, 513))}} {
		if err := radarPage(&invalid); !errors.Is(err, ErrInvalid) {
			t.Fatalf("expected invalid filter for %#v, got %v", invalid, err)
		}
	}
}

func TestIntegrationWorldFutureRadarSeedAndLineage(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	overview, err := s.RadarOverview(ctx, "7d")
	if err != nil {
		t.Fatal(err)
	}
	if !containsAll(overview, `"dataset": "seeded_milestone_1"`, `"active_events": 12`, `"active_forecasts": 12`) {
		t.Fatalf("unexpected overview: %s", overview)
	}
	event, err := s.RadarEvent(ctx, "agent-runtime-enterprise-pilot")
	if err != nil {
		t.Fatal(err)
	}
	if !containsAll(event, `"classification": "REPORTED_CLAIM"`, `"credibility_class": "level_1"`, `"archive_hash": "sha256:seed-agent"`) {
		t.Fatalf("event lineage missing: %s", event)
	}
	events, err := s.RadarEvents(ctx, RadarFilter{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if !containsAll(events, `"forecast":`, `"title": "Enterprise agent-control infrastructure becomes standard"`, `"previous_confidence": 76`) {
		t.Fatalf("event forecast impact missing: %s", events)
	}
	forecast, err := s.RadarForecast(ctx, "enterprise-agent-control")
	if err != nil {
		t.Fatal(err)
	}
	if !containsAll(forecast, `"previous_confidence": 76`, `"confidence": 83`, `"stance": "supports"`, `"stance": "contradicts"`) {
		t.Fatalf("forecast history/evidence missing: %s", forecast)
	}
	if _, err = s.Pool.Exec(ctx, "UPDATE radar_forecast_updates SET reason='rewritten' WHERE id='upd-current-frc-ai'"); err == nil {
		t.Fatal("forecast history was mutable")
	}
}

func TestIntegrationRadarRefreshIsPersistedAndExclusive(t *testing.T) {
	s := integrationStore(t)
	ctx := WithActor(context.Background(), "user:owner")
	first, err := s.StartRadarRefresh(ctx, "test-feed")
	if err != nil {
		t.Fatal(err)
	}
	if first.Ref == "" || first.Status != "running" {
		t.Fatalf("refresh = %#v", first)
	}
	if _, err = s.StartRadarRefresh(ctx, "test-feed"); !errors.Is(err, ErrConflict) {
		t.Fatalf("parallel refresh error = %v", err)
	}
	if err = s.FailRadarRefresh(ctx, first.ID, "test cleanup"); err != nil {
		t.Fatal(err)
	}
	status, err := s.RadarRefreshStatus(ctx)
	if err != nil || !containsAll(status, `"status": "failed"`, `"error": "test cleanup"`) {
		t.Fatalf("status = %s, %v", status, err)
	}
}

func containsAll(data []byte, values ...string) bool {
	text := string(data)
	for _, value := range values {
		if !strings.Contains(text, value) {
			return false
		}
	}
	return true
}

func TestIntegrationRadarRefreshRecoversOnlyExpiredRuns(t *testing.T) {
	s := integrationStore(t)
	ctx := WithActor(context.Background(), "user:owner")
	first, err := s.StartRadarRefresh(ctx, "interrupted-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.FailRadarRefresh(ctx, first.ID, "cleanup") })
	// A recent refresh remains exclusive, even when a second caller retries.
	if _, err = s.StartRadarRefresh(ctx, "retry-test"); !errors.Is(err, ErrConflict) {
		t.Fatalf("active refresh lost exclusivity: %v", err)
	}
	if _, err = s.Pool.Exec(ctx, "UPDATE radar_refresh_runs SET started_at=now()-interval '3 minutes' WHERE id=$1", first.ID); err != nil {
		t.Fatal(err)
	}
	next, err := s.StartRadarRefresh(ctx, "retry-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.FailRadarRefresh(ctx, next.ID, "cleanup") })
	var status, reason string
	if err = s.Pool.QueryRow(ctx, "SELECT status,error FROM radar_refresh_runs WHERE id=$1", first.ID).Scan(&status, &reason); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || !strings.Contains(reason, "interrupted") {
		t.Fatalf("interrupted refresh = %s %s", status, reason)
	}
	if next.ID == first.ID || next.Status != "running" {
		t.Fatalf("new refresh = %#v", next)
	}
	if err = s.CompleteRadarRefresh(ctx, first.ID, "late-run", "late completion", nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("expired refresh accepted late result: %v", err)
	}
}
