package commerce

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func signature(b []byte, secret string, at int64) string {
	h := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(h, "%d.", at)
	h.Write(b)
	return fmt.Sprintf("t=%d,v1=%s", at, hex.EncodeToString(h.Sum(nil)))
}
func TestWebhookIntegrityAndRotation(t *testing.T) {
	now := time.Now()
	secret := "whsec_private_unit_test_key"
	body := []byte(`{"id":"evt_123"}`)
	valid := signature(body, secret, now.Unix())
	for _, tc := range []struct {
		name, header, body string
		valid              bool
	}{{"valid", valid, string(body), true}, {"rotation", valid + ",v1=00", string(body), true}, {"altered", valid, `{}`, false}, {"stale", signature(body, secret, now.Add(-6*time.Minute).Unix()), string(body), false}, {"future", signature(body, secret, now.Add(6*time.Minute).Unix()), string(body), false}, {"duplicate timestamp", valid + fmt.Sprintf(",t=%d", now.Unix()), string(body), false}, {"missing", "", string(body), false}, {"bad hex", "t=123,v1=zz", string(body), false}} {
		t.Run(tc.name, func(t *testing.T) {
			if (Verify([]byte(tc.body), tc.header, secret, now) == nil) != tc.valid {
				t.Fatal("signature boundary")
			}
		})
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestCheckoutFrozenAmountEndpointAndIdempotency(t *testing.T) {
	c := Client{HTTP: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://api.stripe.com/v1/checkout/sessions" || r.Header.Get("Idempotency-Key") != "income-order:order" || r.Header.Get("Stripe-Version") != APIVersion {
			t.Fatal("unbounded request")
		}
		r.ParseForm()
		if r.Form.Get("line_items[0][price_data][unit_amount]") != "9900" || r.Form.Get("metadata[order_id]") != "order" || r.Form.Get("line_items[0][price_data][currency]") != "pln" {
			t.Fatal("incorrect frozen values")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"cs_test_1","url":"https://checkout.stripe.com/c/pay/1","livemode":false}`))}, nil
	})}}
	_, e := c.Create(context.Background(), Keys{SecretKey: "sk_test_private_test"}, CheckoutInput{OrderID: "order", Amount: 9900})
	if e != nil {
		t.Fatal(e)
	}
}
func TestCheckoutRejectsUnsafeRedirectAndModeMismatch(t *testing.T) {
	for _, raw := range []string{`{"id":"cs_test_1","url":"https://evil.test/pay","livemode":false}`, `{"id":"cs_test_1","url":"https://checkout.stripe.com/c/pay/1","livemode":true}`, `{"id":"cs_test_1","url":"http://checkout.stripe.com/pay","livemode":false}`} {
		c := Client{HTTP: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw))}, nil
		})}}
		if _, e := c.Create(context.Background(), Keys{SecretKey: "sk_test_private"}, CheckoutInput{}); e == nil {
			t.Fatal("accepted unsafe checkout")
		}
	}
}
