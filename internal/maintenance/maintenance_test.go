package maintenance

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/webhook"
)

type fakeVault struct{}

type fallbackRecorder struct{ organizations []string }

func (r *fallbackRecorder) TickRuntimeFallbacks(ctx context.Context) error {
	r.organizations = append(r.organizations, state.OrganizationID(ctx))
	return nil
}
func TestMaintenanceRunsFallbacksInsideOrganizationContext(t *testing.T) {
	r := &fallbackRecorder{}
	m := Maintainer{Store: &fakeStore{}, RuntimeFallbacks: r, Log: slog.New(slog.DiscardHandler)}
	if err := m.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(r.organizations) != 1 || r.organizations[0] != "org" {
		t.Fatal("unscoped fallback maintenance", r.organizations)
	}
}

func (fakeVault) Seal(string, string, string) ([]byte, []byte, error) { return nil, nil, nil }
func (fakeVault) Open(string, string, []byte, []byte) (string, error) { return "secret", nil }
func (fakeVault) Version() int                                        { return 1 }

type fakeStore struct {
	scannedAt  *time.Time
	findings   int
	hooks      []state.Webhook
	events     []state.Event
	settings   state.OrganizationSettings
	rules      []state.EgressRule
	deliveries []string
}

func (f *fakeStore) SentinelFacts(context.Context) (state.SentinelFacts, error) {
	now := time.Now()
	f.scannedAt = &now
	return state.SentinelFacts{}, nil
}
func (f *fakeStore) RecordFinding(context.Context, state.FindingInput) (bool, error) {
	f.findings++
	return true, nil
}
func (f *fakeStore) OrganizationIDs(context.Context) ([]string, error) { return []string{"org"}, nil }
func (f *fakeStore) SentinelScannedAt(context.Context) (*time.Time, error) {
	return f.scannedAt, nil
}
func (f *fakeStore) Settings(context.Context) (state.OrganizationSettings, error) {
	return f.settings, nil
}
func (f *fakeStore) EgressRules(context.Context) ([]state.EgressRule, error) { return f.rules, nil }
func (f *fakeStore) Webhooks(context.Context) ([]state.Webhook, error)       { return f.hooks, nil }
func (f *fakeStore) PendingWebhookEvents(context.Context, state.Webhook, int) ([]state.Event, error) {
	return f.events, nil
}
func (f *fakeStore) RecordWebhookDelivery(_ context.Context, id string, cursor int64, delivered bool, status string) error {
	f.deliveries = append(f.deliveries, id+" "+strconv.FormatInt(cursor, 10)+" "+strconv.FormatBool(delivered)+" "+status)
	return nil
}

func TestTickDeliversSignedEventsToActiveWebhooks(t *testing.T) {
	var signed bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		timestamp, _ := strconv.ParseInt(r.Header.Get("Jarvis-Timestamp"), 10, 64)
		signed = r.Header.Get("Jarvis-Signature") == webhook.Sign("secret", timestamp, body)
	}))
	defer server.Close()
	store := &fakeStore{
		hooks:  []state.Webhook{{ID: "active", URL: server.URL, Status: "active"}, {ID: "paused", URL: server.URL, Status: "paused"}},
		events: []state.Event{{ID: 7, Type: "security.finding"}},
	}
	m := Maintainer{Store: store, Vault: fakeVault{}, HTTPClient: server.Client(), EgressOptions: egress.Options{LocalEndpoints: []string{server.URL}}, Log: slog.New(slog.DiscardHandler)}
	if err := m.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !signed || len(store.deliveries) != 1 || store.deliveries[0] != "active 7 true HTTP 200" {
		t.Fatalf("signed=%v deliveries=%v", signed, store.deliveries)
	}
	if store.scannedAt == nil {
		t.Fatal("sentinel did not scan")
	}
}

func TestTickRespectsEgressAndScanInterval(t *testing.T) {
	recent := time.Now()
	store := &fakeStore{
		scannedAt: &recent,
		hooks:     []state.Webhook{{ID: "hook", URL: "https://hooks.example.net/x", Status: "active"}},
		events:    []state.Event{{ID: 3}},
		settings:  state.OrganizationSettings{EgressEnforced: true},
		rules:     []state.EgressRule{{Host: "*.example.com"}},
	}
	m := Maintainer{Store: store, Vault: fakeVault{}, Log: slog.New(slog.DiscardHandler)}
	if err := m.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if store.scannedAt != &recent {
		t.Fatal("scanned again inside the interval")
	}
	if len(store.deliveries) != 1 || store.deliveries[0] != "hook 3 false blocked by network rules" {
		t.Fatalf("deliveries=%v", store.deliveries)
	}
}

// An allowed hook must not redirect a signed delivery to a disallowed host.
func TestTickRefusesWebhookRedirectOutsideEgressRules(t *testing.T) {
	reached := false
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer target.Close()
	redirect := "http://localhost:" + target.URL[strings.LastIndex(target.URL, ":")+1:] + "/"
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, redirect, http.StatusTemporaryRedirect)
	}))
	defer origin.Close()
	store := &fakeStore{
		hooks:    []state.Webhook{{ID: "hook", URL: origin.URL, Status: "active"}},
		events:   []state.Event{{ID: 4}},
		settings: state.OrganizationSettings{EgressEnforced: true},
		rules:    []state.EgressRule{{Host: "127.0.0.1"}},
	}
	m := Maintainer{Store: store, Vault: fakeVault{}, HTTPClient: &http.Client{Timeout: 5 * time.Second}, EgressOptions: egress.Options{LocalEndpoints: []string{origin.URL}}, Log: slog.New(slog.DiscardHandler)}
	if err := m.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if reached {
		t.Fatal("the redirect reached a disallowed host")
	}
	if len(store.deliveries) != 1 || store.deliveries[0] != "hook 4 false blocked by network rules" {
		t.Fatalf("deliveries=%v", store.deliveries)
	}
}
