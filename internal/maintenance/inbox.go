package maintenance

import (
	"context"
	"errors"
	"fmt"
	"paro/internal/egress"
	"paro/internal/inbox"
	"paro/internal/state"
	"time"
)

type InboxRepository interface {
	ClaimInboxPoll(context.Context) (*state.InboxPollClaim, error)
	ReceiveInboxPollUpdate(context.Context, state.InboxPollClaim, []byte) (state.InboxReceipt, error)
	FinishInboxPoll(context.Context, state.InboxPollClaim, string, time.Duration, bool) error
}

func (m *Maintainer) pollInbox(ctx context.Context) error {
	if m.Inbox == nil || m.Vault == nil {
		return nil
	}
	bot := m.InboxBot
	if bot == nil {
		checker, ok := m.Inbox.(egress.Checker)
		if !ok {
			return errors.New("Inbox network-policy checker unavailable")
		}
		client := egress.Client(m.HTTPClient, checker, m.EgressOptions)
		defer client.CloseIdleConnections()
		bot = &inbox.BotClient{HTTP: client}
	}
	var failures []error
	for i := 0; i < 4; i++ {
		claim, e := m.Inbox.ClaimInboxPoll(ctx)
		if e != nil {
			return e
		}
		if claim == nil {
			break
		}
		e = m.pollInboxClaim(ctx, bot, *claim)
		if e != nil {
			failures = append(failures, e)
		}
	}
	return errors.Join(failures...)
}
func (m *Maintainer) pollInboxClaim(ctx context.Context, bot inbox.BotAPI, claim state.InboxPollClaim) error {
	secret, e := m.Vault.Open(claim.ConnectionID, "telegram-inbox", claim.Ciphertext, claim.Nonce)
	if e != nil {
		_ = m.Inbox.FinishInboxPoll(ctx, claim, "vault_unavailable", time.Minute, true)
		return fmt.Errorf("Inbox credential unavailable for connection %s", claim.ConnectionID)
	}
	updates, e := bot.Updates(ctx, secret, claim.Offset)
	if e == nil {
		e = state.SortInboxUpdates(updates)
	}
	if e != nil {
		delay := time.Minute
		code := "transport_unavailable"
		terminal := false
		var failure *inbox.BotError
		if errors.As(e, &failure) {
			code = fmt.Sprintf("telegram_%d", failure.Code)
			terminal = failure.Terminal()
			if failure.RetryAfter > delay {
				delay = failure.RetryAfter
			}
		}
		if record := m.Inbox.FinishInboxPoll(ctx, claim, code, delay, terminal); record != nil {
			return record
		}
		return nil
	}
	for _, raw := range updates {
		if _, e = m.Inbox.ReceiveInboxPollUpdate(state.WithActor(ctx, "integration:telegram:"+claim.ConnectionID), claim, raw); e != nil {
			_ = m.Inbox.FinishInboxPoll(ctx, claim, "storage_unavailable", time.Minute, false)
			return e
		}
	}
	return m.Inbox.FinishInboxPoll(ctx, claim, "", 15*time.Second, false)
}
