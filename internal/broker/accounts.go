// Package broker implements a fixed, read-only brokerage API surface.
package broker

import (
	"context"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Spec struct {
	Provider    string `json:"provider"`
	Environment string `json:"environment"`
}

func (s Spec) Valid() bool {
	return (s.Provider == "alpaca" && (s.Environment == "paper" || s.Environment == "live")) || (s.Provider == "trading212" && (s.Environment == "demo" || s.Environment == "live"))
}
func (s Spec) CredentialProvider() string { return "broker-" + s.Provider + "-" + s.Environment }
func (s Spec) Origin() string {
	if !s.Valid() {
		return ""
	}
	if s.Provider == "alpaca" {
		if s.Environment == "paper" {
			return "https://paper-api.alpaca.markets"
		}
		return "https://api.alpaca.markets"
	}
	return "https://" + s.Environment + ".trading212.com"
}

type Keys struct {
	APIKey    string `json:"api_key"`
	APISecret string `json:"api_secret"`
}

func (k Keys) Valid() bool {
	for _, v := range []string{k.APIKey, k.APISecret} {
		if len(v) < 4 || len(v) > 2048 || strings.TrimSpace(v) != v || strings.ContainsAny(v, "\r\n\t ") {
			return false
		}
		for _, r := range v {
			if r < 33 || r > 126 {
				return false
			}
		}
	}
	return !strings.Contains(k.APIKey, ":")
}

type Position struct {
	Symbol      string `json:"symbol"`
	Currency    string `json:"currency"`
	Quantity    string `json:"quantity"`
	MarketValue string `json:"market_value"`
}
type Portfolio struct {
	Account        string     `json:"account"`
	Currency       string     `json:"currency"`
	TotalValue     string     `json:"total_value"`
	AvailableCash  string     `json:"available_cash"`
	Positions      []Position `json:"positions"`
	TotalPositions int        `json:"total_positions"`
	Truncated      bool       `json:"truncated"`
}
type Error struct {
	Code       string `json:"code"`
	RetryAfter int    `json:"retry_after"`
}

func (e *Error) Error() string { return "Broker request failed: " + e.Code }

var decimal = regexp.MustCompile(`^-?[0-9]{1,20}(\.[0-9]{1,12})?$`)
var currency = regexp.MustCompile(`^[A-Z]{3}$`)

func Mask(v string) string {
	if len(v) > 4 {
		v = v[len(v)-4:]
	}
	return "••••" + v
}

var scientific = regexp.MustCompile(`^-?[0-9]{1,20}(\.[0-9]{1,12})?[eE][+-]?[0-9]{1,2}$`)

// JSON numbers may use scientific notation. Normalize exactly, never through
// a float or silent rounding; values outside supported precision are rejected.
func numberText(n json.Number) string {
	value := n.String()
	if decimal.MatchString(value) {
		return value
	}
	if !scientific.MatchString(value) {
		return ""
	}
	r, ok := new(big.Rat).SetString(value)
	if !ok {
		return ""
	}
	exact := strings.TrimRight(strings.TrimRight(r.FloatString(12), "0"), ".")
	restored, ok := new(big.Rat).SetString(exact)
	if !ok || r.Cmp(restored) != 0 || !decimal.MatchString(exact) {
		return ""
	}
	return exact
}
func validAmount(v string) bool { return decimal.MatchString(v) }
func validSymbol(v string) bool {
	return len(v) > 0 && len(v) <= 40 && !strings.ContainsAny(v, "\r\n\t<>")
}
func (p Portfolio) Valid() bool {
	if !strings.HasPrefix(p.Account, "••••") || len(p.Account) > 16 || !currency.MatchString(p.Currency) || !validAmount(p.TotalValue) || !validAmount(p.AvailableCash) || p.Positions == nil || len(p.Positions) > 50 || p.TotalPositions < len(p.Positions) || p.Truncated != (p.TotalPositions > len(p.Positions)) {
		return false
	}
	for _, v := range p.Positions {
		if !validSymbol(v.Symbol) || !currency.MatchString(v.Currency) || !validAmount(v.Quantity) || !validAmount(v.MarketValue) {
			return false
		}
	}
	return true
}
func failure(code string) *Error { return &Error{Code: code} }
func read(ctx context.Context, client *http.Client, s Spec, k Keys, path string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.Origin()+path, nil)
	if err != nil {
		return failure("invalid_request")
	}
	req.Header.Set("Accept", "application/json")
	if s.Provider == "alpaca" {
		req.Header.Set("APCA-API-KEY-ID", k.APIKey)
		req.Header.Set("APCA-API-SECRET-KEY", k.APISecret)
	} else {
		req.SetBasicAuth(k.APIKey, k.APISecret)
	}
	response, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return failure("timeout")
		}
		return failure("unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		e := failure("unavailable")
		switch response.StatusCode {
		case 401:
			e.Code = "authentication_failed"
		case 403:
			e.Code = "permission_denied"
		case 429:
			e.Code = "rate_limited"
		case 301, 302, 303, 307, 308:
			e.Code = "redirect_blocked"
		}
		if e.Code == "rate_limited" {
			e.RetryAfter = 60
			if n, x := strconv.Atoi(response.Header.Get("Retry-After")); x == nil && n > 0 {
				e.RetryAfter = n
			} else if reset, x := strconv.ParseInt(response.Header.Get("x-ratelimit-reset"), 10, 64); x == nil {
				e.RetryAfter = int(time.Until(time.Unix(reset, 0)).Seconds()) + 1
			}
			if e.RetryAfter < 1 {
				e.RetryAfter = 1
			}
			if e.RetryAfter > 3600 {
				e.RetryAfter = 3600
			}
		}
		return e
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, (512<<10)+1))
	if err != nil || len(raw) > 512<<10 || json.Unmarshal(raw, target) != nil {
		return failure("invalid_response")
	}
	return nil
}

