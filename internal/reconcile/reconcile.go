// Package reconcile is Rori's client for an AgentReconcile service. Rori hands
// it every external write that has an adapter there (tickets, refunds), and
// treats the write as done only when AgentReconcile reports it verified from
// provider evidence. Registering the same key again is always safe: it can
// never cause a second dispatch.
package reconcile

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Operation types AgentReconcile executes.
const (
	TicketCreate = "ticket.create"
	RefundCreate = "refund.create"
)

// Payload mirrors the AgentReconcile request payload.
type Payload struct {
	CustomerReference string `json:"customer_reference,omitempty"`
	Title             string `json:"title,omitempty"`
	Body              string `json:"body,omitempty"`
	PaymentIntent     string `json:"payment_intent,omitempty"`
	Amount            int64  `json:"amount,omitempty"`
	Reason            string `json:"reason,omitempty"`
}

// Request is one logical operation. Key must be stable across retries.
type Request struct {
	WorkflowID     string  `json:"workflow_id"`
	IdempotencyKey string  `json:"idempotency_key"`
	Provider       string  `json:"provider"`
	OperationType  string  `json:"operation_type"`
	Payload        Payload `json:"payload"`
	CorrelationID  string  `json:"correlation_id,omitempty"`
}

// Operation is the server's view of a registered operation.
type Operation struct {
	ID       string `json:"id"`
	State    string `json:"state"`
	Attempts int    `json:"attempts"`
	Version  int64  `json:"version"`
}

// Observation is one piece of verification evidence.
type Observation struct {
	Evidence struct {
		Entities []struct {
			ID string `json:"id"`
		} `json:"entities"`
		Source string `json:"source"`
	} `json:"evidence"`
	Digest       string    `json:"evidence_digest"`
	Verification string    `json:"verification_result"`
	CollectedAt  time.Time `json:"collected_at"`
}

// Outcome classifies an operation state for Rori's journal: "verified",
// "not_applied", "unknown" (a human must look at it in AgentReconcile), or ""
// while the operation is still in progress.
func Outcome(state string) string {
	switch state {
	case "COMPLETED":
		return "verified"
	case "CONFIRMED_NOT_APPLIED", "CANCELLED":
		return "not_applied"
	case "MANUAL_REVIEW", "DUPLICATE_DETECTED":
		return "unknown"
	}
	return ""
}

// Key derives an AgentReconcile idempotency key from Rori's organization and
// operation key, so two organizations can never share an operation.
func Key(organizationID, operationKey string) string {
	digest := sha256.Sum256([]byte(organizationID + "\n" + operationKey))
	return "rori-" + hex.EncodeToString(digest[:24])
}

// Error is a non-2xx API answer.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("AgentReconcile answered HTTP %d: %s", e.Status, e.Message)
}

// Refused reports whether err is a definite refusal of the request (a 4xx
// other than a timeout or rate limit), which registering again cannot fix.
func Refused(err error) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && apiErr.Status >= 400 && apiErr.Status < 500 && apiErr.Status != http.StatusRequestTimeout && apiErr.Status != http.StatusTooManyRequests
}

// Client calls one AgentReconcile tenant with a write-scoped credential.
type Client struct {
	BaseURL, Token string
	// TicketProvider is the AgentReconcile provider that creates tickets.
	TicketProvider string
	HTTP           *http.Client
}

// New validates the service address. Plain http is accepted only for a
// loopback or single-label (same private network) host.
func New(base, token, ticketProvider string) (*Client, error) {
	parsed, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return nil, errors.New("the AgentReconcile URL must be an http(s) URL without credentials or a query")
	}
	host := parsed.Hostname()
	if parsed.Scheme == "http" && host != "localhost" && host != "127.0.0.1" && host != "::1" && strings.Contains(host, ".") {
		return nil, errors.New("the AgentReconcile URL must use https outside the local network")
	}
	if len(token) < 16 {
		return nil, errors.New("the AgentReconcile token is missing or too short")
	}
	if ticketProvider == "" {
		ticketProvider = "github"
	}
	return &Client{BaseURL: parsed.String(), Token: token, TicketProvider: ticketProvider,
		HTTP: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (c *Client) do(ctx context.Context, method, path string, input, output any) error {
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+c.Token)
	request.Header.Set("Content-Type", "application/json")
	response, err := c.HTTP.Do(request)
	if err != nil {
		return errors.New("AgentReconcile could not be reached")
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 {
		var failure struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&failure)
		return &Error{Status: response.StatusCode, Message: failure.Error}
	}
	return json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(output)
}

// Register records the operation, or returns the existing one for the key.
func (c *Client) Register(ctx context.Context, in Request) (Operation, error) {
	var operation Operation
	return operation, c.do(ctx, http.MethodPost, "/v1/operations", in, &operation)
}

// Get returns the operation's current state.
func (c *Client) Get(ctx context.Context, id string) (Operation, error) {
	var operation Operation
	return operation, c.do(ctx, http.MethodGet, "/v1/operations/"+url.PathEscape(id), nil, &operation)
}

// Observations returns the verification evidence collected so far.
func (c *Client) Observations(ctx context.Context, id string) ([]Observation, error) {
	var observations []Observation
	return observations, c.do(ctx, http.MethodGet, "/v1/operations/"+url.PathEscape(id)+"/observations", nil, &observations)
}
