package provider

import (
	"agentreconcile/internal/domain"
	"bytes"
	"context"
	"encoding/json"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// WatchConnection reports whether the request ever obtained a connection. If it
// did not, no request bytes left the process and the attempt is provably not sent.
// Callers must also disable transparent replay (Request.GetBody = nil).
func WatchConnection(ctx *context.Context) *atomic.Bool {
	connected := &atomic.Bool{}
	*ctx = httptrace.WithClientTrace(*ctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { connected.Store(true) }})
	return connected
}

type Ticket struct {
	BaseURL, Token, Mode string
	Client               *http.Client
}

func (t *Ticket) Capabilities() domain.Capabilities {
	return domain.Capabilities{NativeIdempotency: t.Mode == "native", Lookup: t.Mode != "opaque", ReliableAbsence: t.Mode != "opaque", Eventual: true}
}
func (t *Ticket) request(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var b []byte
	if body != nil {
		b, _ = json.Marshal(body)
	}
	req, e := http.NewRequestWithContext(ctx, method, t.BaseURL+"/"+t.Mode+path, bytes.NewReader(b))
	if e != nil {
		return nil, e
	}
	req.GetBody = nil // prevent transparent net/http POST replay after a lost response
	req.Header.Set("Authorization", "Bearer "+t.Token)
	req.Header.Set("Content-Type", "application/json")
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))
	return t.Client.Do(req)
}
func retryAfter(h string) time.Duration {
	if n, e := strconv.Atoi(h); e == nil && n >= 0 && n <= 120 {
		return time.Duration(n) * time.Second
	}
	if at, e := http.ParseTime(h); e == nil {
		d := time.Until(at)
		if d > 0 && d <= 120*time.Second {
			return d
		}
	}
	return 0
}
func (t *Ticket) Execute(ctx context.Context, o domain.Operation, attemptID string) domain.Execution {
	result := domain.Execution{Transport: domain.TransportAmbiguous, Category: "transport"}
	connected := WatchConnection(&ctx)
	response, e := t.request(ctx, "POST", "/tickets", CreateTicket{Reference: o.ID, AttemptID: attemptID, Correlation: o.Input.CorrelationID, Payload: o.Input.Payload})
	if e != nil {
		if !connected.Load() {
			result.Transport, result.Category = domain.TransportNotSent, "connect"
		}
		return result
	}
	defer response.Body.Close()
	result.Transport = domain.TransportResponse
	result.HTTPStatus = response.StatusCode
	result.RetryAfter = retryAfter(response.Header.Get("Retry-After"))
	result.ProviderRequestID = response.Header.Get("X-Request-ID")
	if len(result.ProviderRequestID) > 128 {
		result.ProviderRequestID = ""
	}
	switch {
	case response.StatusCode == 401 || response.StatusCode == 403:
		result.Category = "authentication"
	case response.StatusCode == 400 || response.StatusCode == 422:
		result.Category = "invalid_request"
	case response.StatusCode == 429:
		result.Category = "rate_limit"
	case response.StatusCode >= 500:
		result.Category = "transient"
	case response.StatusCode >= 200 && response.StatusCode < 300:
		result.Category = ""
	default:
		result.Category = "unexpected_status"
	}
	return result
}
func (t *Ticket) Verify(ctx context.Context, o domain.Operation, attempts []domain.Attempt) domain.Evidence {
	evidence := domain.Evidence{Source: "ticket_lookup", ObservedAt: time.Now().UTC()}
	if !t.Capabilities().Lookup {
		evidence.Source = "capability_declaration"
		evidence.Category = "unsupported_lookup"
		return evidence
	}
	ids := []string{}
	for _, a := range attempts {
		ids = append(ids, a.ID)
	}
	response, e := t.request(ctx, "GET", "/verify?"+url.Values{"reference": {o.ID}, "attempts": {strings.Join(ids, ",")}, "correlation": {o.Input.CorrelationID}}.Encode(), nil)
	if e != nil {
		evidence.Category = "verification_transport"
		return evidence
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		evidence.Category = "verification_http"
		evidence.RetryAfter = retryAfter(response.Header.Get("Retry-After"))
		return evidence
	}
	decoder := json.NewDecoder(io.LimitReader(response.Body, 256<<10))
	decoder.DisallowUnknownFields()
	if e = decoder.Decode(&evidence); e != nil {
		return domain.Evidence{Source: "ticket_lookup", Category: "invalid_evidence", ObservedAt: time.Now().UTC()}
	}
	return evidence
}
