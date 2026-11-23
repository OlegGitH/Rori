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
	"paro/internal/inbox"
	"paro/internal/notify"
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

// NotificationRepository stores the project notification channels.
type NotificationRepository interface {
	DueNotificationChannels(context.Context) ([]state.NotificationChannel, error)
	ClaimNotificationChannel(context.Context, string) (int64, bool, error)
	PendingChannelEvents(context.Context, state.NotificationChannel, int) ([]state.ChannelEvent, int64, error)
	RecordChannelScan(context.Context, string, int64) error
	RecordChannelDelivery(context.Context, string, int64, bool, string) error
}

// Notifier sends one delivery to one channel.
type Notifier interface {
	Send(context.Context, notify.Delivery) (string, error)
}

// channelBatch is how many events one message carries.
const channelBatch = 20

// Maintainer scans each organization at most every ScanEvery and delivers
// webhook batches whose back-off has elapsed.
// CyberGuardRepository is the housekeeping CyberGuard adds to a scan.
type CyberGuardRepository interface {
	ExpireOperationalFindings(context.Context) (int64, error)
	ExpireHypotheses(context.Context) (int64, error)
	PruneAuthFailures(context.Context, int) (int64, error)
}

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
	// Notifications and Notifier deliver project notifications; both nil
	// leaves project channels idle.
	Notifications NotificationRepository
	Notifier      Notifier
	// CyberGuard expires stale operational findings and old hypotheses and
	// prunes authentication failures after each scan. Optional.
	CyberGuard CyberGuardRepository
	Inbox      InboxRepository
	InboxBot   inbox.BotAPI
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
		if operations, ok := m.CyberGuard.(interface{ TickCyberOperations(context.Context) error }); ok {
			if e := operations.TickCyberOperations(orgCtx); e != nil {
				failures = append(failures, fmt.Errorf("cyberguard %s: %w", organizationID, e))
			}
		}
		if e := m.pollInbox(orgCtx); e != nil {
			failures = append(failures, fmt.Errorf("inbox %s: %w", organizationID, e))
		}
		if err = m.scan(orgCtx); err != nil {
			failures = append(failures, fmt.Errorf("sentinel %s: %w", organizationID, err))
		}
		if err = m.deliver(orgCtx); err != nil {
			failures = append(failures, fmt.Errorf("webhooks %s: %w", organizationID, err))
		}
		if err = m.notifyChannels(orgCtx); err != nil {
			failures = append(failures, fmt.Errorf("notifications %s: %w", organizationID, err))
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
	if err != nil {
		return err
	}
	if m.CyberGuard != nil {
		if n, expireErr := m.CyberGuard.ExpireOperationalFindings(ctx); expireErr != nil {
			return expireErr
		} else if n > 0 {
			m.Log.Info("sentinel.findings_expired", "organization_id", state.OrganizationID(ctx), "resolved", n)
		}
		if n, expireErr := m.CyberGuard.ExpireHypotheses(ctx); expireErr != nil {
			return expireErr
		} else if n > 0 {
			m.Log.Info("cyberguard.hypotheses_expired", "organization_id", state.OrganizationID(ctx), "expired", n)
		}
		if _, pruneErr := m.CyberGuard.PruneAuthFailures(ctx, 30); pruneErr != nil {
			return pruneErr
		}
	}
	return nil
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

// notifyChannels delivers new events to every due project channel. A channel
// is leased before it is read, so concurrent service instances cannot send the
// same batch twice; a failed batch keeps its cursor and is retried with
// back-off, one channel never delaying another.
func (m *Maintainer) notifyChannels(ctx context.Context) error {
	if m.Notifications == nil || m.Notifier == nil {
		return nil
	}
	channels, err := m.Notifications.DueNotificationChannels(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, channel := range channels {
		cursor, claimed, err := m.Notifications.ClaimNotificationChannel(ctx, channel.ID)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if !claimed {
			continue
		}
		channel.CursorEventID = cursor
		events, scannedTo, err := m.Notifications.PendingChannelEvents(ctx, channel, channelBatch)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if len(events) == 0 {
			if err = m.Notifications.RecordChannelScan(ctx, channel.ID, scannedTo); err != nil {
				failures = append(failures, err)
			}
			continue
		}
		status, sendErr := m.sendChannel(ctx, channel, events)
		if sendErr != nil {
			m.Log.Warn("notification.failed", "channel_id", channel.ID, "kind", channel.Kind, "status", status)
		}
		if err = m.Notifications.RecordChannelDelivery(ctx, channel.ID, events[len(events)-1].ID, sendErr == nil, firstNonEmpty(status, errorText(sendErr))); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (m *Maintainer) sendChannel(ctx context.Context, channel state.NotificationChannel, events []state.ChannelEvent) (string, error) {
	secret := ""
	if len(channel.Ciphertext) > 0 {
		if m.Vault == nil {
			return "secret unavailable", errors.New("no vault is configured")
		}
		var err error
		if secret, err = m.Vault.Open(channel.ID, "notification", channel.Ciphertext, channel.Nonce); err != nil {
			return "secret unavailable", err
		}
	}
	return m.Notifier.Send(ctx, notify.Delivery{Channel: channel, Secret: secret, OrganizationID: state.OrganizationID(ctx), Events: events})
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
