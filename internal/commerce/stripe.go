// Package commerce implements the bounded Stripe Checkout transport. It never
// accepts arbitrary endpoints, prices from buyers, or an unpaid return URL as proof.
package commerce

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const APIVersion = "2026-10-28.endive"

var ErrProvider = errors.New("Stripe request failed; check the account and retry the saved order")

type Keys struct {
	SecretKey     string `json:"secret_key"`
	WebhookSecret string `json:"webhook_secret"`
}

func (k Keys) Valid() bool {
	return len(k.SecretKey) >= 20 && len(k.SecretKey) <= 256 && (strings.HasPrefix(k.SecretKey, "sk_test_") || strings.HasPrefix(k.SecretKey, "rk_test_") || strings.HasPrefix(k.SecretKey, "sk_live_") || strings.HasPrefix(k.SecretKey, "rk_live_")) && strings.HasPrefix(k.WebhookSecret, "whsec_") && len(k.WebhookSecret) >= 20 && len(k.WebhookSecret) <= 256
}
func (k Keys) Live() bool { return strings.Contains(k.SecretKey, "_live_") }

type Checkout struct {
	ID            string            `json:"id"`
	URL           string            `json:"url"`
	Live          bool              `json:"livemode"`
	PaymentStatus string            `json:"payment_status"`
	Amount        int64             `json:"amount_total"`
	Currency      string            `json:"currency"`
	PaymentIntent string            `json:"payment_intent"`
	Metadata      map[string]string `json:"metadata"`
}
type CheckoutInput struct {
	OrderID, ProductID, Title, SuccessURL, CancelURL string
	Amount                                           int64
}
type Client struct{ HTTP *http.Client }

func (c Client) Create(ctx context.Context, k Keys, in CheckoutInput) (Checkout, error) {
	v := url.Values{"adaptive_pricing[enabled]": {"false"}, "mode": {"payment"}, "line_items[0][quantity]": {"1"}, "line_items[0][price_data][currency]": {"pln"}, "line_items[0][price_data][unit_amount]": {strconv.FormatInt(in.Amount, 10)}, "line_items[0][price_data][product_data][name]": {in.Title}, "success_url": {in.SuccessURL}, "cancel_url": {in.CancelURL}, "metadata[order_id]": {in.OrderID}, "metadata[product_id]": {in.ProductID}, "payment_intent_data[metadata][order_id]": {in.OrderID}, "payment_method_types[0]": {"card"}}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.stripe.com/v1/checkout/sessions", strings.NewReader(v.Encode()))
	if err != nil {
		return Checkout{}, err
	}
	req.SetBasicAuth(k.SecretKey, "")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Stripe-Version", APIVersion)
	req.Header.Set("Idempotency-Key", "income-order:"+in.OrderID)
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	res, err := client.Do(req)
	if err != nil {
		return Checkout{}, ErrProvider
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 128*1024+1))
	if err != nil || len(raw) > 128*1024 || res.StatusCode != 200 {
		return Checkout{}, ErrProvider
	}
	var out Checkout
	if json.Unmarshal(raw, &out) != nil || !strings.HasPrefix(out.ID, "cs_") || out.Live != k.Live() {
		return Checkout{}, ErrProvider
	}
	u, err := url.Parse(out.URL)
	if err != nil || u.Scheme != "https" || u.Host != "checkout.stripe.com" || u.User != nil {
		return Checkout{}, ErrProvider
	}
	return out, nil
}

// Verify checks the exact raw body, every v1 signature (rotation), and a bounded
// timestamp. Event deduplication belongs to the same transaction as fulfillment.
func Verify(body []byte, header, secret string, now time.Time) error {
	var timestamp int64
	var signatures []string
	times := 0
	for _, p := range strings.Split(header, ",") {
		kv := strings.SplitN(strings.TrimSpace(p), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "t":
			times++
			n, e := strconv.ParseInt(kv[1], 10, 64)
			if e != nil {
				return errors.New("invalid signature")
			}
			timestamp = n
		case "v1":
			signatures = append(signatures, kv[1])
		}
	}
	if times != 1 || timestamp <= 0 || len(secret) < 20 || now.Unix()-timestamp > 300 || timestamp-now.Unix() > 300 {
		return errors.New("stale or invalid signature")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.", timestamp)
	mac.Write(body)
	expected := mac.Sum(nil)
	for _, s := range signatures {
		b, e := hex.DecodeString(s)
		if e == nil && hmac.Equal(b, expected) {
			return nil
		}
	}
	return errors.New("invalid signature")
}

type Event struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Live bool   `json:"livemode"`
	Data struct {
		Object Checkout `json:"object"`
	} `json:"data"`
}
