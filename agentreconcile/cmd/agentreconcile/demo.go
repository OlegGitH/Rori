package main

import (
	"agentreconcile/internal/provider"
	"agentreconcile/pkg/client"
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/google/uuid"
	"net/url"
	"os"
	"time"
)

type scenario struct {
	Name, Provider, Fault, Want string
	DelayMS, MaxChecks          int
}

// The demo uses only the public API plus the lab's own fault and ground-truth
// endpoints; no database rows are constructed by hand.
var scenarios = []scenario{
	{Name: "success", Provider: "native", Want: "COMPLETED"},
	{Name: "lost_response", Provider: "plain", Fault: "lost_response", Want: "COMPLETED"},
	{Name: "unknown", Provider: "opaque", Fault: "lost_response", Want: "MANUAL_REVIEW", MaxChecks: 2},
	{Name: "eventual", Provider: "plain", Fault: "delay_visibility", Want: "COMPLETED", DelayMS: 8000, MaxChecks: 12},
}

type demoResult struct {
	Scenario          string            `json:"scenario"`
	Provider          string            `json:"provider"`
	Fault             string            `json:"fault,omitempty"`
	OperationID       string            `json:"operation_id"`
	State             string            `json:"state"`
	Expected          string            `json:"expected_state"`
	DispatchAttempts  int               `json:"dispatch_attempts"`
	VerificationCalls int               `json:"verification_calls"`
	CommittedTickets  int               `json:"committed_tickets"`
	Transports        []string          `json:"attempt_transports"`
	AuditTrail        []string          `json:"audit_trail"`
	Decisions         []client.Decision `json:"decisions"`
	Passed            bool              `json:"passed"`
}

func demo(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("demo", flag.ContinueOnError)
	only := flags.String("scenario", "", "success, lost_response, unknown or eventual (default: all)")
	timeout := flags.Duration("timeout", 90*time.Second, "how long to wait for each scenario to settle")
	if e := flags.Parse(args); e != nil {
		return e
	}
	c := apiClient(os.Getenv("AR_API_TOKEN"))
	lab := client.New(os.Getenv("AR_TICKET_URL"), os.Getenv("AR_TICKET_TOKEN"))
	failed := 0
	ran := 0
	for _, s := range scenarios {
		if *only != "" && s.Name != *only {
			continue
		}
		ran++
		r, e := runScenario(ctx, c, lab, s, *timeout)
		if e != nil {
			return fmt.Errorf("scenario %s: %w", s.Name, e)
		}
		_ = output(r)
		verdict := "PASS"
		if !r.Passed {
			verdict = "FAIL"
			failed++
		}
		fmt.Fprintf(os.Stderr, "%s %-13s provider=%-6s state=%-13s dispatches=%d checks=%d committed_tickets=%d\n", verdict, s.Name, s.Provider, r.State, r.DispatchAttempts, r.VerificationCalls, r.CommittedTickets)
	}
	if ran == 0 {
		return errors.New("unknown scenario")
	}
	if failed > 0 {
		return errors.New("demo outcome differed from the documented expectation")
	}
	return nil
}
func runScenario(ctx context.Context, c, lab *client.Client, s scenario, timeout time.Duration) (demoResult, error) {
	correlation := "demo-" + s.Name + "-" + uuid.NewString()
	if s.Fault != "" {
		if e := lab.Do(ctx, "POST", "/__faults", provider.Fault{Provider: s.Provider, Correlation: correlation, Mode: s.Fault, Remaining: 1, DelayMS: s.DelayMS}, nil); e != nil {
			return demoResult{}, fmt.Errorf("inject fault: %w", e)
		}
	}
	o, e := c.Register(ctx, client.OperationRequest{
		WorkflowID: "demo-support-agent", IdempotencyKey: correlation, Provider: s.Provider, OperationType: "ticket.create", CorrelationID: correlation,
		Payload: client.Payload{CustomerReference: "synthetic-104", Title: "Failed payment (synthetic)", Body: "Customer 104 reports a failed payment. Synthetic demo data; no real customer or financial action."},
		Policy:  client.Policy{MaxChecks: s.MaxChecks},
	})
	if e != nil {
		return demoResult{}, fmt.Errorf("register: %w", e)
	}
	wait, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	final, e := c.Wait(wait, o.ID, 200*time.Millisecond)
	if e != nil && final.ID == "" {
		return demoResult{}, fmt.Errorf("wait: %w", e)
	}
	evidence, e := inspect(ctx, c, o.ID)
	if e != nil {
		return demoResult{}, e
	}
	var truth provider.GroundTruth
	if e = lab.Do(ctx, "GET", "/__entities?"+url.Values{"external_reference": {o.ID}}.Encode(), nil, &truth); e != nil {
		return demoResult{}, fmt.Errorf("lab ground truth: %w", e)
	}
	r := demoResult{Scenario: s.Name, Provider: s.Provider, Fault: s.Fault, OperationID: o.ID, State: final.State, Expected: s.Want, DispatchAttempts: final.Attempts, VerificationCalls: final.VerificationCalls, CommittedTickets: truth.Committed, Decisions: evidence.Decisions}
	for _, a := range evidence.Attempts {
		r.Transports = append(r.Transports, a.Transport)
	}
	for _, ev := range evidence.Events {
		r.AuditTrail = append(r.AuditTrail, ev.Type)
	}
	r.Passed = r.State == s.Want && r.CommittedTickets == 1 && r.DispatchAttempts == 1
	return r, nil
}
