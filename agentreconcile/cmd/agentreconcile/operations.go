package main

import (
	"agentreconcile/pkg/client"
	"context"
	"errors"
	"flag"
	"github.com/google/uuid"
	"os"
)

func apiClient(token string) *client.Client {
	base := os.Getenv("AR_API_URL")
	if base == "" {
		base = "http://127.0.0.1:8091"
	}
	return client.New(base, token)
}

// report is the evidence bundle printed by operations inspect.
type report struct {
	Operation    client.Operation     `json:"operation"`
	Attempts     []client.Attempt     `json:"attempts"`
	Observations []client.Observation `json:"observations"`
	Decisions    []client.Decision    `json:"decisions"`
	Events       []client.Event       `json:"events"`
}

func inspect(ctx context.Context, c *client.Client, id string) (report, error) {
	var r report
	var e error
	if r.Operation, e = c.Get(ctx, id); e != nil {
		return r, e
	}
	if r.Attempts, e = c.Attempts(ctx, id); e != nil {
		return r, e
	}
	if r.Observations, e = c.Observations(ctx, id); e != nil {
		return r, e
	}
	if r.Decisions, e = c.Decisions(ctx, id); e != nil {
		return r, e
	}
	r.Events, e = c.Events(ctx, id)
	return r, e
}
func operations(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("operations list | inspect ID | reconcile ID | cancel ID | approve ID")
	}
	c := apiClient(os.Getenv("AR_API_TOKEN"))
	command := args[0]
	if command == "list" {
		flags := flag.NewFlagSet("list", flag.ContinueOnError)
		state := flags.String("state", "", "only operations in this state, e.g. MANUAL_REVIEW")
		if e := flags.Parse(args[1:]); e != nil {
			return e
		}
		items, e := c.List(ctx, *state)
		if e != nil {
			return e
		}
		return output(items)
	}
	if len(args) < 2 {
		return errors.New("operation ID required")
	}
	id := args[1]
	if _, e := uuid.Parse(id); e != nil {
		return errors.New("operation ID must be a UUID")
	}
	switch command {
	case "inspect":
		r, e := inspect(ctx, c, id)
		if e != nil {
			return e
		}
		return output(r)
	case "reconcile":
		o, e := c.Reconcile(ctx, id)
		if e != nil {
			return e
		}
		return output(o)
	case "cancel":
		o, e := c.Cancel(ctx, id)
		if e != nil {
			return e
		}
		return output(o)
	case "approve":
		flags := flag.NewFlagSet("approve", flag.ContinueOnError)
		var a client.Approval
		flags.StringVar(&a.Action, "action", "", "recheck, retry, attest_completed or attest_not_applied")
		flags.Int64Var(&a.ExpectedVersion, "version", 0, "operation version the decision is based on")
		flags.StringVar(&a.Reason, "reason", "", "operator justification (required except for recheck)")
		flags.StringVar(&a.ProviderEntityID, "entity", "", "provider entity ID (attest_completed)")
		if e := flags.Parse(args[2:]); e != nil {
			return e
		}
		if token := os.Getenv("AR_OPERATOR_TOKEN"); token != "" {
			c = apiClient(token)
		}
		o, e := c.Approve(ctx, id, a)
		if e != nil {
			return e
		}
		return output(o)
	}
	return errors.New("unknown operations command")
}
