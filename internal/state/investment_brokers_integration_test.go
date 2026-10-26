package state

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"paro/internal/broker"
	"testing"
	"time"
)

func TestIntegrationInvestmentBrokerIsolationRecoveryAndIdempotency(t *testing.T) {
	admin, app, ctx, other, p1, p2 := alienIntegration(t)
	id := ID()
	_, err := app.CreateCredential(ctx, id, CredentialInput{Provider: "broker-alpaca-paper", Label: "Private paper key", Ciphertext: []byte("sealed"), Nonce: []byte("nonce"), LastFour: "1234", KeyVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = app.CreateCredential(other, ID(), CredentialInput{Provider: "broker-alpaca-paper", Label: "Private paper key", Ciphertext: []byte("sealed"), Nonce: []byte("nonce"), LastFour: "1234", KeyVersion: 1}); err != nil {
		t.Fatal("tenant credential label collision", err)
	}
	in := BrokerConnection{Spec: broker.Spec{Provider: "alpaca", Environment: "paper"}, Label: "My account", CredentialID: id}
	c, err := app.CreateBrokerConnection(ctx, p1, "connection", in)
	if err != nil {
		t.Fatal(err)
	}
	repeated, err := app.CreateBrokerConnection(ctx, p1, "connection", in)
	if err != nil || repeated.ID != c.ID {
		t.Fatal("duplicate", err)
	}
	in.Label = "changed"
	if _, err = app.CreateBrokerConnection(ctx, p1, "connection", in); !errors.Is(err, ErrConflict) {
		t.Fatal("key conflict", err)
	}
	if _, err = app.BrokerConnection(other, p1, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign account", err)
	}
	if _, err = app.CreateBrokerConnection(other, p2, "foreign", in); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign key", err)
	}
	in.Environment = "live"
	if _, err = app.CreateBrokerConnection(ctx, p1, "wrong-env", in); !errors.Is(err, ErrInvalid) {
		t.Fatal("environment binding", err)
	}
	p := broker.Portfolio{Account: "••••1234", Currency: "USD", TotalValue: "100", AvailableCash: "10", Positions: []broker.Position{}}
	saved, err := app.SaveBrokerSync(ctx, p1, "snapshot", BrokerSync{ConnectionID: c.ID, CheckedAt: time.Now().UTC(), Status: "connected", Portfolio: &p})
	if err != nil {
		t.Fatal(err)
	}
	v, err := app.BrokerSyncDelivery(ctx, p1, c.ID, "snapshot")
	if err != nil || v.ID != saved.ID {
		t.Fatal("delivery", err)
	}
	if err = app.ReuseBrokerSync(ctx, p1, "cached-key", saved); err != nil {
		t.Fatal(err)
	}
	reused, err := app.BrokerSyncDelivery(ctx, p1, c.ID, "cached-key")
	if err != nil || reused.ID != saved.ID {
		t.Fatal("cached delivery reference", err)
	}
	if _, err = app.BrokerSyncDelivery(ctx, p1, "other-account", "snapshot"); !errors.Is(err, ErrConflict) {
		t.Fatal("foreign key conflict", err)
	}
	if _, err = app.SaveBrokerSync(ctx, p2, "bad", BrokerSync{ConnectionID: c.ID, CheckedAt: time.Now(), Status: "unavailable"}); !errors.Is(err, ErrNotFound) {
		t.Fatal("wrong project snapshot", err)
	}
	// Long sequences of failures must retain the last good observation.
	for i := 0; i < 102; i++ {
		_, err = app.SaveBrokerSync(ctx, p1, ID(), BrokerSync{ConnectionID: c.ID, CheckedAt: time.Now(), Status: "authentication_failed"})
		if err != nil {
			t.Fatal(err)
		}
	}
	reused, err = app.BrokerSyncDelivery(ctx, p1, c.ID, "cached-key")
	if err != nil || reused.ID != saved.ID {
		t.Fatal("cached key changed with later failures", err)
	}
	fresh, err := Open(t.Context(), app.Pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	c, err = fresh.BrokerConnection(ctx, p1, c.ID)
	if err != nil || c.Latest.Status != "authentication_failed" || c.LastGood.ID != saved.ID {
		t.Fatal("recovery", err)
	}
	c, err = app.DisconnectBroker(ctx, p1, c.ID, "disconnect")
	if err != nil || !c.Disconnected || c.LastGood.ID != saved.ID {
		t.Fatal("disconnect", err)
	}
	if _, err = app.SaveBrokerSync(ctx, p1, "blocked", BrokerSync{ConnectionID: c.ID, CheckedAt: time.Now(), Status: "connected", Portfolio: &p}); !errors.Is(err, ErrConflict) {
		t.Fatal("disconnected accepted", err)
	}
	metadata, err := app.CredentialMetadata(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var secretMeta struct{ Status string }
	json.Unmarshal(metadata, &secretMeta)
	if secretMeta.Status != "active" {
		t.Fatal("disconnect revoked shared key")
	}
	if _, err = app.RevokeCredential(ctx, id); err != nil {
		t.Fatal(err)
	}
	in = BrokerConnection{Spec: broker.Spec{Provider: "alpaca", Environment: "paper"}, Label: "My account", CredentialID: id}
	replay, err := app.CreateBrokerConnection(ctx, p1, "connection", in)
	if err != nil || replay.ID != c.ID || replay.CredentialStatus != "revoked" {
		t.Fatal("committed connection lost after revocation", err)
	}
	// A sync lock must not consume the only repository pool slot.
	cfg := app.Pool.Config()
	cfg.MaxConns = 1
	pool, e := pgxpool.NewWithConfig(t.Context(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	one := &Store{Pool: pool}
	lockCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if e = one.WithBrokerLock(lockCtx, c.ID, func() error { _, e := one.BrokerConnection(lockCtx, p1, c.ID); return e }); e != nil {
		t.Fatal("lock starved repository", e)
	}
	var count int
	if err = admin.Pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE record_id=$1 AND type='work.created'", c.ID).Scan(&count); err != nil || count != 1 {
		t.Fatal("duplicate audit", count, err)
	}
}
