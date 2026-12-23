package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/OlegGitH/Rori/internal/state"
)

type fakeWebRules struct {
	rules []state.EgressRule
	err   error
}

func (f fakeWebRules) CheckEgress(context.Context, string) error { return nil }
func (f fakeWebRules) EgressRules(context.Context) ([]state.EgressRule, error) {
	return f.rules, f.err
}

func TestWebReadModes(t *testing.T) {
	env := func(mode string) environmentLookup {
		return func(key string) string {
			if key == "RORI_WEB_READ" {
				return mode
			}
			return ""
		}
	}
	rules := fakeWebRules{rules: []state.EgressRule{{Host: "docs.example.com"}, {Host: "*.wikipedia.org"}}}
	if _, err := newWebReader(rules, env("everything")); err == nil {
		t.Fatal("unknown mode accepted")
	}
	if reader, err := newWebReader(rules, env("off")); err != nil || reader != nil {
		t.Fatal(reader, err)
	}
	if reader, err := newWebReader(rules, env("open")); err != nil || reader == nil || reader.Allow != nil || reader.AllowHTTP {
		t.Fatal(reader, err)
	}
	reader, err := newWebReader(rules, env("")) // the default is the allowlist
	if err != nil || reader == nil || reader.Allow == nil || reader.AllowHTTP {
		t.Fatal(reader, err)
	}
	for host, want := range map[string]bool{"docs.example.com": true, "en.wikipedia.org": true, "example.com": false, "attacker.test": false} {
		if err := reader.Allow(context.Background(), host); (err == nil) != want {
			t.Fatal(host, err)
		}
	}
	if err := reader.Allow(context.Background(), "attacker.test"); !strings.Contains(err.Error(), "network rules") {
		t.Fatal(err)
	}
	failing, _ := newWebReader(fakeWebRules{err: errors.New("database down")}, env("allowlist"))
	if err := failing.Allow(context.Background(), "docs.example.com"); err == nil || strings.Contains(err.Error(), "database") {
		t.Fatal("a rules failure must refuse the read without leaking details", err)
	}
}
