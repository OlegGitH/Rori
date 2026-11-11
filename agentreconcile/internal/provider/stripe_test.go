package provider

import (
	"agentreconcile/internal/domain"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

const fakeStripeKey = "sk_test_syntheticSyntheticSynthetic0123"

// fakeStripe models the parts of the Stripe refunds API the connector relies
// on: idempotency keys, metadata, cursor pagination, a lost create response and
// a lagging listing.
type fakeStripe struct {
	mu        sync.Mutex
	refunds   []stripeRefund // newest first, as Stripe lists them
	byKey     map[string]stripeRefund
	dropNext  bool
	hideReads int
	pageSize  int
	created   int
	replayed  int
	status    string
}

func (f *fakeStripe) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+fakeStripeKey {
		w.WriteHeader(401)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.Method == "POST" && r.URL.Path == "/v1/refunds":
		key := r.Header.Get("Idempotency-Key")
		if r.ParseForm() != nil || key == "" || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			w.WriteHeader(400)
			return
		}
		refund, seen := f.byKey[key]
		if seen {
			f.replayed++
			w.Header().Set("Idempotent-Replayed", "true")
		} else {
			amount, e := strconv.ParseInt(r.PostForm.Get("amount"), 10, 64)
			intent := r.PostForm.Get("payment_intent")
			if e != nil || intent == "" {
				w.WriteHeader(400)
				return
			}
			f.created++
			status := f.status
			if status == "" {
				status = "succeeded"
			}
			refund = stripeRefund{ID: "re_" + strconv.Itoa(1000+f.created), Amount: amount, PaymentIntent: &intent, Status: status, Metadata: map[string]string{stripeMetadataKey: r.PostForm.Get("metadata[" + stripeMetadataKey + "]")}}
			if reason := r.PostForm.Get("reason"); reason != "" {
				refund.Reason = &reason
			}
			if f.byKey == nil {
				f.byKey = map[string]stripeRefund{}
			}
			f.byKey[key] = refund
			f.refunds = append([]stripeRefund{refund}, f.refunds...)
		}
		if f.dropNext {
			f.dropNext = false
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close()
			return
		}
		w.Header().Set("Request-Id", "req_synthetic1")
		_ = json.NewEncoder(w).Encode(refund)
	case r.Method == "GET" && r.URL.Path == "/v1/refunds":
		intent := r.URL.Query().Get("payment_intent")
		if intent == "" || r.URL.Query().Get("limit") != "100" {
			w.WriteHeader(400)
			return
		}
		visible := []stripeRefund{}
		if f.hideReads > 0 {
			f.hideReads--
		} else {
			for _, refund := range f.refunds {
				if refund.PaymentIntent != nil && *refund.PaymentIntent == intent {
					visible = append(visible, refund)
				}
			}
		}
		start := 0
		if after := r.URL.Query().Get("starting_after"); after != "" {
			start = len(visible)
			for i, refund := range visible {
				if refund.ID == after {
					start = i + 1
				}
			}
		}
		size := f.pageSize
		if size == 0 {
			size = 100
		}
		end := min(start+size, len(visible))
		_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": visible[start:end], "has_more": end < len(visible)})
	default:
		w.WriteHeader(404)
	}
}

func (f *fakeStripe) With(change func(*fakeStripe)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}
func (f *fakeStripe) Counts() (created, replayed int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.created, f.replayed
}

func stripeFixture(t *testing.T) (*fakeStripe, *Stripe, domain.Operation) {
	t.Helper()
	fake := &fakeStripe{}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	s := &Stripe{BaseURL: server.URL, Key: fakeStripeKey, Client: &http.Client{Timeout: time.Second}}
	o := domain.Operation{ID: uuid.NewString(), CreatedAt: time.Now().UTC(), State: domain.Verifying, Deadline: time.Now().Add(time.Hour),
		Input: domain.Input{Type: domain.RefundCreate, Policy: domain.Policy{MaxAttempts: 3, MaxChecks: 6}, Payload: domain.Payload{PaymentIntent: "pi_synthetic104", Amount: 2500, Reason: "requested_by_customer"}}}
	return fake, s, o
}

