package provider

import (
	"agentreconcile/internal/domain"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Stripe creates refunds. Stripe deduplicates POST requests that carry the same
// Idempotency-Key for at least 24 hours, so the connector declares native
// idempotency and an ambiguous create may be retried with the same key. Refund
// listings are not documented as read-your-writes, so absence is never proof.
type Stripe struct {
	BaseURL, Key string
	Client       *http.Client
	MaxPages     int
	// Now is replaced in tests.
	Now func() time.Time
}

const (
	stripeMetadataKey = "agentreconcile_operation"
	// Stripe may prune idempotency keys after 24 hours. No request is sent for an
	// operation older than this, because a late retry could refund twice.
	stripeIdempotencyWindow = 23 * time.Hour
)

func (s *Stripe) Capabilities() domain.Capabilities {
	return domain.Capabilities{NativeIdempotency: true, Lookup: true, ReliableAbsence: false, Eventual: true}
}
func (s *Stripe) OperationTypes() []string { return []string{domain.RefundCreate} }
func (s *Stripe) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}
func (s *Stripe) request(ctx context.Context, method, path string, form url.Values, idempotencyKey string) (*http.Response, error) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, e := http.NewRequestWithContext(ctx, method, s.BaseURL+path, body)
	if e != nil {
		return nil, e
	}
	req.GetBody = nil // prevent transparent net/http POST replay after a lost response
	req.Header.Set("Authorization", "Bearer "+s.Key)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	return s.Client.Do(req)
}
func stripeCategory(status int) string {
	switch {
	case status >= 200 && status < 300:
		return ""
	case status == 429:
		return "rate_limit"
	case status == 401 || status == 403:
		return "authentication"
	case status == 409: // another request with the same idempotency key is still in flight
		return "transient"
	case status == 400 || status == 402 || status == 404:
		return "invalid_request"
	case status >= 500:
		return "transient"
	}
	return "unexpected_status"
}
func (s *Stripe) Execute(ctx context.Context, o domain.Operation, attemptID string) domain.Execution {
	p := o.Input.Payload
	if o.Input.Type != domain.RefundCreate {
		return domain.Execution{Transport: domain.TransportNotSent, Category: "unsupported_operation"}
	}
	if s.now().Sub(o.CreatedAt) > stripeIdempotencyWindow {
		return domain.Execution{Transport: domain.TransportNotSent, Category: "idempotency_window_expired"}
	}
	result := domain.Execution{Transport: domain.TransportAmbiguous, Category: "transport"}
	connected := WatchConnection(&ctx)
	form := url.Values{"payment_intent": {p.PaymentIntent}, "amount": {strconv.FormatInt(p.Amount, 10)}, "metadata[" + stripeMetadataKey + "]": {o.ID}}
	if p.Reason != "" {
		form.Set("reason", p.Reason)
	}
	response, e := s.request(ctx, "POST", "/v1/refunds", form, "agentreconcile-"+o.ID)
	if e != nil {
		if !connected.Load() {
			result.Transport, result.Category = domain.TransportNotSent, "connect"
		}
		return result
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<20))
	result.Transport = domain.TransportResponse
	result.HTTPStatus = response.StatusCode
	result.Category = stripeCategory(response.StatusCode)
	result.RetryAfter = retryAfter(response.Header.Get("Retry-After"))
	if id := response.Header.Get("Request-Id"); len(id) <= 128 {
		result.ProviderRequestID = id
	}
	return result
}

type stripeRefund struct {
	ID            string            `json:"id"`
	Amount        int64             `json:"amount"`
	PaymentIntent *string           `json:"payment_intent"`
	Reason        *string           `json:"reason"`
	Status        string            `json:"status"`
	Metadata      map[string]string `json:"metadata"`
}

// Verify lists the refunds of the payment intent and matches the operation ID
// stored in refund metadata. A truncated listing is never Complete. A matching
// refund that failed or was cancelled is reported as contradictory evidence, so
// a human decides; it is neither completed nor safe to repeat.
func (s *Stripe) Verify(ctx context.Context, o domain.Operation, attempts []domain.Attempt) domain.Evidence {
	const source = "stripe_refunds_list"
	failed := func(category string, wait time.Duration) domain.Evidence {
		return domain.Evidence{Source: source, Category: category, ObservedAt: time.Now().UTC(), RetryAfter: wait}
	}
	if o.Input.Type != domain.RefundCreate {
		return failed("unsupported_operation", 0)
	}
	evidence := domain.Evidence{Source: source, ObservedAt: time.Now().UTC(), Entities: []domain.Entity{}}
	pages := s.MaxPages
	if pages <= 0 {
		pages = 10
	}
	query := url.Values{"payment_intent": {o.Input.Payload.PaymentIntent}, "limit": {"100"}}
	for page := 1; page <= pages; page++ {
		response, e := s.request(ctx, "GET", "/v1/refunds?"+query.Encode(), nil, "")
		if e != nil {
			return failed("verification_transport", 0)
		}
		var list struct {
			Data    []stripeRefund `json:"data"`
			HasMore bool           `json:"has_more"`
		}
		e = json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&list)
		status := response.StatusCode
		wait := retryAfter(response.Header.Get("Retry-After"))
		response.Body.Close()
		if status != 200 {
			return failed("verification_"+stripeCategory(status), wait)
		}
		if e != nil {
			return failed("invalid_evidence", 0)
		}
		for _, refund := range list.Data {
			if refund.Metadata[stripeMetadataKey] != o.ID {
				continue
			}
			if refund.Status == "failed" || refund.Status == "canceled" {
				evidence.Contradictory = true
			}
			observed := domain.Payload{Amount: refund.Amount}
			if refund.PaymentIntent != nil {
				observed.PaymentIntent = *refund.PaymentIntent
			}
			if refund.Reason != nil {
				observed.Reason = *refund.Reason
			}
			evidence.Entities = append(evidence.Entities, domain.Entity{ID: refund.ID, Fingerprint: domain.Digest(observed)})
		}
		if !list.HasMore {
			evidence.Complete = true
			return evidence
		}
		if len(list.Data) == 0 || list.Data[len(list.Data)-1].ID == "" {
			return failed("invalid_evidence", 0)
		}
		query.Set("starting_after", list.Data[len(list.Data)-1].ID)
	}
	return evidence
}
