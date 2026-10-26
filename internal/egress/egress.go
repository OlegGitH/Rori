// Package egress enforces an organization's outbound network rules at the
// HTTP transport, so every request an organization workload makes is checked,
// including each redirect hop, without each caller repeating the check.
package egress

import (
	"context"
	"errors"
	"net/http"
)

// ErrBlocked matches every refusal by the organization's network rules.
var ErrBlocked = errors.New("egress blocked by the organization's network rules")

// BlockedError names the refused host. It is terminal: retrying the same
// request cannot succeed until an administrator changes the rules.
type BlockedError struct{ Host string }

func (e *BlockedError) Error() string {
	return "egress to " + e.Host + " is not allowed by the organization's network rules"
}
func (e *BlockedError) Is(target error) bool { return target == ErrBlocked }
func (e *BlockedError) Temporary() bool      { return false }

// Checker decides whether the organization bound to ctx may contact host.
type Checker interface {
	CheckEgress(ctx context.Context, host string) error
}

// CheckerFunc adapts a function to Checker.
type CheckerFunc func(ctx context.Context, host string) error

func (f CheckerFunc) CheckEgress(ctx context.Context, host string) error { return f(ctx, host) }

// Transport checks each request's host before Base sends it. http.Client
// sends every redirect through the same transport, so a permitted host
// cannot redirect a workload to a refused one.
type Transport struct {
	Base    http.RoundTripper
	Checker Checker
}

func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := t.Checker.CheckEgress(req.Context(), req.URL.Hostname()); err != nil {
		// A RoundTripper must close the request body, even on error.
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, err
	}
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(req)
}

// Client returns a copy of client whose requests are checked by checker. The
// timeout, redirect policy, and cookie jar are preserved; a nil client gets
// the zero-value defaults.
func Client(client *http.Client, checker Checker) *http.Client {
	guarded := http.Client{}
	if client != nil {
		guarded = *client
	}
	guarded.Transport = &Transport{Base: guarded.Transport, Checker: checker}
	return &guarded
}
