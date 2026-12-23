package provider

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestHTTPErrorClassificationAndRetryAfter(t *testing.T) {
	header := http.Header{"Retry-After": []string{"7"}}
	temporary := NewHTTPError("openai", 429, "req_1", header, []byte(`{"error":{"code":"rate_limit_exceeded","message":"secret omitted"}}`))
	if !temporary.Temporary() || temporary.RetryAfter() != 7*time.Second || temporary.Code != "rate_limit_exceeded" || temporary.RequestID != "req_1" {
		t.Fatalf("error=%+v", temporary)
	}
	for _, body := range []string{`{"error":{"code":"invalid_api_key"}}`, `{"error":{"code":"billing_hard_limit"}}`, `{"error":{"code":"insufficient_quota"}}`} {
		if NewHTTPError("openai", 429, "", nil, []byte(body)).Temporary() {
			t.Fatalf("terminal body %s classified transient", body)
		}
	}
	date := time.Now().Add(5 * time.Second).UTC().Format(http.TimeFormat)
	dated := NewHTTPError("provider", 503, "", http.Header{"Retry-After": []string{date}}, nil)
	if dated.RetryAfter() <= 0 {
		t.Fatal("HTTP date retry was not parsed")
	}
}

func TestHTTPErrorClassifiesQuotaAndContextOverflow(t *testing.T) {
	for name, test := range map[string]struct {
		status          int
		body            string
		quota, overflow bool
	}{
		"openai quota":         {429, `{"error":{"code":"insufficient_quota","message":"You exceeded your current quota"}}`, true, false},
		"anthropic credits":    {400, `{"type":"error","error":{"type":"invalid_request_error","message":"Your credit balance is too low to access the API."}}`, true, false},
		"payment required":     {402, `{}`, true, false},
		"openai context":       {400, `{"error":{"code":"context_length_exceeded","message":"maximum context length"}}`, false, true},
		"anthropic long input": {400, `{"type":"error","error":{"type":"invalid_request_error","message":"prompt is too long: 210000 tokens > 200000 maximum"}}`, false, true},
		"gateway credit code":  {429, `{"error":{"code":"credit_balance_exhausted"}}`, true, false},
		"rate limit":           {429, `{"error":{"code":"rate_limit_exceeded"}}`, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			err := NewHTTPError("provider", test.status, "", nil, []byte(test.body))
			if err.Exhausted() != test.quota || err.ContextOverflow() != test.overflow {
				t.Fatalf("quota=%v overflow=%v", err.Exhausted(), err.ContextOverflow())
			}
			if (test.quota || test.overflow) && err.Temporary() {
				t.Fatal("quota or overflow classified as transient")
			}
			if strings.Contains(err.Error(), "maximum") || strings.Contains(err.Error(), "credit balance") {
				t.Fatalf("provider message leaked into error text: %s", err)
			}
		})
	}
}

func TestBareQuotaCodeDoesNotProveBillingExhaustion(t *testing.T) {
	err := NewHTTPError("openai", 429, "", nil, []byte(`{"error":{"code":"quota_exceeded","message":"request limit"}}`))
	if err.Exhausted() || !err.Temporary() {
		t.Fatal("ambiguous request quota was treated as terminal billing", err)
	}
}
