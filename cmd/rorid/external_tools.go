package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"paro/internal/egress"
	"paro/internal/githubread"
	"paro/internal/reconcile"
	"paro/internal/state"
)

const gitHubAPIHost = "api.github.com"

// newGitHubReader builds the reader behind github_read. It follows the web
// reading mode: off disables it, and allowlist requires an administrator to
// put api.github.com on the organization's allowed hosts. Every request
// passes the organization's egress transport.
func newGitHubReader(rules webReadRules, lookup environmentLookup) (*githubread.Reader, error) {
	mode, err := webReadMode(lookup)
	if err != nil || mode == webReadOff {
		return nil, err
	}
	token := strings.TrimSpace(lookup("RORI_GITHUB_TOKEN"))
	if strings.ContainsAny(token, " \t\r\n") || len(token) > 255 {
		return nil, errors.New("RORI_GITHUB_TOKEN is not a valid token")
	}
	reader := &githubread.Reader{Token: token,
		Client: &http.Client{Timeout: 20 * time.Second, Transport: &egress.Transport{Checker: rules}}}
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

// mcpCallsEnabled reads RORI_MCP_CALLS. Calls are on by default because a
// tool is callable only after an administrator registered its server, pinned
// its contract, and (unless they set its policy to auto) approved the call.
func mcpCallsEnabled(lookup environmentLookup) (bool, error) {
	switch value(lookup, "RORI_MCP_CALLS", "on") {
	case "on":
		return true, nil
	case "off":
		return false, nil
	}
	return false, errors.New("RORI_MCP_CALLS must be on or off")
}

// newMCPClient builds the client that sends pinned MCP tool calls. Each
// request, including a redirect hop, is checked against the organization's
// network rules and the connection-time address checks.
func newMCPClient(rules egress.Checker, lookup environmentLookup) (*http.Client, error) {
	enabled, err := mcpCallsEnabled(lookup)
	if err != nil || !enabled {
		return nil, err
	}
	return &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &egress.Transport{Checker: rules, Options: egress.Options{LocalEndpoints: references(lookup("RORI_EGRESS_LOCAL_ENDPOINTS"))}}}, nil
}

// newReconcileClient connects the AgentReconcile service that executes and
// verifies tickets and refunds, or returns nil when none is configured. The
// token comes from RORI_RECONCILE_TOKEN or the file RORI_RECONCILE_TOKEN_FILE.
func newReconcileClient(lookup environmentLookup) (*reconcile.Client, error) {
	base := strings.TrimSpace(lookup("RORI_RECONCILE_URL"))
	if base == "" {
		return nil, nil
	}
	token := strings.TrimSpace(lookup("RORI_RECONCILE_TOKEN"))
	if path := lookup("RORI_RECONCILE_TOKEN_FILE"); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, errors.New("RORI_RECONCILE_TOKEN_FILE could not be read")
		}
		token = strings.TrimSpace(string(raw))
	}
	provider := value(lookup, "RORI_RECONCILE_TICKET_PROVIDER", "github")
	for _, r := range provider {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return nil, errors.New("RORI_RECONCILE_TICKET_PROVIDER must be a provider name")
		}
	}
	client, err := reconcile.New(base, token, provider)
	if err != nil {
		return nil, fmt.Errorf("RORI_RECONCILE_URL: %w", err)
	}
	if lookup("RORI_ENV") == "production" && !strings.HasPrefix(client.BaseURL, "https://") {
		return nil, errors.New("RORI_RECONCILE_URL must use https in production")
	}
	return client, nil
}
