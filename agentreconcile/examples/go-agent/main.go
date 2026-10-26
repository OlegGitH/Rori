// Command go-agent is a minimal agent that turns "Create a support ticket for
// customer 104 about a failed payment." into one logical AgentReconcile
// operation, then reports only what the recorded evidence supports.
//
//	go run ./examples/go-agent -case lost_response
//
// The -case flag injects a laboratory fault so the three documented outcomes
// can be reproduced; it requires the synthetic ticket lab (AR_TICKET_URL).
package main

import (
	"agentreconcile/pkg/client"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
)

func main() {
	which := flag.String("case", "success", "success, lost_response or unknown")
	run := flag.String("run", uuid.NewString(), "workflow run ID; reuse it to retry the same logical request safely")
	flag.Parse()
	if e := agent(*which, *run); e != nil {
		fmt.Fprintln(os.Stderr, "go-agent:", e)
		os.Exit(1)
	}
}

func agent(which, run string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	api := client.New(env("AR_API_URL", "http://127.0.0.1:8091"), os.Getenv("AR_API_TOKEN"))
	providers := map[string]string{"success": "native", "lost_response": "plain", "unknown": "opaque"}
	provider, ok := providers[which]
	if !ok {
		return errors.New("unknown case")
	}
	// The logical identity comes from the workflow step, not from the request
	// text, so re-running this step reuses the same operation.
	key := "support-ticket-104-failed-payment-" + run
	if which != "success" {
		if e := injectFault(ctx, provider, key); e != nil {
			return e
		}
	}
	operation, e := api.Register(ctx, client.OperationRequest{
		WorkflowID:     "support-agent",
		IdempotencyKey: key,
		Provider:       provider,
		OperationType:  "ticket.create",
		CorrelationID:  key,
		Payload: client.Payload{
			CustomerReference: "104",
			Title:             "Failed payment",
			Body:              "Customer 104 reports that a payment failed. Synthetic example data.",
		},
		Policy: client.Policy{MaxChecks: map[bool]int{true: 2, false: 6}[which == "unknown"]},
	})
	if client.StatusOf(e) == 409 {
		return errors.New("this run ID was already used for a different request")
	}
	if e != nil {
		return e
	}
	fmt.Printf("registered operation %s (state %s); registration is not execution\n", operation.ID, operation.State)
	final, e := api.Wait(ctx, operation.ID, 250*time.Millisecond)
	if e != nil {
		return fmt.Errorf("still %s after waiting; the operation continues server-side: %w", final.State, e)
	}
	observations, e := api.Observations(ctx, operation.ID)
	if e != nil {
		return e
	}
	switch final.State {
	case "COMPLETED":
		ticket := "unknown"
		if last := observations[len(observations)-1]; len(last.Evidence.Entities) == 1 {
			ticket = last.Evidence.Entities[0].ID
		}
		fmt.Printf("ticket %s created and independently verified after %d dispatch attempt(s)\n", ticket, final.Attempts)
	case "MANUAL_REVIEW":
		fmt.Printf("outcome could not be verified after %d check(s); escalated for human review — do not retry\n", final.VerificationCalls)
	default:
		fmt.Printf("operation settled as %s\n", final.State)
	}
	return nil
}

// injectFault arms a one-shot lab fault for this correlation ID. Production
// providers have no such endpoint.
func injectFault(ctx context.Context, provider, correlation string) error {
	lab := client.New(env("AR_TICKET_URL", "http://127.0.0.1:8092"), os.Getenv("AR_TICKET_TOKEN"))
	return lab.Do(ctx, "POST", "/__faults", map[string]any{"provider": provider, "correlation_id": correlation, "mode": "lost_response", "remaining": 1, "delay_ms": 0}, nil)
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
