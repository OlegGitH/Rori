// Package client is the reference Go client for the AgentReconcile HTTP API.
// It has no LLM or provider dependency and never retries a request on its own:
// registering the same idempotency key again is the safe way to retry.
package client

import (
	"bytes"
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

type Client struct {
	BaseURL, Token string
	HTTP           *http.Client
}

func New(base, token string) *Client {
	return &Client{strings.TrimRight(base, "/"), token, &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Error is a non-2xx API response. Status 409 means an idempotency conflict or
// a stale version; 404 also covers resources owned by another tenant.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("API returned HTTP %d: %s", e.Status, e.Message) }

// StatusOf returns the HTTP status of an API error, or 0 for transport errors.
func StatusOf(e error) int {
	var apiErr *Error
	if errors.As(e, &apiErr) {
		return apiErr.Status
	}
	return 0
}

type Payload struct {
	CustomerReference string `json:"customer_reference"`
	Title             string `json:"title"`
	Body              string `json:"body"`
	// Refund fields, used with operation type refund.create.
	PaymentIntent string `json:"payment_intent,omitempty"`
	Amount        int64  `json:"amount,omitempty"`
	Reason        string `json:"reason,omitempty"`
}
type Policy struct {
	MaxAttempts int `json:"max_attempts,omitempty"`
	MaxChecks   int `json:"max_checks,omitempty"`
}
type OperationRequest struct {
	TenantID       string  `json:"tenant_id,omitempty"`
	WorkflowID     string  `json:"workflow_id"`
	IdempotencyKey string  `json:"idempotency_key"`
	Provider       string  `json:"provider"`
	OperationType  string  `json:"operation_type"`
	Payload        Payload `json:"payload"`
	CorrelationID  string  `json:"correlation_id,omitempty"`
	Deadline       string  `json:"deadline,omitempty"`
	Policy         Policy  `json:"verification_policy"`
}
type Operation struct {
	ID                 string           `json:"id"`
	TenantID           string           `json:"tenant_id"`
	Request            OperationRequest `json:"request"`
	RequestFingerprint string           `json:"request_fingerprint"`
	State              string           `json:"state"`
	Attempts           int              `json:"attempts"`
	VerificationCalls  int              `json:"verification_calls"`
	Version            int64            `json:"version"`
	Deadline           time.Time        `json:"deadline"`
	CreatedAt          time.Time        `json:"created_at"`
	UpdatedAt          time.Time        `json:"updated_at"`
	CancelRequested    bool             `json:"cancel_requested"`
	RecheckOnly        bool             `json:"recheck_only"`
}
type Attempt struct {
	ID                string     `json:"id"`
	Number            int        `json:"number"`
	State             string     `json:"state"`
	StartedAt         time.Time  `json:"started_at"`
	CompletedAt       *time.Time `json:"completed_at,omitempty"`
	ProviderRequestID string     `json:"provider_request_id"`
	Transport         string     `json:"transport"`
	HTTPStatus        int        `json:"http_status"`
	FailureCategory   string     `json:"failure_category"`
}
type Entity struct {
	ID          string `json:"id"`
	Fingerprint string `json:"fingerprint"`
}
type Evidence struct {
	Entities        []Entity  `json:"entities"`
	Complete        bool      `json:"complete"`
	FinalNotApplied bool      `json:"final_not_applied"`
	Contradictory   bool      `json:"contradictory"`
	ObservedAt      time.Time `json:"observed_at"`
	Source          string    `json:"source"`
	Category        string    `json:"category,omitempty"`
}
type Observation struct {
	ID           string    `json:"id"`
	Evidence     Evidence  `json:"evidence"`
	CollectedAt  time.Time `json:"collected_at"`
	Digest       string    `json:"evidence_digest"`
	Verification string    `json:"verification_result"`
	Confidence   string    `json:"confidence_category"`
}
type Decision struct {
	ID        string    `json:"id"`
	Action    string    `json:"action"`
	State     string    `json:"state"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}
type Event struct {
	Sequence  int64           `json:"sequence"`
	Type      string          `json:"type"`
	Actor     string          `json:"actor"`
	CreatedAt time.Time       `json:"created_at"`
	Data      json.RawMessage `json:"data"`
}
type Approval struct {
	Action           string `json:"action"`
	ExpectedVersion  int64  `json:"expected_version"`
	Reason           string `json:"reason,omitempty"`
	ProviderEntityID string `json:"provider_entity_id,omitempty"`
}

// Settled reports whether polling can stop: the outcome is final or needs a human.
func Settled(state string) bool {
	switch state {
	case "COMPLETED", "CONFIRMED_NOT_APPLIED", "DUPLICATE_DETECTED", "CANCELLED", "MANUAL_REVIEW":
		return true
	}
	return false
}

func (c *Client) Do(ctx context.Context, method, path string, input, output any) error {
	var b []byte
	var e error
	if input != nil {
		b, e = json.Marshal(input)
		if e != nil {
			return e
		}
	}
	r, e := http.NewRequestWithContext(ctx, method, c.BaseURL+path, bytes.NewReader(b))
	if e != nil {
		return e
	}
	r.GetBody = nil
	r.Header.Set("Authorization", "Bearer "+c.Token)
	r.Header.Set("Content-Type", "application/json")
	response, e := c.HTTP.Do(r)
	if e != nil {
		return fmt.Errorf("API transport failed")
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 {
		var body struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&body)
		return &Error{Status: response.StatusCode, Message: body.Error}
	}
	if output == nil {
		_, e = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<20))
		return e
	}
	return json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(output)
}

// Register records a logical operation. Repeating the call with the same key and
// request returns the same operation; a different request is a 409 conflict.
func (c *Client) Register(ctx context.Context, in OperationRequest) (Operation, error) {
	var o Operation
	return o, c.Do(ctx, "POST", "/v1/operations", in, &o)
}
func (c *Client) Get(ctx context.Context, id string) (Operation, error) {
	var o Operation
	return o, c.Do(ctx, "GET", "/v1/operations/"+url.PathEscape(id), nil, &o)
}

// List returns the newest operations, optionally filtered by state.
func (c *Client) List(ctx context.Context, state string) ([]Operation, error) {
	var out []Operation
	path := "/v1/operations"
	if state != "" {
		path += "?" + url.Values{"state": {state}}.Encode()
	}
	return out, c.Do(ctx, "GET", path, nil, &out)
}
func (c *Client) Attempts(ctx context.Context, id string) ([]Attempt, error) {
	var out []Attempt
	return out, c.Do(ctx, "GET", "/v1/operations/"+url.PathEscape(id)+"/attempts", nil, &out)
}
func (c *Client) Observations(ctx context.Context, id string) ([]Observation, error) {
	var out []Observation
	return out, c.Do(ctx, "GET", "/v1/operations/"+url.PathEscape(id)+"/observations", nil, &out)
}
func (c *Client) Decisions(ctx context.Context, id string) ([]Decision, error) {
	var out []Decision
	return out, c.Do(ctx, "GET", "/v1/operations/"+url.PathEscape(id)+"/decisions", nil, &out)
}
func (c *Client) Events(ctx context.Context, id string) ([]Event, error) {
	var out []Event
	return out, c.Do(ctx, "GET", "/v1/operations/"+url.PathEscape(id)+"/events", nil, &out)
}

// Reconcile asks for an immediate read-only verification. It never dispatches.
func (c *Client) Reconcile(ctx context.Context, id string) (Operation, error) {
	var o Operation
	return o, c.Do(ctx, "POST", "/v1/operations/"+url.PathEscape(id)+"/reconcile", struct{}{}, &o)
}

// Cancel stops future dispatch. If an attempt already started, the operation is
// verified first because the remote effect may exist.
func (c *Client) Cancel(ctx context.Context, id string) (Operation, error) {
	var o Operation
	return o, c.Do(ctx, "POST", "/v1/operations/"+url.PathEscape(id)+"/cancel", struct{}{}, &o)
}

// Approve applies an operator decision to an operation in MANUAL_REVIEW. It
// requires a credential with the approve scope.
func (c *Client) Approve(ctx context.Context, id string, a Approval) (Operation, error) {
	var o Operation
	return o, c.Do(ctx, "POST", "/v1/operations/"+url.PathEscape(id)+"/approve", a, &o)
}

// Wait polls until the operation is settled or ctx ends. On ctx expiry it
// returns the last observed operation with ctx.Err(); the operation continues
// server-side.
func (c *Client) Wait(ctx context.Context, id string, interval time.Duration) (Operation, error) {
	if interval <= 0 {
		interval = 250 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var last Operation
	for {
		o, e := c.Get(ctx, id)
		if e == nil {
			last = o
			if Settled(o.State) {
				return o, nil
			}
		}
		if e != nil && StatusOf(e) != 0 && StatusOf(e) < 500 {
			return last, e
		}
		select {
		case <-ctx.Done():
			return last, ctx.Err()
		case <-ticker.C:
		}
	}
}
