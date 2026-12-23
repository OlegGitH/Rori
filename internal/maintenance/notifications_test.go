package maintenance

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/OlegGitH/Rori/internal/notify"
	"github.com/OlegGitH/Rori/internal/state"
)

type channelStore struct {
	channels  []state.NotificationChannel
	claimed   map[string]bool
	events    []state.ChannelEvent
	scannedTo int64
	scans     []int64
	delivered []int64
	statuses  []string
	failed    int
	deliverOK []bool
}

func (s *channelStore) DueNotificationChannels(context.Context) ([]state.NotificationChannel, error) {
	return s.channels, nil
}
func (s *channelStore) ClaimNotificationChannel(_ context.Context, id string) (int64, bool, error) {
	if s.claimed[id] {
		return 0, false, nil
	}
	return 40, true, nil
}
func (s *channelStore) PendingChannelEvents(_ context.Context, c state.NotificationChannel, _ int) ([]state.ChannelEvent, int64, error) {
	if c.CursorEventID != 40 {
		panic("the cursor must come from the claim")
	}
	return s.events, s.scannedTo, nil
}
func (s *channelStore) RecordChannelScan(_ context.Context, _ string, cursor int64) error {
	s.scans = append(s.scans, cursor)
	return nil
}
func (s *channelStore) RecordChannelDelivery(_ context.Context, _ string, cursor int64, ok bool, status string) error {
	s.deliverOK = append(s.deliverOK, ok)
	if ok {
		s.delivered = append(s.delivered, cursor)
	} else {
		s.failed++
	}
	s.statuses = append(s.statuses, status)
	return nil
}

type fakeNotifier struct {
	sent   []notify.Delivery
	status string
	err    error
}

func (n *fakeNotifier) Send(_ context.Context, d notify.Delivery) (string, error) {
	n.sent = append(n.sent, d)
	return n.status, n.err
}

type channelVault struct{}

func (channelVault) Seal(string, string, string) ([]byte, []byte, error) { return nil, nil, nil }
func (channelVault) Open(id, purpose string, ciphertext, _ []byte) (string, error) {
	if purpose != "notification" || id != "ch1" {
		return "", errors.New("wrong binding")
	}
	return "opened:" + string(ciphertext), nil
}
func (channelVault) Version() int { return 1 }

func newMaintainer(store *channelStore, notifier *fakeNotifier) *Maintainer {
	return &Maintainer{Notifications: store, Notifier: notifier, Vault: channelVault{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func TestNotificationDeliveryAdvancesTheCursorOnlyOnSuccess(t *testing.T) {
	events := []state.ChannelEvent{{ID: 41}, {ID: 47}}
	store := &channelStore{channels: []state.NotificationChannel{{ID: "ch1", Kind: "webhook", Ciphertext: []byte("sealed")}}, events: events}
	notifier := &fakeNotifier{status: "HTTP 200"}
	ctx := state.WithOrganization(context.Background(), "org1")
	if err := newMaintainer(store, notifier).notifyChannels(ctx); err != nil {
		t.Fatal(err)
	}
	if len(notifier.sent) != 1 || notifier.sent[0].Secret != "opened:sealed" || notifier.sent[0].OrganizationID != "org1" || len(notifier.sent[0].Events) != 2 ||
		len(store.delivered) != 1 || store.delivered[0] != 47 || store.statuses[0] != "HTTP 200" {
		t.Fatalf("sent=%+v store=%+v", notifier.sent, store)
	}

	store, notifier = &channelStore{channels: store.channels, events: events}, &fakeNotifier{status: "HTTP 502", err: errors.New("the destination answered HTTP 502")}
	if err := newMaintainer(store, notifier).notifyChannels(ctx); err != nil {
		t.Fatal(err)
	}
	if store.failed != 1 || len(store.delivered) != 0 || store.statuses[0] != "HTTP 502" {
		t.Fatalf("a failed delivery must keep the cursor: %+v", store)
	}
}

func TestNotificationQuietProjectsMoveForwardWithoutSending(t *testing.T) {
	store := &channelStore{channels: []state.NotificationChannel{{ID: "ch1", Kind: "email"}}, scannedTo: 900}
	notifier := &fakeNotifier{}
	if err := newMaintainer(store, notifier).notifyChannels(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(notifier.sent) != 0 || len(store.scans) != 1 || store.scans[0] != 900 {
		t.Fatalf("sent=%v scans=%v", notifier.sent, store.scans)
	}
}

func TestNotificationLeaseKeepsAnotherInstanceOut(t *testing.T) {
	store := &channelStore{channels: []state.NotificationChannel{{ID: "ch1"}}, claimed: map[string]bool{"ch1": true}, events: []state.ChannelEvent{{ID: 41}}}
	notifier := &fakeNotifier{}
	if err := newMaintainer(store, notifier).notifyChannels(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(notifier.sent) != 0 || len(store.statuses) != 0 || len(store.scans) != 0 {
		t.Fatalf("a channel leased elsewhere was processed: %+v", store)
	}
}

func TestNotificationSecretFailureBacksOffWithoutSending(t *testing.T) {
	store := &channelStore{channels: []state.NotificationChannel{{ID: "other", Kind: "telegram", Ciphertext: []byte("sealed")}}, events: []state.ChannelEvent{{ID: 41}}}
	notifier := &fakeNotifier{}
	if err := newMaintainer(store, notifier).notifyChannels(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(notifier.sent) != 0 || store.failed != 1 || store.statuses[0] != "secret unavailable" {
		t.Fatalf("sent=%v store=%+v", notifier.sent, store)
	}
	if err := (&Maintainer{}).notifyChannels(context.Background()); err != nil {
		t.Fatalf("an unconfigured maintainer must do nothing: %v", err)
	}
}
