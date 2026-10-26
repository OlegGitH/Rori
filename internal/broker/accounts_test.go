package broker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestBrokerSpecAndKeys(t *testing.T) {
	for _, s := range []Spec{{"alpaca", "paper"}, {"alpaca", "live"}, {"trading212", "demo"}, {"trading212", "live"}} {
		if !s.Valid() || !strings.HasPrefix(s.Origin(), "https://") {
			t.Fatal(s)
		}
	}
	for _, s := range []Spec{{"alpaca", "demo"}, {"trading212", "paper"}, {"ibkr", "live"}, {"http://localhost", "live"}} {
		if s.Valid() || s.Origin() != "" {
			t.Fatal(s)
		}
	}
	for _, k := range []Keys{{"key:evil", "secret"}, {" key", "secret"}, {"valid", "a\nsecret"}, {"", "secret"}, {"ää", "secret"}} {
		if k.Valid() {
			t.Fatal("invalid key accepted")
		}
	}
	if !KeysValidForTest() {
		t.Fatal("valid keys rejected")
	}
}
func KeysValidForTest() bool { return (Keys{"test-key", "test-secret"}).Valid() }
func TestBrokerAlpacaAuthSnapshotsAndFixedReads(t *testing.T) {
	count := 0
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		count++
		if r.Method != "GET" || r.URL.Host != "paper-api.alpaca.markets" || r.Header.Get("APCA-API-KEY-ID") != "test-key" || r.Header.Get("APCA-API-SECRET-KEY") != "test-secret" {
			t.Fatal("incorrect request")
		}
		body := `{"account_number":"full-account-12345678","currency":"USD","equity":"1220.34","cash":"120.00"}`
		if r.URL.Path == "/v2/positions" {
			body = `[{"symbol":"AAPL","qty":"2.5","market_value":"1100.34"}]`
		} else if r.URL.Path != "/v2/account" {
			t.Fatal("unexpected path", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
	p, err := Fetch(t.Context(), client, Spec{"alpaca", "paper"}, Keys{"test-key", "test-secret"})
	if err != nil || count != 2 || p.Account != "••••5678" || p.TotalValue != "1220.34" || len(p.Positions) != 1 {
		t.Fatal(p, err)
	}
	raw, _ := json.Marshal(p)
	if strings.Contains(string(raw), "full-account") || strings.Contains(string(raw), "test-secret") {
		t.Fatal("private source leaked")
	}
}
func TestBrokerTrading212UsesCurrentSchemaAndBasicAuth(t *testing.T) {
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		k, s, ok := r.BasicAuth()
		if !ok || k != "test-key" || s != "test-secret" || r.Method != "GET" || r.URL.Host != "demo.trading212.com" {
			t.Fatal("incorrect authentication")
		}
		body := `{"id":12345678,"currency":"EUR","totalValue":340.25,"cash":{"availableToTrade":100.25}}`
		if r.URL.Path == "/api/v0/equity/positions" {
			body = `[{"quantity":2,"instrument":{"ticker":"SAP_DE_EQ","currency":"EUR"},"walletImpact":{"currency":"EUR","currentValue":240}}]`
		} else if r.URL.Path != "/api/v0/equity/account/summary" {
			t.Fatal(r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
	p, err := Fetch(t.Context(), client, Spec{"trading212", "demo"}, Keys{"test-key", "test-secret"})
	if err != nil || p.AvailableCash != "100.25" || p.Positions[0].Symbol != "SAP_DE_EQ" || p.Positions[0].MarketValue != "240" {
		t.Fatal(p, err)
	}
}
func TestBrokerFailuresSanitizedAndNoRedirectLeak(t *testing.T) {
	for _, v := range []struct {
		status int
		code   string
	}{{401, "authentication_failed"}, {403, "permission_denied"}, {429, "rate_limited"}, {503, "unavailable"}, {302, "redirect_blocked"}} {
		t.Run(v.code, func(t *testing.T) {
			calls := 0
			client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: v.status, Header: http.Header{"Location": []string{"https://attacker.example/"}, "Retry-After": []string{"12"}}, Body: io.NopCloser(strings.NewReader("test-secret reflected in provider body")), Request: r}, nil
			})}
			_, err := Fetch(t.Context(), client, Spec{"alpaca", "live"}, Keys{"test-key", "test-secret"})
			e, ok := err.(*Error)
			if !ok || e.Code != v.code || strings.Contains(err.Error(), "test-secret") || calls != 1 {
				t.Fatal(err, calls)
			}
			if v.status == 429 && e.RetryAfter != 12 {
				t.Fatal(e)
			}
		})
	}
}
func TestBrokerRejectsMissingInvalidOversizedAndIncompleteSnapshots(t *testing.T) {
	for _, body := range []string{`{}`, `null`, `{"account_number":"1234","currency":"USD","equity":"NaN","cash":"1"}`, strings.Repeat("a", (512<<10)+1)} {
		client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
		})}
		if _, err := Fetch(t.Context(), client, Spec{"alpaca", "paper"}, Keys{"test-key", "test-secret"}); err == nil {
			t.Fatal("invalid accepted")
		}
	}
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) { return nil, fmt.Errorf("transport exposes test-secret") })}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := Fetch(ctx, client, Spec{"alpaca", "paper"}, Keys{"test-key", "test-secret"})
	if err == nil || err.Error() != "Broker request failed: timeout" {
		t.Fatal(err)
	}
}
func TestBrokerPositionBoundsAndUnknowns(t *testing.T) {
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		body := `{"account_number":"1234","currency":"USD","equity":"10","cash":"0"}`
		if r.URL.Path == "/v2/positions" {
			v := []map[string]string{}
			for i := 0; i < 70; i++ {
				v = append(v, map[string]string{"symbol": "AAPL", "qty": "0.1", "market_value": "1"})
			}
			raw, _ := json.Marshal(v)
			body = string(raw)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
	p, e := Fetch(t.Context(), client, Spec{"alpaca", "paper"}, Keys{"test-key", "test-secret"})
	if e != nil || !p.Truncated || len(p.Positions) != 50 || p.TotalPositions != 70 {
		t.Fatal(p, e)
	}
	p.TotalValue = ""
	if p.Valid() {
		t.Fatal("missing value became zero")
	}
}

func TestBrokerScientificNumbersPreserveValueWithoutRounding(t *testing.T) {
	for input, want := range map[string]string{"2.4e2": "240", "1e-6": "0.000001", "0e-8": "0", "100.50": "100.50", "1e-13": "", "1e99": "", "NaN": ""} {
		if got := numberText(json.Number(input)); got != want {
			t.Fatal(input, got, want)
		}
	}
}