func TestStripeSuccessIsVerifiedByMetadata(t *testing.T) {
	fake, s, o := stripeFixture(t)
	intent, other := "pi_synthetic104", "pi_other"
	fake.With(func(f *fakeStripe) {
		f.refunds = append(f.refunds,
			stripeRefund{ID: "re_1", Amount: 2500, PaymentIntent: &intent, Status: "succeeded", Metadata: map[string]string{stripeMetadataKey: uuid.NewString()}},
			stripeRefund{ID: "re_2", Amount: 2500, PaymentIntent: &intent, Status: "succeeded"},
			stripeRefund{ID: "re_3", Amount: 2500, PaymentIntent: &other, Status: "succeeded", Metadata: map[string]string{stripeMetadataKey: o.ID}})
	})
	result := s.Execute(context.Background(), o, uuid.NewString())
	if result.Transport != domain.TransportResponse || result.HTTPStatus != 200 || result.Category != "" || result.ProviderRequestID != "req_synthetic1" {
		t.Fatal(result)
	}
	evidence := s.Verify(context.Background(), o, nil)
	if !evidence.Complete || evidence.Contradictory || len(evidence.Entities) != 1 || evidence.Entities[0].Fingerprint != domain.Digest(o.Input.Payload) {
		t.Fatalf("%+v", evidence)
	}
	o.Attempts = 1
	if d := domain.Decide(o, []domain.Attempt{{Transport: domain.TransportResponse}}, s.Capabilities(), evidence, time.Now().UTC()); d.State != domain.Completed {
		t.Fatal(d)
	}
}

// A lost response is ambiguous. Because Stripe deduplicates by idempotency key,
// the retry is safe: it replays the stored result and refunds exactly once.
func TestStripeLostResponseRetriesUnderTheSameIdempotencyKey(t *testing.T) {
	fake, s, o := stripeFixture(t)
	fake.With(func(f *fakeStripe) { f.dropNext, f.hideReads = true, 1 })
	first := s.Execute(context.Background(), o, uuid.NewString())
	if first.Transport != domain.TransportAmbiguous {
		t.Fatal(first)
	}
	o.Attempts = 1
	attempts := []domain.Attempt{{Transport: domain.TransportAmbiguous, Category: "transport"}}
	lagging := s.Verify(context.Background(), o, attempts)
	if !lagging.Complete || len(lagging.Entities) != 0 {
		t.Fatalf("%+v", lagging)
	}
	if d := domain.Decide(o, attempts, s.Capabilities(), lagging, time.Now().UTC()); d.State != domain.RetryScheduled {
		t.Fatal("native idempotency must allow a retry after ambiguity", d)
	}
	second := s.Execute(context.Background(), o, uuid.NewString())
	if second.Transport != domain.TransportResponse || second.Category != "" {
		t.Fatal(second)
	}
	if created, replayed := fake.Counts(); created != 1 || replayed != 1 {
		t.Fatalf("expected one refund and one replay, got created=%d replayed=%d", created, replayed)
	}
	o.Attempts = 2
	evidence := s.Verify(context.Background(), o, attempts)
	if d := domain.Decide(o, attempts, s.Capabilities(), evidence, time.Now().UTC()); d.State != domain.Completed {
		t.Fatal(d)
	}
}

func TestStripePaginationAndTruncation(t *testing.T) {
	fake, s, o := stripeFixture(t)
	if r := s.Execute(context.Background(), o, uuid.NewString()); r.Category != "" {
		t.Fatal(r)
	}
	intent := "pi_synthetic104"
	fake.With(func(f *fakeStripe) {
		for i := 0; i < 5; i++ { // five newer unrelated refunds push ours to the last page
			f.refunds = append([]stripeRefund{{ID: "re_new" + strconv.Itoa(i), Amount: 1, PaymentIntent: &intent, Status: "succeeded"}}, f.refunds...)
		}
		f.pageSize = 2
	})
	if e := s.Verify(context.Background(), o, nil); !e.Complete || len(e.Entities) != 1 {
		t.Fatalf("%+v", e)
	}
	s.MaxPages = 2
	if e := s.Verify(context.Background(), o, nil); e.Complete || len(e.Entities) != 0 {
		t.Fatalf("a truncated listing must not be complete: %+v", e)
	}
}

