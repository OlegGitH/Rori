package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func sample() (Operation, Evidence) {
	now := time.Now().UTC()
	o := Operation{ID: "op", State: Verifying, Attempts: 1, Checks: 1, Deadline: now.Add(time.Hour), Input: Input{Policy: Policy{MaxAttempts: 3, MaxChecks: 6}, Payload: Payload{Customer: "104", Title: "Ticket"}}}
	return o, Evidence{Source: "provider", ObservedAt: now, Complete: true}
}
func TestDecisionRules(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Operation, *Capabilities, *Evidence)
		want State
	}{
		{"fresh matching entity", func(o *Operation, c *Capabilities, e *Evidence) {
			e.Entities = []Entity{{"ticket", Digest(o.Input.Payload)}}
		}, Completed},
		{"transport success is not proof", func(o *Operation, c *Capabilities, e *Evidence) {}, Unknown},
		{"native protects empty-lookup retry", func(o *Operation, c *Capabilities, e *Evidence) { c.NativeIdempotency = true }, RetryScheduled},
		{"eventual absence is not negative proof", func(o *Operation, c *Capabilities, e *Evidence) {
			e.Complete = false
			c.Eventual = true
			c.ReliableAbsence = true
		}, Unknown},
		{"reliable settled failure permits retry", func(o *Operation, c *Capabilities, e *Evidence) { c.ReliableAbsence = true; e.FinalNotApplied = true }, RetryScheduled},
		{"final failure at execution budget", func(o *Operation, c *Capabilities, e *Evidence) {
			c.ReliableAbsence = true
			e.FinalNotApplied = true
			o.Attempts = 3
		}, NotApplied},
		{"false proof without capability", func(o *Operation, c *Capabilities, e *Evidence) { e.FinalNotApplied = true }, Unknown},
		{"stale positive proof", func(o *Operation, c *Capabilities, e *Evidence) {
			e.Entities = []Entity{{"ticket", Digest(o.Input.Payload)}}
			e.ObservedAt = e.ObservedAt.Add(-time.Hour)
		}, Unknown},
		{"future positive proof", func(o *Operation, c *Capabilities, e *Evidence) {
			e.Entities = []Entity{{"ticket", Digest(o.Input.Payload)}}
			e.ObservedAt = e.ObservedAt.Add(time.Hour)
		}, Unknown},
		{"missing timestamp", func(o *Operation, c *Capabilities, e *Evidence) {
			e.ObservedAt = time.Time{}
			c.NativeIdempotency = true
		}, Unknown},
		{"conflicting sources", func(o *Operation, c *Capabilities, e *Evidence) { e.Contradictory = true }, Manual},
		{"duplicate effects", func(o *Operation, c *Capabilities, e *Evidence) { e.Entities = []Entity{{"one", "x"}, {"two", "x"}} }, Duplicate},
		{"mismatched business payload", func(o *Operation, c *Capabilities, e *Evidence) { e.Entities = []Entity{{"ticket", "other"}} }, Manual},
		{"partial positive lookup", func(o *Operation, c *Capabilities, e *Evidence) {
			e.Complete = false
			e.Entities = []Entity{{"ticket", Digest(o.Input.Payload)}}
		}, Unknown},
		{"verification budget", func(o *Operation, c *Capabilities, e *Evidence) { o.Checks = 6 }, Manual},
		{"deadline", func(o *Operation, c *Capabilities, e *Evidence) {
			o.Deadline = time.Now().Add(-time.Hour)
			c.NativeIdempotency = true
		}, Manual},
		{"cancelled intent not retried", func(o *Operation, c *Capabilities, e *Evidence) { o.CancelRequested = true; c.NativeIdempotency = true }, Unknown},
		{"cancellation can still have completed", func(o *Operation, c *Capabilities, e *Evidence) {
			o.CancelRequested = true
			e.Entities = []Entity{{"ticket", Digest(o.Input.Payload)}}
		}, Completed},
		{"cancelled settled no-effect", func(o *Operation, c *Capabilities, e *Evidence) {
			o.CancelRequested = true
			c.ReliableAbsence = true
			e.FinalNotApplied = true
		}, Cancelled},
		{"approval never grants execution", func(o *Operation, c *Capabilities, e *Evidence) { o.RecheckOnly = true; c.NativeIdempotency = true }, Unknown},
		{"unattempted operation may start", func(o *Operation, c *Capabilities, e *Evidence) { o.Attempts = 0 }, RetryScheduled},
		{"verification error not retried as action", func(o *Operation, c *Capabilities, e *Evidence) {
			e.Category = "invalid_evidence"
			c.NativeIdempotency = true
		}, Unknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o, e := sample()
			c := Capabilities{}
			tc.edit(&o, &c, &e)
			d := Decide(o, nil, c, e, time.Now().UTC())
			if d.State != tc.want {
				t.Fatalf("want %s got %+v", tc.want, d)
			}
			if !CanTransition(Verifying, d.State) {
				t.Fatalf("decision produced illegal state %s", d.State)
			}
		})
	}
}
func TestNotSentAttempts(t *testing.T) {
	notSent := []Attempt{{Transport: TransportNotSent, Category: "connect"}}
	cases := []struct {
		name     string
		attempts []Attempt
		edit     func(*Operation, *Evidence)
		want     State
	}{
		{"never connected permits retry without provider proof", notSent, func(o *Operation, e *Evidence) { e.Category = "unsupported_lookup" }, RetryScheduled},
		{"one ambiguous attempt removes the proof", append([]Attempt{{Transport: TransportAmbiguous}}, notSent...), func(o *Operation, e *Evidence) {}, Unknown},
		{"abandoned attempt is not proof", []Attempt{{Transport: TransportAmbiguous, State: "abandoned"}}, func(o *Operation, e *Evidence) {}, Unknown},
		{"observed entity outranks local evidence", notSent, func(o *Operation, e *Evidence) { e.Entities = []Entity{{"ticket", Digest(o.Input.Payload)}} }, Completed},
		{"stale entity blocks retry", notSent, func(o *Operation, e *Evidence) {
			e.Entities = []Entity{{"ticket", Digest(o.Input.Payload)}}
			e.ObservedAt = e.ObservedAt.Add(-time.Hour)
		}, Unknown},
		{"cancelled and never sent", notSent, func(o *Operation, e *Evidence) { o.CancelRequested = true }, Cancelled},
		{"budget exhausted and never sent", notSent, func(o *Operation, e *Evidence) { o.Attempts = 3 }, NotApplied},
		{"recheck-only never dispatches", notSent, func(o *Operation, e *Evidence) { o.RecheckOnly = true }, NotApplied},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o, e := sample()
			tc.edit(&o, &e)
			d := Decide(o, tc.attempts, Capabilities{}, e, time.Now().UTC())
			if d.State != tc.want || !CanTransition(Verifying, d.State) {
				t.Fatalf("want %s got %+v", tc.want, d)
			}
			if d.Confidence == ConfidenceProviderVerified && tc.want != Completed {
				t.Fatal("local transport evidence labelled as provider evidence", d)
			}
		})
	}
}
func TestApprovalValidation(t *testing.T) {
	valid := []Approval{
		{Action: "recheck", ExpectedVersion: 3},
		{Action: "retry", ExpectedVersion: 3, Reason: "provider support confirmed no ticket"},
		{Action: "attest_completed", ExpectedVersion: 3, Reason: "seen in provider console", ProviderEntityID: "TICKET-7582"},
		{Action: "attest_not_applied", ExpectedVersion: 3, Reason: "provider audit log shows rejection"},
	}
	for _, a := range valid {
		if e := ValidateApproval(a); e != nil {
			t.Fatal(a, e)
		}
	}
	invalid := []Approval{
		{Action: "recheck"},
		{Action: "execute", ExpectedVersion: 3, Reason: "x"},
		{Action: "retry", ExpectedVersion: 3},
		{Action: "attest_completed", ExpectedVersion: 3, Reason: "seen"},
		{Action: "attest_completed", ExpectedVersion: 3, Reason: "seen", ProviderEntityID: "../../etc"},
		{Action: "retry", ExpectedVersion: 3, Reason: strings.Repeat("x", 501)},
	}
	for _, a := range invalid {
		if ValidateApproval(a) == nil {
			t.Fatal("accepted", a)
		}
	}
	for _, s := range []State{RetryScheduled, Completed, NotApplied, Verifying, Cancelled} {
		if !CanTransition(Manual, s) {
			t.Fatal("manual review cannot reach", s)
		}
	}
	if CanTransition(Manual, Dispatching) || CanTransition(Manual, Duplicate) {
		t.Fatal("manual review must not dispatch directly")
	}
}
func TestStateCatalog(t *testing.T) {
	if len(States) != 11 {
		t.Fatal(len(States))
	}
	for _, s := range States {
		if !ValidState(s) {
			t.Fatal(s)
		}
		for _, n := range Next(s) {
			if !ValidState(n) {
				t.Fatal(s, n)
			}
		}
		if Terminal(s) && len(Next(s)) != 0 {
			t.Fatal("terminal state has exits", s)
		}
	}
	if ValidState("DONE") || !Settled(Manual) || Settled(Unknown) {
		t.Fatal("state catalog")
	}
}
func TestTerminalErrorsNotRetried(t *testing.T) {
	for _, category := range []string{"authentication", "invalid_request"} {
		o, e := sample()
		d := Decide(o, []Attempt{{Category: category}}, Capabilities{NativeIdempotency: true}, e, time.Now())
		if d.State != Unknown {
			t.Fatal(d)
		}
	}
}
func TestNormalizeAndIdentity(t *testing.T) {
	valid := Input{WorkflowID: "agent", Key: "logical", Provider: "plain", Type: "ticket.create", Payload: Payload{Customer: "104", Title: "Ticket"}}
	a, e := Normalize(valid)
	if e != nil || a.Policy.MaxAttempts != 3 || a.Policy.MaxChecks != 6 {
		t.Fatal(a, e)
	}
	b := a
	b.Key = "different"
	if Digest(a) == Digest(b) {
		t.Fatal("deduplication must include logical key")
	}
	for _, edit := range []func(*Input){func(i *Input) { i.Key = "" }, func(i *Input) { i.Type = "shell.execute" }, func(i *Input) { i.Payload.Title = " " }, func(i *Input) { i.Policy.MaxAttempts = 4 }, func(i *Input) { i.Policy.MaxChecks = 21 }, func(i *Input) { i.Deadline = "tomorrow" }, func(i *Input) { i.CorrelationID = "line\nbreak" }} {
		b := valid
		edit(&b)
		if _, e = Normalize(b); e == nil {
			t.Fatal("invalid input accepted")
		}
	}
}
func TestRefundPayloadAndStableTicketFingerprint(t *testing.T) {
	// Adding the refund fields must not change the fingerprint of stored tickets.
	if b, _ := json.Marshal(Payload{Customer: "104", Title: "Ticket"}); string(b) != `{"customer_reference":"104","title":"Ticket","body":""}` {
		t.Fatal(string(b))
	}
	valid := Input{WorkflowID: "agent", Key: "logical", Provider: "stripe", Type: RefundCreate, Payload: Payload{PaymentIntent: "pi_3Synthetic104", Amount: 2500, Reason: "duplicate"}}
	if _, e := Normalize(valid); e != nil {
		t.Fatal(e)
	}
	for _, edit := range []func(*Input){func(i *Input) { i.Payload.Amount = 0 }, func(i *Input) { i.Payload.Amount = -5 }, func(i *Input) { i.Payload.PaymentIntent = "ch_123" }, func(i *Input) { i.Payload.PaymentIntent = "pi_1&amount=1" }, func(i *Input) { i.Payload.Reason = "because" }, func(i *Input) { i.Payload.Title = "ticket field" }, func(i *Input) { i.Type = TicketCreate }} {
		b := valid
		edit(&b)
		if _, e := Normalize(b); e == nil {
			t.Fatal("invalid refund accepted", b.Payload)
		}
	}
	ticket := Input{WorkflowID: "agent", Key: "logical", Provider: "plain", Type: TicketCreate, Payload: Payload{Customer: "104", Title: "Ticket", Amount: 1}}
	if _, e := Normalize(ticket); e == nil {
		t.Fatal("ticket with refund fields accepted")
	}
}
func TestTerminalAndTransitions(t *testing.T) {
	for _, s := range []State{Completed, NotApplied, Duplicate, Cancelled} {
		if !Terminal(s) || CanTransition(s, Dispatching) {
			t.Fatal(s)
		}
	}
	if Terminal(Unknown) || !CanTransition(Dispatching, Verifying) || CanTransition(Unknown, Dispatching) {
		t.Fatal("unknown must verify before any retry")
	}
}
func FuzzNormalize(f *testing.F) {
	f.Add("key", "title")
	f.Fuzz(func(t *testing.T, key, title string) {
		_, _ = Normalize(Input{WorkflowID: "agent", Key: key, Provider: "plain", Type: "ticket.create", Payload: Payload{Customer: "synthetic", Title: title}})
	})
}
