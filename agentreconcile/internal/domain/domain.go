// Package domain defines evidence-based outcomes, not exactly-once claims.
package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
)

type State string

const (
	Registered     State = "REGISTERED"
	Ready          State = "READY"
	Dispatching    State = "DISPATCHING"
	Verifying      State = "VERIFYING"
	Unknown        State = "UNKNOWN"
	RetryScheduled State = "RETRY_SCHEDULED"
	Completed      State = "COMPLETED"
	NotApplied     State = "CONFIRMED_NOT_APPLIED"
	Duplicate      State = "DUPLICATE_DETECTED"
	Manual         State = "MANUAL_REVIEW"
	Cancelled      State = "CANCELLED"
)

var ErrConflict = errors.New("idempotency conflict")
var ErrNotFound = errors.New("not found")
var ErrStale = errors.New("stale version or lease")
var ErrInvalid = errors.New("invalid request")
var transitions = map[State][]State{
	Registered: {Ready}, Ready: {Dispatching, Verifying, Manual, Cancelled}, RetryScheduled: {Dispatching, Verifying, Manual, Cancelled}, Dispatching: {Verifying, Manual}, Verifying: {Completed, NotApplied, Duplicate, Unknown, RetryScheduled, Manual, Cancelled}, Unknown: {Verifying, Manual, Cancelled},
	// MANUAL_REVIEW leaves only through a version-bound operator decision or cancellation.
	Manual: {Verifying, RetryScheduled, Completed, NotApplied, Cancelled},
}

// Transport values recorded on execution attempts. NotSent is only used when no
// connection to the provider was ever established, so no request bytes left.
const (
	TransportResponse  = "response"
	TransportAmbiguous = "ambiguous"
	TransportNotSent   = "not_sent"
)

// States lists every state in a stable order for documentation and validation.
var States = []State{Registered, Ready, Dispatching, Verifying, Unknown, RetryScheduled, Completed, NotApplied, Duplicate, Manual, Cancelled}

func ValidState(s State) bool {
	for _, known := range States {
		if s == known {
			return true
		}
	}
	return false
}
func Next(s State) []State { return append([]State(nil), transitions[s]...) }
func Terminal(s State) bool {
	return s == Completed || s == NotApplied || s == Duplicate || s == Cancelled
}

// Settled reports whether a caller can stop polling: the outcome is final or
// requires a human.
func Settled(s State) bool { return Terminal(s) || s == Manual }
func CanTransition(from, to State) bool {
	for _, s := range transitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

// Payload carries the fields of every supported operation type. The refund
// fields are omitted from JSON when empty, so ticket fingerprints are unchanged.
type Payload struct {
	Customer      string `json:"customer_reference"`
	Title         string `json:"title"`
	Body          string `json:"body"`
	PaymentIntent string `json:"payment_intent,omitempty"`
	Amount        int64  `json:"amount,omitempty"`
	Reason        string `json:"reason,omitempty"`
}

// Operation types. Each provider adapter declares which of them it accepts.
const (
	TicketCreate = "ticket.create"
	RefundCreate = "refund.create"
)

type Policy struct {
	MaxAttempts int `json:"max_attempts"`
	MaxChecks   int `json:"max_checks"`
}
type Input struct {
	TenantID      string  `json:"tenant_id,omitempty"`
	WorkflowID    string  `json:"workflow_id"`
	Key           string  `json:"idempotency_key"`
	Provider      string  `json:"provider"`
	Type          string  `json:"operation_type"`
	Payload       Payload `json:"payload"`
	CorrelationID string  `json:"correlation_id"`
	Deadline      string  `json:"deadline,omitempty"`
	Policy        Policy  `json:"verification_policy"`
}

var safeID = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)
var paymentIntentID = regexp.MustCompile(`^pi_[A-Za-z0-9]{1,120}$`)

// validPayload checks the payload against its operation type. A field that
// belongs to another type is rejected, never ignored.
func validPayload(kind string, p Payload) bool {
	switch kind {
	case TicketCreate:
		return p.PaymentIntent == "" && p.Amount == 0 && p.Reason == "" && strings.TrimSpace(p.Title) != "" && len(p.Title) <= 512 && len(p.Body) <= 16000 && strings.TrimSpace(p.Customer) != "" && len(p.Customer) <= 128
	case RefundCreate:
		reason := p.Reason == "" || p.Reason == "duplicate" || p.Reason == "fraudulent" || p.Reason == "requested_by_customer"
		return p.Customer == "" && p.Title == "" && p.Body == "" && paymentIntentID.MatchString(p.PaymentIntent) && p.Amount > 0 && p.Amount <= 99999999 && reason
	}
	return false
}

