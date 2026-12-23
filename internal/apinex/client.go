// Package apinex implements bounded account reads and the provider opt-in policy.
package apinex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const BaseURL = "https://api.apinex.bond/v1"
const ExampleModel = "free/kimi-k3"

var ErrDisabled = errors.New("APINex is disabled for this organization; enable it in the credential vault")

func Allowed(enabled, freeOnly bool, model string) error {
	if !enabled {
		return ErrDisabled
	}
	if freeOnly && (!strings.HasPrefix(model, "free/") || len(strings.TrimPrefix(model, "free/")) == 0) {
		return errors.New("APINex is restricted to free/ model IDs")
	}
	return nil
}
func ValidEndpoint(endpoint string) bool {
	if endpoint == "" {
		return true
	}
	u, e := url.Parse(endpoint)
	if e != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost") {
		return true
	}
	return u.Scheme == "https" && u.Host == "api.apinex.bond" && (strings.TrimRight(u.Path, "/") == "/v1" || strings.TrimRight(u.Path, "/") == "/v1/chat/completions")
}

type Model struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Free          bool   `json:"free"`
	ContextLength *int64 `json:"context_length"`
}
type Account struct {
	WalletUSD                   *float64 `json:"wallet_usd"`
	ReservedUSD                 *float64 `json:"reserved_usd"`
	RPM                         *float64 `json:"rpm"`
	FreeTokensRemaining         *float64 `json:"free_tokens_remaining"`
	FreeTokensLimit             *float64 `json:"free_tokens_limit"`
	SubscriptionTokensRemaining *float64 `json:"subscription_tokens_remaining"`
}
type Client struct {
	HTTP     *http.Client
	Endpoint string
}

func (c Client) get(ctx context.Context, secret, path string) (map[string]any, error) {
	root := strings.TrimRight(c.Endpoint, "/")
	if root == "" {
		root = BaseURL
	}
	root = strings.TrimSuffix(root, "/chat/completions")
	if !ValidEndpoint(root) {
		return nil, errors.New("APINex requires the official API endpoint")
	}
	request, e := http.NewRequestWithContext(ctx, http.MethodGet, root+path, nil)
	if e != nil {
		return nil, e
	}
	request.Header.Set("Authorization", "Bearer "+secret)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "Rori-APINex/1.0")
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	response, e := client.Do(request)
	if e != nil {
		return nil, errors.New("APINex could not be reached")
	}
	defer response.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
	if e != nil || len(raw) > 1<<20 {
		return nil, errors.New("APINex response exceeds the allowed size")
	}
	if response.StatusCode != 200 {
		return nil, fmt.Errorf("APINex returned HTTP %d; check the key, account allowance and provider status", response.StatusCode)
	}
	var body map[string]any
	if json.Unmarshal(raw, &body) != nil {
		return nil, errors.New("APINex returned invalid JSON")
	}
	return body, nil
}
func (c Client) Models(ctx context.Context, secret string, freeOnly bool) ([]Model, error) {
	body, e := c.get(ctx, secret, "/models")
	if e != nil {
		return nil, e
	}
	items, ok := body["data"].([]any)
	if !ok {
		return nil, errors.New("APINex model catalog has an unsupported format")
	}
	out := []Model{}
	seen := map[string]bool{}
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		id, _ := item["id"].(string)
		if id == "" || len(id) > 128 || seen[id] || strings.ContainsAny(id, " \r\n\t") {
			continue
		}
		free := strings.HasPrefix(id, "free/")
		if freeOnly && !free {
			continue
		}
		name, _ := item["name"].(string)
		if name == "" || len(name) > 256 {
			name = id
		}
		m := Model{ID: id, Name: name, Free: free}
		if n, ok := item["context_length"].(float64); ok && n > 0 && n < 100000000 {
			v := int64(n)
			m.ContextLength = &v
		}
		out = append(out, m)
		seen[id] = true
		if len(out) >= 500 {
			break
		}
	}
	return out, nil
}
func (c Client) Balance(ctx context.Context, secret string) (Account, error) {
	body, e := c.get(ctx, secret, "/balance")
	if e != nil {
		return Account{}, e
	}
	if data, ok := body["data"].(map[string]any); ok {
		body = data
	}
	value := func(keys ...string) *float64 {
		for _, key := range keys {
			if n, ok := body[key].(float64); ok && n >= 0 {
				return &n
			}
		}
		return nil
	}
	return Account{WalletUSD: value("balance_usd", "wallet_usd"), ReservedUSD: value("reserved_usd", "reserved_balance_usd"), RPM: value("rpm", "rate_limit_rpm"), FreeTokensRemaining: value("free_tokens_remaining", "remaining_free_tokens"), FreeTokensLimit: value("free_tokens_limit", "daily_free_token_limit"), SubscriptionTokensRemaining: value("subscription_tokens_remaining")}, nil
}
