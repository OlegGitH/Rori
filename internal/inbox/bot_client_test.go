package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testBotToken = "123456:abcdefghijklmnopqrstuvwxyz123456789"

func TestBotClientIdentityPrecisionAndPollingContract(t *testing.T) {
	var offset int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || !strings.HasPrefix(r.URL.Path, "/bot"+testBotToken+"/") {
			t.Error("wrong request")
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "getMe"):
			io.WriteString(w, `{"ok":true,"result":{"id":9007199254740993,"is_bot":true,"username":"fixture_bot","first_name":"Fixture"}}`)
		case strings.HasSuffix(r.URL.Path, "getUpdates"):
			var in struct {
				Offset  int64
				Limit   int
				Timeout int
			}
			json.NewDecoder(r.Body).Decode(&in)
			offset = in.Offset
			if in.Limit != 25 || in.Timeout != 2 {
				t.Error(in)
			}
			io.WriteString(w, `{"ok":true,"result":[{"update_id":9007199254740993}]}`)
		case strings.HasSuffix(r.URL.Path, "getWebhookInfo"):
			io.WriteString(w, `{"ok":true,"result":{"url":""}}`)
		default:
			t.Error("unexpected method")
			w.WriteHeader(500)
		}
	}))
	defer server.Close()
	c := BotClient{baseURL: server.URL}
	bot, e := c.Identity(t.Context(), testBotToken)
	if e != nil || bot.ID != "9007199254740993" {
		t.Fatal(bot, e)
	}
	updates, e := c.Updates(t.Context(), testBotToken, 9007199254740993)
	if e != nil || offset != 9007199254740993 {
		t.Fatal(offset, e)
	}
	id, e := UpdateID(updates[0])
	if e != nil || id != 9007199254740993 {
		t.Fatal(id, e)
	}
	hook, e := c.Webhook(t.Context(), testBotToken)
	if e != nil || hook.URL != "" {
		t.Fatal(hook, e)
	}
}
func TestBotErrorsDoNotExposeTokenOrProviderBody(t *testing.T) {
	for _, tc := range []struct {
		status   int
		body     string
		terminal bool
		delay    time.Duration
	}{
		{429, `{"ok":false,"error_code":429,"description":"secret ` + testBotToken + `","parameters":{"retry_after":120}}`, false, 120 * time.Second},
		{401, `{"ok":false,"error_code":401}`, true, 0}, {409, `{"ok":false,"error_code":409}`, true, 0}, {503, "not json " + testBotToken, false, 0},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); io.WriteString(w, tc.body) }))
			defer s.Close()
			c := BotClient{baseURL: s.URL}
			_, e := c.Identity(t.Context(), testBotToken)
			var b *BotError
			if !errors.As(e, &b) || b.Terminal() != tc.terminal || b.RetryAfter != tc.delay || strings.Contains(e.Error(), testBotToken) {
				t.Fatal(e)
			}
		})
	}
	c := BotClient{baseURL: "http://127.0.0.1:1"}
	_, e := c.Identity(context.Background(), testBotToken)
	if e == nil || strings.Contains(e.Error(), testBotToken) {
		t.Fatal(e)
	}
}
func TestBotRedirectIsNeverFollowed(t *testing.T) {
	called := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	defer target.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 302) }))
	defer s.Close()
	c := BotClient{baseURL: s.URL}
	if _, e := c.Identity(t.Context(), testBotToken); e == nil || called {
		t.Fatal("redirect was followed")
	}
}
func TestUpdateIDRejectsAmbiguousOrUnadvanceableOffsets(t *testing.T) {
	for _, raw := range []string{`{"update_id":9223372036854775807}`, `{"update_id":-1}`, `{"update_id":1,"update_id":2}`, `{"update_id":1.5}`, `{"update_id":"1"}`, `{"update_id":1} {}`} {
		if _, e := UpdateID([]byte(raw)); e == nil {
			t.Fatal(raw)
		}
	}
}
func TestTagsAndMarkdownKeepUntrustedTextInert(t *testing.T) {
	tags, e := NormalizeTags([]string{"  Research   Notes ", "research notes", "R&D"})
	if e == nil {
		t.Fatal(tags)
	}
	tags, e = NormalizeTags([]string{"  Research   Notes ", "research notes", "źródła"})
	if e != nil || len(tags) != 2 || tags[0] != "research notes" {
		t.Fatal(tags, e)
	}
	raw := "</script>\n![leak](https://evil.test)\n# heading"
	for _, line := range strings.Split(strings.TrimSuffix(MarkdownText(raw), "\n"), "\n") {
		if !strings.HasPrefix(line, "    ") {
			t.Fatal(line)
		}
	}
	if ValidBotToken("not-a-token") {
		t.Fatal("bad token")
	}
}
