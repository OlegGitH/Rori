package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/webread"
)

// Web reading modes for the web_fetch specialist tool.
const (
	webReadAllowlist = "allowlist" // only hosts on the organization's allowed-host list
	webReadOpen      = "open"      // any public host the egress rules permit
	webReadOff       = "off"
)

type webReadRules interface {
	egress.Checker
	EgressRules(context.Context) ([]state.EgressRule, error)
}

// webReadMode reads RORI_WEB_READ. The default lets specialists read only
// hosts an administrator has listed, because a URL chosen by a model can carry
// data out of the organization.
func webReadMode(lookup environmentLookup) (string, error) {
	switch mode := value(lookup, "RORI_WEB_READ", webReadAllowlist); mode {
	case webReadAllowlist, webReadOpen, webReadOff:
		return mode, nil
	}
	return "", errors.New("RORI_WEB_READ must be allowlist, open or off")
}

// newWebReader builds the reader behind web_fetch, or nil when web reading is
// off. Every request, including each redirect hop, passes the organization's
// egress transport and its connection-time address checks.
func newWebReader(rules webReadRules, lookup environmentLookup) (*webread.Fetcher, error) {
	mode, err := webReadMode(lookup)
	if err != nil || mode == webReadOff {
		return nil, err
	}
	local := references(lookup("RORI_EGRESS_LOCAL_ENDPOINTS"))
	reader := &webread.Fetcher{
		Client:    &http.Client{Timeout: 20 * time.Second, Transport: &egress.Transport{Checker: rules, Options: egress.Options{LocalEndpoints: local}}},
		AllowHTTP: len(local) != 0, // local test endpoints only; production forbids them
	}
	if mode == webReadAllowlist {
		reader.Allow = func(ctx context.Context, host string) error {
			allowed, err := rules.EgressRules(ctx)
			if err != nil {
				return errors.New("the allowed hosts could not be read")
			}
			if !state.HostAllowed(allowed, host) {
				return fmt.Errorf("%s is not on the organization's allowed hosts; an administrator can add it to the network rules", host)
			}
			return nil
		}
	}
	return reader, nil
}
