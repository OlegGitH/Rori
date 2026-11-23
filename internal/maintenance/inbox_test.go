package maintenance

import (
	"context"
	"encoding/json"
	"errors"
	"paro/internal/inbox"
	"paro/internal/state"
	"testing"
	"time"
)

type inboxPollStore struct {
	claim    *state.InboxPollClaim
	saved    []int64
	saveErr  error
	code     string
	delay    time.Duration
	terminal bool
	finished int
}

func (s *inboxPollStore) ClaimInboxPoll(context.Context) (*state.InboxPollClaim, error) {
	c := s.claim
	s.claim = nil
	return c, nil
}
func (s *inboxPollStore) ReceiveInboxPollUpdate(_ context.Context, _ state.InboxPollClaim, raw []byte) (state.InboxReceipt, error) {
	if s.saveErr != nil {
		return state.InboxReceipt{}, s.saveErr
	}
	id, _ := inbox.UpdateID(raw)
	s.saved = append(s.saved, id)
	return state.InboxReceipt{}, nil
}
func (s *inboxPollStore) FinishInboxPoll(_ context.Context, _ state.InboxPollClaim, code string, d time.Duration, terminal bool) error {
	s.code = code
	s.delay = d
	s.terminal = terminal
	s.finished++
	return nil
}

type inboxPollVault struct{}

func (inboxPollVault) Open(id, purpose string, cipher, nonce []byte) (string, error) {
	if id != "conn" || purpose != "telegram-inbox" {
		return "", errors.New("incorrect binding")
	}
	return "private-fixture-token", nil
}
func (inboxPollVault) Seal(string, string, string) ([]byte, []byte, error) { return nil, nil, nil }
func (inboxPollVault) Version() int                                        { return 1 }

type inboxPollBot struct {
	updates []json.RawMessage
	err     error
}

func (b inboxPollBot) Identity(context.Context, string) (inbox.BotInfo, error) {
	return inbox.BotInfo{}, nil
}
func (b inboxPollBot) Webhook(context.Context, string) (inbox.WebhookInfo, error) {
	return inbox.WebhookInfo{}, nil
}
func (b inboxPollBot) Updates(context.Context, string, int64) ([]json.RawMessage, error) {
	return b.updates, b.err
}
func TestInboxPollingOrdersSavesAndRespectsBackpressure(t *testing.T) {
	for _, tc := range []struct {
		name     string
		err      error
		saveErr  error
		code     string
		terminal bool
		delay    time.Duration
	}{
		{"success", nil, nil, "", false, 15 * time.Second}, {"throttled", &inbox.BotError{Code: 429, RetryAfter: 3 * time.Minute}, nil, "telegram_429", false, 3 * time.Minute}, {"revoked", &inbox.BotError{Code: 401}, nil, "telegram_401", true, time.Minute}, {"conflicting delivery mode", &inbox.BotError{Code: 409}, nil, "telegram_409", true, time.Minute}, {"database unavailable", nil, errors.New("database offline"), "storage_unavailable", false, time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &inboxPollStore{claim: &state.InboxPollClaim{InboxBotSecret: state.InboxBotSecret{ConnectionID: "conn"}}, saveErr: tc.saveErr}
			m := Maintainer{Inbox: store, Vault: inboxPollVault{}, InboxBot: inboxPollBot{updates: []json.RawMessage{json.RawMessage(`{"update_id":2}`), json.RawMessage(`{"update_id":1}`)}, err: tc.err}}
			e := m.pollInbox(t.Context())
			if (e != nil) != (tc.saveErr != nil) || store.finished != 1 || store.code != tc.code || store.terminal != tc.terminal || store.delay != tc.delay {
				t.Fatal(store, e)
			}
			if tc.err == nil && tc.saveErr == nil && (len(store.saved) != 2 || store.saved[0] != 1) {
				t.Fatal(store.saved)
			}
		})
	}
}