func TestStripeMismatchAndFailedRefundGoToManualReview(t *testing.T) {
	fake, s, o := stripeFixture(t)
	if r := s.Execute(context.Background(), o, uuid.NewString()); r.Category != "" {
		t.Fatal(r)
	}
	o.Attempts = 1
	attempts := []domain.Attempt{{Transport: domain.TransportResponse}}
	fake.With(func(f *fakeStripe) { f.refunds[0].Amount = 9999 })
	if d := domain.Decide(o, attempts, s.Capabilities(), s.Verify(context.Background(), o, attempts), time.Now().UTC()); d.State != domain.Manual {
		t.Fatal("a refund of a different amount must not be confirmed", d)
	}
	fake.With(func(f *fakeStripe) { f.refunds[0].Amount, f.refunds[0].Status = 2500, "failed" })
	evidence := s.Verify(context.Background(), o, attempts)
	if !evidence.Contradictory {
		t.Fatalf("%+v", evidence)
	}
	if d := domain.Decide(o, attempts, s.Capabilities(), evidence, time.Now().UTC()); d.State != domain.Manual {
		t.Fatal("a failed refund must not be confirmed or repeated", d)
	}
}

func TestStripeFailureClassificationAndGuards(t *testing.T) {
	for status, want := range map[int]string{200: "", 400: "invalid_request", 401: "authentication", 402: "invalid_request", 403: "authentication", 404: "invalid_request", 409: "transient", 429: "rate_limit", 500: "transient", 302: "unexpected_status"} {
		if got := stripeCategory(status); got != want {
			t.Fatal(status, got)
		}
	}
	fake, s, o := stripeFixture(t)
	s.Key = "sk_test_wrongWrongWrongWrong0123"
	if r := s.Execute(context.Background(), o, uuid.NewString()); r.Category != "authentication" {
		t.Fatal(r)
	}
	if e := s.Verify(context.Background(), o, nil); e.Category != "verification_authentication" || e.Complete {
		t.Fatalf("%+v", e)
	}
	s.Key = fakeStripeKey
	ticket := o
	ticket.Input.Type = domain.TicketCreate
	if r := s.Execute(context.Background(), ticket, uuid.NewString()); r.Transport != domain.TransportNotSent || r.Category != "unsupported_operation" {
		t.Fatal(r)
	}
	s.Now = func() time.Time { return o.CreatedAt.Add(23*time.Hour + time.Minute) }
	if r := s.Execute(context.Background(), o, uuid.NewString()); r.Transport != domain.TransportNotSent || r.Category != "idempotency_window_expired" {
		t.Fatal("no request may be sent once the idempotency key may have been pruned", r)
	}
	if created, _ := fake.Counts(); created != 0 {
		t.Fatal("guarded requests reached the provider", created)
	}
	s.Now = nil
	s.BaseURL = "http://127.0.0.1:1"
	if r := s.Execute(context.Background(), o, uuid.NewString()); r.Transport != domain.TransportNotSent || r.Category != "connect" {
		t.Fatal("refused connection must be provably not sent", r)
	}
	if !Accepts(s, domain.RefundCreate) || Accepts(s, domain.TicketCreate) || !Accepts(&GitHub{}, domain.TicketCreate) || Accepts(&GitHub{}, domain.RefundCreate) {
		t.Fatal("operation type routing")
	}
}

// TestStripeLive refunds one unit of a succeeded test-mode payment intent the
// operator names explicitly. It refuses live keys and is skipped by default.
func TestStripeLive(t *testing.T) {
	key, intent := os.Getenv("AR_STRIPE_LIVE_KEY"), os.Getenv("AR_STRIPE_LIVE_PAYMENT_INTENT")
	if key == "" || intent == "" {
		t.Skip("set AR_STRIPE_LIVE_KEY (test mode) and AR_STRIPE_LIVE_PAYMENT_INTENT to run against the Stripe sandbox")
	}
	if !strings.HasPrefix(key, "sk_test_") && !strings.HasPrefix(key, "rk_test_") {
		t.Fatal("only test-mode keys are allowed")
	}
	s := &Stripe{BaseURL: "https://api.stripe.com", Key: key, Client: &http.Client{Timeout: 20 * time.Second}}
	o := domain.Operation{ID: uuid.NewString(), CreatedAt: time.Now().UTC(), Input: domain.Input{Type: domain.RefundCreate, Payload: domain.Payload{PaymentIntent: intent, Amount: 1, Reason: "requested_by_customer"}}}
	for i := 0; i < 2; i++ { // the second call must replay, not refund again
		if r := s.Execute(context.Background(), o, uuid.NewString()); r.HTTPStatus != 200 {
			t.Fatal(r)
		}
	}
	for i := 0; i < 10; i++ {
		if e := s.Verify(context.Background(), o, nil); e.Complete && len(e.Entities) == 1 && e.Entities[0].Fingerprint == domain.Digest(o.Input.Payload) {
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("live refund not observed exactly once within 10s")
}