func Normalize(in Input) (Input, error) {
	if !safeID.MatchString(in.WorkflowID) || !safeID.MatchString(in.Key) || !safeID.MatchString(in.Provider) || (in.CorrelationID != "" && !safeID.MatchString(in.CorrelationID)) {
		return in, ErrInvalid
	}
	if !validPayload(in.Type, in.Payload) {
		return in, ErrInvalid
	}
	if in.Policy.MaxAttempts == 0 {
		in.Policy.MaxAttempts = 3
	}
	if in.Policy.MaxChecks == 0 {
		in.Policy.MaxChecks = 6
	}
	if in.Policy.MaxAttempts < 1 || in.Policy.MaxAttempts > 3 || in.Policy.MaxChecks < 1 || in.Policy.MaxChecks > 20 {
		return in, ErrInvalid
	}
	if in.Deadline != "" {
		t, e := time.Parse(time.RFC3339, in.Deadline)
		if e != nil {
			return in, ErrInvalid
		}
		in.Deadline = t.UTC().Format(time.RFC3339)
	}
	return in, nil
}
func Digest(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

type Operation struct {
	TraceContext    map[string]string `json:"trace_context,omitempty"`
	ID              string            `json:"id"`
	TenantID        string            `json:"tenant_id"`
	Input           Input             `json:"request"`
	Fingerprint     string            `json:"request_fingerprint"`
	State           State             `json:"state"`
	Attempts        int               `json:"attempts"`
	Checks          int               `json:"verification_calls"`
	Version         int64             `json:"version"`
	Deadline        time.Time         `json:"deadline"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
	CancelRequested bool              `json:"cancel_requested"`
	RecheckOnly     bool              `json:"recheck_only"`
	Allowance       int               `json:"additional_read_checks"`
}
type Attempt struct {
	ID                string     `json:"id"`
	OperationID       string     `json:"operation_id"`
	Number            int        `json:"number"`
	State             string     `json:"state"`
	Fence             int64      `json:"fence"`
	StartedAt         time.Time  `json:"started_at"`
	CompletedAt       *time.Time `json:"completed_at,omitempty"`
	ProviderRequestID string     `json:"provider_request_id"`
	Transport         string     `json:"transport"`
	HTTPStatus        int        `json:"http_status"`
	Category          string     `json:"failure_category"`
}
type Capabilities struct {
	NativeIdempotency bool `json:"native_idempotency"`
	Lookup            bool `json:"lookup_by_reference"`
	ReliableAbsence   bool `json:"final_not_applied_proof"`
	Eventual          bool `json:"eventual_consistency"`
	Compensates       bool `json:"compensation"`
}
type Execution struct {
	ProviderRequestID string        `json:"provider_request_id"`
	Transport         string        `json:"transport"`
	HTTPStatus        int           `json:"http_status"`
	Category          string        `json:"failure_category"`
	RetryAfter        time.Duration `json:"-"`
}
type Entity struct {
	ID          string `json:"id"`
	Fingerprint string `json:"fingerprint"`
}
type Evidence struct {
	Entities        []Entity      `json:"entities"`
	Complete        bool          `json:"complete"`
	FinalNotApplied bool          `json:"final_not_applied"`
	Contradictory   bool          `json:"contradictory"`
	ObservedAt      time.Time     `json:"observed_at"`
	Source          string        `json:"source"`
	Category        string        `json:"category,omitempty"`
	RetryAfter      time.Duration `json:"-"`
}
type Observation struct {
	ID           string    `json:"id"`
	OperationID  string    `json:"operation_id"`
	Evidence     Evidence  `json:"evidence"`
	CollectedAt  time.Time `json:"collected_at"`
	Digest       string    `json:"evidence_digest"`
	Verification string    `json:"verification_result"`
	Confidence   string    `json:"confidence_category"`
}
type Decision struct {
	ID          string    `json:"id"`
	OperationID string    `json:"operation_id"`
	Action      string    `json:"action"`
	State       State     `json:"state"`
	Reason      string    `json:"reason"`
	At          time.Time `json:"created_at"`
	// Confidence is the documented evidence category stored on the observation.
	Confidence string `json:"-"`
}

// Confidence categories. They name the kind of evidence, not a probability.
const (
	ConfidenceInsufficient     = "insufficient"
	ConfidenceProviderVerified = "provider_verified"
	ConfidenceMultiple         = "multiple_observed"
	ConfidenceNotSent          = "transport_not_sent"
	ConfidenceOperator         = "operator_attested"
)

type Audit struct {
	Sequence    int64           `json:"sequence"`
	OperationID string          `json:"operation_id"`
	Type        string          `json:"type"`
	Actor       string          `json:"actor"`
	At          time.Time       `json:"created_at"`
	Data        json.RawMessage `json:"data"`
}
type Claim struct {
	Operation Operation
	Fence     int64
	Owner     string
	Phase     string
	AttemptID string
}

// Approval is an explicit operator decision on an operation in MANUAL_REVIEW.
// recheck grants one read-only verification; retry authorizes one more dispatch;
// attest_* records an out-of-band operator finding as evidence.
type Approval struct {
	Action           string `json:"action"`
	ExpectedVersion  int64  `json:"expected_version"`
	Reason           string `json:"reason,omitempty"`
	ProviderEntityID string `json:"provider_entity_id,omitempty"`
}

func ValidateApproval(a Approval) error {
	if a.ExpectedVersion < 1 || len(a.Reason) > 500 || strings.ContainsAny(a.Reason, "\x00\r") {
		return ErrInvalid
	}
	switch a.Action {
	case "recheck":
		return nil
	case "retry", "attest_not_applied":
		if strings.TrimSpace(a.Reason) == "" {
			return ErrInvalid
		}
		return nil
	case "attest_completed":
		if strings.TrimSpace(a.Reason) == "" || !safeID.MatchString(a.ProviderEntityID) {
			return ErrInvalid
		}
		return nil
	}
	return ErrInvalid
}

func notSent(attempts []Attempt) bool {
	for _, a := range attempts {
		if a.Transport != TransportNotSent {
			return false
		}
	}
	return len(attempts) > 0
}

// Decide is pure. Absence in an eventually-consistent index is never final proof.
func Decide(op Operation, attempts []Attempt, c Capabilities, e Evidence, now time.Time) Decision {
	d := Decision{OperationID: op.ID, At: now, State: Unknown, Action: "recheck_later", Reason: "insufficient provider evidence", Confidence: ConfidenceInsufficient}
	fresh := !e.ObservedAt.IsZero() && !e.ObservedAt.Before(now.Add(-30*time.Second)) && !e.ObservedAt.After(now.Add(5*time.Second))
	if fresh && e.Contradictory {
		d.State = Manual
		d.Action = "manual_review"
		d.Reason = "contradictory provider evidence"
		return d
	}
	if fresh && len(e.Entities) > 1 {
		d.State = Duplicate
		d.Action = "duplicate_detected"
		d.Reason = "multiple provider entities match operation reference"
		d.Confidence = ConfidenceMultiple
		return d
	}
	if fresh && len(e.Entities) == 1 {
		if e.Entities[0].Fingerprint != Digest(op.Input.Payload) {
			d.State = Manual
			d.Action = "manual_review"
			d.Reason = "provider entity does not match intended payload"
			return d
		}
		if e.Complete {
			d.State = Completed
			d.Action = "confirm_completed"
			d.Reason = "independent fresh provider entity matches the intended payload"
			d.Confidence = ConfidenceProviderVerified
			return d
		}
	}
	// A request that never obtained a connection cannot have reached the provider,
	// whatever the provider's capabilities. This is our own evidence, not the provider's.
	if notSent(attempts) && len(e.Entities) == 0 && !e.Contradictory {
		d.Reason = "no earlier attempt established a provider connection"
		d.Confidence = ConfidenceNotSent
		switch {
		case op.CancelRequested:
			d.State = Cancelled
			d.Action = "cancel_confirmed"
		case !op.RecheckOnly && op.Attempts < op.Input.Policy.MaxAttempts && now.Before(op.Deadline):
			d.State = RetryScheduled
			d.Action = "retry_safely"
		default:
			d.State = NotApplied
			d.Action = "confirm_not_applied"
		}
		return d
	}
	proof := fresh && e.Complete && e.FinalNotApplied && c.ReliableAbsence && len(e.Entities) == 0
	if proof && !op.CancelRequested && !op.RecheckOnly && op.Attempts < op.Input.Policy.MaxAttempts && now.Before(op.Deadline) {
		d.State = RetryScheduled
		d.Action = "retry_safely"
		d.Reason = "provider proves all earlier requests settled without effect"
		d.Confidence = ConfidenceProviderVerified
		return d
	}
	if proof {
		d.State = NotApplied
		d.Action = "confirm_not_applied"
		d.Reason = "provider proves previous requests settled without effect"
		d.Confidence = ConfidenceProviderVerified
		if op.CancelRequested {
			d.State = Cancelled
			d.Action = "cancel_confirmed"
		}
		return d
	}
	if !op.CancelRequested && !op.RecheckOnly && now.Before(op.Deadline) && op.Attempts < op.Input.Policy.MaxAttempts && fresh && len(e.Entities) == 0 && (c.NativeIdempotency || op.Attempts == 0) && e.Category == "" {
		terminal := false
		for _, a := range attempts {
			if a.Category == "authentication" || a.Category == "invalid_request" {
				terminal = true
			}
		}
		if !terminal {
			d.State = RetryScheduled
			d.Action = "retry_safely"
			d.Reason = "native idempotency protects retries or no dispatch intent exists"
			return d
		}
	}
	if op.Checks >= op.Input.Policy.MaxChecks+op.Allowance || !now.Before(op.Deadline) {
		d.State = Manual
		d.Action = "manual_review"
		d.Reason = "uncertainty exceeds finite verification budget or deadline"
	}
	return d
}