// Fetch performs only account and position GETs. No caller-supplied URL, order,
// transfer or redirect is accepted. Financial decimals are preserved as strings.
func Fetch(ctx context.Context, transport *http.Client, s Spec, k Keys) (Portfolio, error) {
	p := Portfolio{Positions: []Position{}}
	if !s.Valid() || !k.Valid() {
		return p, failure("invalid_request")
	}
	if transport == nil {
		transport = &http.Client{Timeout: 12 * time.Second}
	}
	client := *transport
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if s.Provider == "alpaca" {
		var a struct {
			Number   string `json:"account_number"`
			Currency string `json:"currency"`
			Equity   string `json:"equity"`
			Cash     string `json:"cash"`
		}
		if err := read(ctx, &client, s, k, "/v2/account", &a); err != nil {
			return p, err
		}
		if a.Number == "" || len(a.Number) > 128 {
			return p, failure("invalid_response")
		}
		p.Account = Mask(a.Number)
		p.Currency = a.Currency
		p.TotalValue = a.Equity
		p.AvailableCash = a.Cash
		var positions []struct {
			Symbol   string `json:"symbol"`
			Quantity string `json:"qty"`
			Value    string `json:"market_value"`
		}
		if err := read(ctx, &client, s, k, "/v2/positions", &positions); err != nil {
			return p, err
		}
		if positions == nil {
			return p, failure("invalid_response")
		}
		p.TotalPositions = len(positions)
		for i, v := range positions {
			if i >= 50 {
				break
			}
			p.Positions = append(p.Positions, Position{v.Symbol, p.Currency, v.Quantity, v.Value})
		}
	} else {
		var a struct {
			ID       json.Number `json:"id"`
			Currency string      `json:"currency"`
			Value    json.Number `json:"totalValue"`
			Cash     struct {
				Available json.Number `json:"availableToTrade"`
			} `json:"cash"`
		}
		if err := read(ctx, &client, s, k, "/api/v0/equity/account/summary", &a); err != nil {
			return p, err
		}
		if _, err := a.ID.Int64(); err != nil {
			return p, failure("invalid_response")
		}
		p.Account = Mask(a.ID.String())
		p.Currency = a.Currency
		p.TotalValue = numberText(a.Value)
		p.AvailableCash = numberText(a.Cash.Available)
		var positions []struct {
			Quantity   json.Number `json:"quantity"`
			Instrument struct {
				Ticker string `json:"ticker"`
			} `json:"instrument"`
			Wallet struct {
				Currency string      `json:"currency"`
				Value    json.Number `json:"currentValue"`
			} `json:"walletImpact"`
		}
		if err := read(ctx, &client, s, k, "/api/v0/equity/positions", &positions); err != nil {
			return p, err
		}
		if positions == nil {
			return p, failure("invalid_response")
		}
		p.TotalPositions = len(positions)
		for i, v := range positions {
			if i >= 50 {
				break
			}
			p.Positions = append(p.Positions, Position{v.Instrument.Ticker, v.Wallet.Currency, numberText(v.Quantity), numberText(v.Wallet.Value)})
		}
	}
	p.Truncated = p.TotalPositions > len(p.Positions)
	if !p.Valid() {
		return Portfolio{}, failure("invalid_response")
	}
	return p, nil
}
