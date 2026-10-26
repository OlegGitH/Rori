package state

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func cursorFor(t *testing.T, c historyCursor) string {
	t.Helper()
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}
func TestHistoryCursorScopeAndValidation(t *testing.T) {
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	f := Filter{Query: "search", ProjectID: "p"}
	valid := historyCursor{Version: 1, Organization: "org", Resource: "projects", Filter: historyFingerprint(f), AsOf: now, Created: now.Add(-time.Hour), ID: "opaque"}
	if _, err := decodeHistoryCursor(cursorFor(t, valid), "org", "projects", f); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name          string
		raw           string
		org, resource string
		filter        Filter
		want          error
	}{
		{"org", cursorFor(t, valid), "another", "projects", f, ErrNotFound},
		{"resource", cursorFor(t, valid), "org", "runs", f, ErrInvalid},
		{"filter", cursorFor(t, valid), "org", "projects", Filter{Query: "different"}, ErrInvalid},
		{"malformed", "!!!", "org", "projects", f, ErrInvalid},
		{"large", strings.Repeat("a", 4097), "org", "projects", f, ErrInvalid},
		{"unknown fields", base64.RawURLEncoding.EncodeToString([]byte(`{"unknown":true}`)), "org", "projects", f, ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeHistoryCursor(tc.raw, tc.org, tc.resource, tc.filter)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v want %v", err, tc.want)
			}
		})
	}
	for _, id := range []string{"-1", "not-an-id", "9223372036854775808"} {
		c := valid
		c.Resource = "events"
		c.ID = id
		if _, err := decodeHistoryCursor(cursorFor(t, c), "org", "events", f); !errors.Is(err, ErrInvalid) {
			t.Fatal("invalid numeric event cursor", err)
		}
	}
	c := valid
	c.Created = c.AsOf.Add(time.Second)
	if _, err := decodeHistoryCursor(cursorFor(t, c), "org", "projects", f); !errors.Is(err, ErrInvalid) {
		t.Fatal("position newer than boundary")
	}
}
func FuzzHistoryCursor(f *testing.F) {
	f.Add("!")
	f.Add(base64.RawURLEncoding.EncodeToString([]byte(`{"v":1}`)))
	f.Fuzz(func(t *testing.T, value string) { _, _ = decodeHistoryCursor(value, "org", "events", Filter{}) })
}
