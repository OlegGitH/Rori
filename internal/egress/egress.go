// Package egress enforces an organization's outbound network rules at the
// HTTP transport, so every request an organization workload makes is checked,
// including each redirect hop, without each caller repeating the check.
package egress

import (
	"context"
	"errors"
	"net/http"
	"sync"
)

// ErrBlocked matches every refusal by the organization's network rules.
var ErrBlocked = errors.New("egress blocked by the organization's network rules")

// BlockedError names the refused host. It is terminal: retrying the same
// request cannot succeed until an administrator changes the rules.
type BlockedError struct{ Host, Reason string }

func (e *BlockedError) Error() string {
	if e.Reason != "" {
		return "egress to " + e.Host + " is blocked: " + e.Reason
	}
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
	Options Options
	once    sync.Once
	guarded http.RoundTripper
	err     error
}

func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.initialize()
	err := t.err
	if err == nil {
		err = validateRequest(req)
	}
	if err == nil && t.Checker == nil {
		err = &BlockedError{Host: req.URL.Hostname(), Reason: "organization checker is required"}
	}
	if err == nil {
		err = t.Checker.CheckEgress(req.Context(), req.URL.Hostname())
	}
	if err != nil {
		// A RoundTripper must close the request body, even on error.
		if req != nil && req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, err
	}
	return t.guarded.RoundTrip(withOrigin(req))
}

// initialize publishes the guarded clone through the same synchronization used
// by requests and pool cleanup. Closing idle connections is safe before use or
// concurrently with RoundTrip, just as it is on net/http.Transport.
func (t *Transport) initialize() {
	t.once.Do(func() { t.guarded, t.err = protectedTransport(t.Base, t.Options) })
}

func (t *Transport) CloseIdleConnections() {
	t.initialize()
	if closer, ok := t.guarded.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

// Client returns a copy of client whose requests are checked by checker. The
// timeout, redirect policy, and cookie jar are preserved; a nil client gets
// the zero-value defaults.
func Client(client *http.Client, checker Checker, options ...Options) *http.Client {
	guarded := http.Client{}
	if client != nil {
		guarded = *client
	}
	var policy Options
	if len(options) == 1 {
		policy = options[0]
	}
	transport := &Transport{Base: guarded.Transport, Checker: checker, Options: policy}
	if len(options) > 1 {
		transport.once.Do(func() { transport.err = &BlockedError{Reason: "multiple egress policies are unsupported"} })
	}
	guarded.Transport = transport
	return &guarded
}
