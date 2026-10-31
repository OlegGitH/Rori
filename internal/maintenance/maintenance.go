// Package maintenance runs the control plane's periodic, per-organization
// background work: sentinel scans and webhook delivery.
package maintenance

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"paro/internal/egress"
	"paro/internal/projectscan"
	"paro/internal/sentinel"
	"paro/internal/state"
	"paro/internal/vault"
	"paro/internal/webhook"
)

// Repository is the storage the maintainer needs.
type Repository interface {
	sentinel.Repository
	OrganizationIDs(context.Context) ([]string, error)
	SentinelScannedAt(context.Context) (*time.Time, error)
	Settings(context.Context) (state.OrganizationSettings, error)
	EgressRules(context.Context) ([]state.EgressRule, error)
	Webhooks(context.Context) ([]state.Webhook, error)
	PendingWebhookEvents(context.Context, state.Webhook, int) ([]state.Event, error)
	RecordWebhookDelivery(context.Context, string, int64, bool, string) error
}

// Maintainer scans each organization at most every ScanEvery and delivers
// webhook batches whose back-off has elapsed.
type Maintainer struct {
	Store            Repository
	Vault            vault.Service
	HTTPClient       *http.Client
	EgressOptions    egress.Options
	Log              *slog.Logger
	ScanEvery        time.Duration
	Now              func() time.Time
	ProjectScans     projectscan.Repository
	RuntimeFallbacks interface{ TickRuntimeFallbacks(context.Context) error }
	MobileStudio     interface{ TickMobileStudio(context.Context) error }
}

func (m *Maintainer) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

// Serve runs until ctx ends.
func (m *Maintainer) Serve(ctx context.Context) {
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		cycle, cancel := context.WithTimeout(ctx, time.Minute)
		if err := m.Tick(cycle); err != nil && ctx.Err() == nil {
			m.Log.Error("maintenance.retry", "error", err)
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// Tick does one pass over every organization.
func (m *Maintainer) Tick(ctx context.Context) error {
	organizations, err := m.Store.OrganizationIDs(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, organizationID := range organizations {
		orgCtx := state.WithOrganization(ctx, organizationID)
		if m.MobileStudio != nil {
			if err = m.MobileStudio.TickMobileStudio(orgCtx); err != nil {
				failures = append(failures, fmt.Errorf("mobile studio %s: %w", organizationID, err))
			}
		}
		if m.RuntimeFallbacks != nil {
			if err = m.RuntimeFallbacks.TickRuntimeFallbacks(orgCtx); err != nil {
				failures = append(failures, fmt.Errorf("runtime fallbacks %s: %w", organizationID, err))
			}
		}
		if m.ProjectScans != nil {
			if err = projectscan.Tick(orgCtx, m.ProjectScans); err != nil {
				failures = append(failures, fmt.Errorf("project scans %s: %w", organizationID, err))
			}
		}
		if err = m.scan(orgCtx); err != nil {
			failures = append(failures, fmt.Errorf("sentinel %s: %w", organizationID, err))
		}
		if err = m.deliver(orgCtx); err != nil {
			failures = append(failures, fmt.Errorf("webhooks %s: %w", organizationID, err))
		}
	}
	return errors.Join(failures...)
}

func (m *Maintainer) scan(ctx context.Context) error {
	every := m.ScanEvery
	if every <= 0 {
		every = 5 * time.Minute
	}
	last, err := m.Store.SentinelScannedAt(ctx)
	if err != nil {
		return err
	}
	if last != nil && m.now().Sub(*last) < every {
		return nil
	}
	created, err := sentinel.Run(ctx, m.Store, m.now())
	if created > 0 {
		m.Log.Info("sentinel.findings", "organization_id", state.OrganizationID(ctx), "new", created)
	}
	return err
}

func (m *Maintainer) deliver(ctx context.Context) error {
	hooks, err := m.Store.Webhooks(ctx)
	if err != nil || len(hooks) == 0 || m.Vault == nil {
		return err
	}
	settings, err := m.Store.Settings(ctx)
	if err != nil {
		return err
	}
	var rules []state.EgressRule
	if settings.EgressEnforced {
		if rules, err = m.Store.EgressRules(ctx); err != nil {
			return err
		}
	}
	client := m.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	// send refuses a disallowed hook URL up front; the transport also refuses
	// a redirect from an allowed hook to a disallowed host.
	client = egress.Client(client, egress.CheckerFunc(func(_ context.Context, host string) error {
		if settings.EgressEnforced && !state.HostAllowed(rules, host) {
			return &egress.BlockedError{Host: host}
		}
		return nil
	}), m.EgressOptions)
	defer client.CloseIdleConnections()
	var failures []error
	for _, hook := range hooks {
		if hook.Status != "active" || (hook.NextAttemptAt != nil && hook.NextAttemptAt.After(m.now())) {
			continue
		}
		events, err := m.Store.PendingWebhookEvents(ctx, hook, 50)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if len(events) == 0 {
			continue
		}
		cursor := events[len(events)-1].ID
		status, err := m.send(ctx, client, hook, settings.EgressEnforced, rules, events)
		if recordErr := m.Store.RecordWebhookDelivery(ctx, hook.ID, cursor, err == nil, firstNonEmpty(status, errorText(err))); recordErr != nil {
			failures = append(failures, recordErr)
		}
		if err != nil {
			m.Log.Warn("webhook.failed", "webhook_id", hook.ID, "error", err)
		}
	}
	return errors.Join(failures...)
}

func (m *Maintainer) send(ctx context.Context, client *http.Client, hook state.Webhook, enforced bool, rules []state.EgressRule, events []state.Event) (string, error) {
	parsed, err := url.Parse(hook.URL)
	if err != nil {
		return "invalid URL", err
	}
	if enforced && !state.HostAllowed(rules, parsed.Hostname()) {
		return "blocked by network rules", fmt.Errorf("egress to %s is not allowed", parsed.Hostname())
	}
	secret, err := m.Vault.Open(hook.ID, "webhook", hook.Ciphertext, hook.Nonce)
	if err != nil {
		return "secret unavailable", err
	}
	payload := webhook.Payload{ID: fmt.Sprintf("%s_%d", hook.ID, events[len(events)-1].ID), OrganizationID: state.OrganizationID(ctx), SentAt: m.now(), Events: events}
	return webhook.Deliver(ctx, client, hook.URL, secret, payload)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
