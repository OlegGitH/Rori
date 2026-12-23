package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/maintenance"
	"github.com/OlegGitH/Rori/internal/notify"
	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/webhook"
)

func TestNotificationChannelRoleMatrix(t *testing.T) {
	for _, role := range []string{"admin", "operator", "viewer"} {
		p := principalFor(state.User{Role: role}, "personal_token", "test")
		for _, c := range []struct{ method, path string }{
			{"GET", "/v1/projects/p/notification-channels"},
			{"POST", "/v1/projects/p/notification-channels"},
			{"PATCH", "/v1/projects/p/notification-channels/c"},
			{"DELETE", "/v1/projects/p/notification-channels/c"},
			{"POST", "/v1/projects/p/notification-channels/c/test"},
		} {
			want := c.method == "GET" || role == "admin"
			if authorized(p, httptest.NewRequest(c.method, c.path, nil)) != want {
				t.Errorf("%s %s %s: want %v", role, c.method, c.path, want)
			}
		}
	}
	readOnly := principalFor(state.User{Role: "admin", Scopes: []string{"read"}}, "personal_token", "test")
	if authorized(readOnly, httptest.NewRequest("POST", "/v1/projects/p/notification-channels", nil)) {
		t.Fatal("a read-scoped administrator created a channel")
	}
	guest := principal{AuthMethod: "alien_token", Permissions: []string{"alien:tasks"}}
	if authorized(guest, httptest.NewRequest("GET", "/v1/projects/p/notification-channels", nil)) {
		t.Fatal("an external agent listed channels")
	}
}

type captured struct {
	path, signature, timestamp, apiKey, idempotency string
	body                                            []byte
}

// receiver stands in for the webhook, API and Telegram destinations.
type receiver struct {
	*httptest.Server
	mu       sync.Mutex
	requests []captured
	status   int
}

func newReceiver(t *testing.T) *receiver {
	r := &receiver{status: http.StatusOK}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		defer r.mu.Unlock()
		r.requests = append(r.requests, captured{req.URL.Path, req.Header.Get("Rori-Signature"), req.Header.Get("Rori-Timestamp"), req.Header.Get("X-Api-Key"), req.Header.Get("Idempotency-Key"), body})
		if strings.HasSuffix(req.URL.Path, "/sendMessage") {
			w.Write([]byte(`{"ok":true}`))
			return
		}
		w.WriteHeader(r.status)
	}))
	t.Cleanup(r.Close)
	return r
}

func (r *receiver) take(path string) []captured {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out, rest []captured
	for _, c := range r.requests {
		if c.path == path || (path == "telegram" && strings.HasSuffix(c.path, "/sendMessage")) {
			out = append(out, c)
		} else {
			rest = append(rest, c)
		}
	}
	r.requests = rest
	return out
}

func TestIntegrationProjectNotificationChannels(t *testing.T) {
	destination := newReceiver(t)
	var app *Server
	server, token := integrationServer(t, func(s *Server) {
		app = s
		s.Notifier = &notify.Sender{HTTP: &http.Client{Timeout: 5 * time.Second}, Checker: s.Store, EgressOptions: egress.Options{LocalEndpoints: []string{destination.URL}}, TelegramURL: destination.URL}
	})
	status, project := call(t, server.URL, token, "POST", "/v1/projects", map[string]string{"title": "Notified project"}, nil)
	if status != 201 {
		t.Fatal(status, project)
	}
	projectID, base := project["id"].(string), "/v1/projects/"+project["id"].(string)+"/notification-channels"

	// Only an administrator may change channels; anyone may read them.
	_, operator := call(t, server.URL, token, "POST", "/v1/users", map[string]string{"name": "Channel operator", "email": state.ID() + "@example.test", "role": "operator"}, nil)
	_, operatorToken := call(t, server.URL, token, "POST", "/v1/users/"+operator["id"].(string)+"/tokens", map[string]string{"name": "fixture"}, nil)
	body := map[string]any{"kind": "webhook", "name": "Ops hook", "config": map[string]string{"url": destination.URL + "/hook"}}
	if status, _ = call(t, server.URL, operatorToken["token"].(string), "POST", base, body, nil); status != 403 {
		t.Fatalf("operator create = %d", status)
	}
	status, listed := call(t, server.URL, operatorToken["token"].(string), "GET", base, nil, nil)
	kinds, _ := json.Marshal(listed["kinds"])
	if status != 200 || string(kinds) != `["telegram","webhook","api_call"]` {
		t.Fatalf("operator list = %d kinds=%s (email must be absent without a mail server)", status, kinds)
	}

	// Invalid channels are refused with a reason.
	telegramToken := "123456789:" + strings.Repeat("T", 35)
	for name, bad := range map[string]map[string]any{
		"email without a mail server": {"kind": "email", "name": "Mail", "config": map[string]any{"recipients": []string{"ops@example.com"}}},
		"http webhook":                {"kind": "webhook", "name": "Hook", "config": map[string]string{"url": "http://hooks.example.com/x"}},
		"webhook with secret":         {"kind": "webhook", "name": "Hook", "config": map[string]string{"url": destination.URL + "/x"}, "secret": "mine"},
		"telegram bad token":          {"kind": "telegram", "name": "Chat", "config": map[string]string{"chat_id": "42"}, "secret": "nope"},
		"api header without secret":   {"kind": "api_call", "name": "API", "config": map[string]string{"url": destination.URL + "/x", "header_name": "X-Api-Key"}},
		"no categories":               {"kind": "webhook", "name": "Hook", "config": map[string]string{"url": destination.URL + "/x"}, "categories": []string{}},
		"unknown category":            {"kind": "webhook", "name": "Hook", "config": map[string]string{"url": destination.URL + "/x"}, "categories": []string{"everything"}},
		"blank name":                  {"kind": "webhook", "name": " ", "config": map[string]string{"url": destination.URL + "/x"}},
		"unknown kind":                {"kind": "sms", "name": "Phone", "config": map[string]string{}},
	} {
		if status, _ = call(t, server.URL, token, "POST", base, bad, nil); status != 400 {
			t.Errorf("%s: status %d", name, status)
		}
	}
	if status, _ = call(t, server.URL, token, "POST", "/v1/projects/missing/notification-channels", body, nil); status != 404 {
		t.Errorf("unknown project = %d", status)
	}

	// Create one channel of each reachable kind. A channel listens to the
	// categories it asks for; the API call keeps the defaults, which exclude tasks.
	status, hook := call(t, server.URL, token, "POST", base, map[string]any{"kind": "webhook", "name": "Ops hook", "config": map[string]string{"url": destination.URL + "/hook"}, "categories": []string{"tasks"}}, nil)
	if status != 201 {
		t.Fatal(status, hook)
	}
	secret, hookChannel := hook["secret"].(string), hook["channel"].(map[string]any)
	if !strings.HasPrefix(secret, "whsec_") || hookChannel["has_secret"] != true || hookChannel["min_interval_seconds"] != float64(0) {
		t.Fatalf("webhook channel = %v secret=%q", hookChannel, secret)
	}
	status, chat := call(t, server.URL, token, "POST", base, map[string]any{"kind": "telegram", "name": "Team chat", "config": map[string]string{"chat_id": "-100123"}, "secret": telegramToken, "categories": []string{"tasks", "attention"}, "min_interval_seconds": 0}, nil)
	status2, quiet := call(t, server.URL, token, "POST", base, map[string]any{"kind": "api_call", "name": "Pager", "config": map[string]string{"url": destination.URL + "/alerts", "header_name": "X-Api-Key"}, "secret": "key-123"}, nil)
	if status != 201 || status2 != 201 {
		t.Fatal(status, chat, status2, quiet)
	}
	chatID, hookID, quietID := chat["channel"].(map[string]any)["id"].(string), hookChannel["id"].(string), quiet["channel"].(map[string]any)["id"].(string)
	_, listed = call(t, server.URL, token, "GET", base, nil, nil)
	encoded, _ := json.Marshal(listed)
	for _, leaked := range []string{secret, telegramToken, "key-123", "ciphertext", "nonce"} {
		if strings.Contains(string(encoded), leaked) {
			t.Fatalf("the channel list exposed %q: %s", leaked, encoded)
		}
	}
	if len(listed["channels"].([]any)) != 3 {
		t.Fatalf("channels = %s", encoded)
	}

	// A test message reaches the destination, signed, without moving the cursor.
	status, tested := call(t, server.URL, token, "POST", base+"/"+hookID+"/test", nil, nil)
	sent := destination.take("/hook")
	if status != 200 || tested["ok"] != true || len(sent) != 1 || !bytes.Contains(sent[0].body, []byte(`"test":true`)) {
		t.Fatalf("test = %d %v requests=%d", status, tested, len(sent))
	}
	timestamp, _ := strconv.ParseInt(sent[0].timestamp, 10, 64)
	if sent[0].signature != webhook.Sign(secret, timestamp, sent[0].body) {
		t.Fatal("the test message was not signed with the channel secret")
	}

	// The history suite seeds events with timestamp-sized IDs, far above any real
	// one. Anchor the cursors below that range so this test does not depend on
	// the order the suites ran in.
	if _, err := app.Store.Pool.Exec(t.Context(), "UPDATE project_notification_channels SET cursor_event_id=(SELECT COALESCE(max(id),0) FROM events WHERE id<1000000000000000) WHERE project_id=$1", projectID); err != nil {
		t.Fatal(err)
	}

	// New project events are delivered once to the channels that listen to them.
	maintainer := &maintenance.Maintainer{Store: app.Store, Vault: app.Vault, Notifications: app.Store, Notifier: app.Notifier, Log: app.Log}
	if maintainer.Log == nil {
		maintainer.Log = nopLogger()
	}
	tick := func() {
		t.Helper()
		if err := maintainer.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	if len(destination.take("/hook")) != 0 {
		t.Fatal("history was replayed to a new channel")
	}
	workInput := func(title string) state.WorkInput {
		return state.WorkInput{Kind: "task", Title: title, ProjectID: projectID, Brief: state.WorkBrief{Outcome: "Check the notification", Criteria: []string{"A message arrives"}, Deliverable: "Test report", Priority: "normal", Sensitivity: "internal", Uncertainty: "report_blockers"}}
	}
	if status, w := call(t, server.URL, token, "POST", "/v1/work-items", workInput("First task"), map[string]string{"Idempotency-Key": state.ID()}); status != 201 {
		t.Fatal(status, w)
	}
	tick()
	delivered := destination.take("/hook")
	if len(delivered) != 1 || delivered[0].idempotency == "" {
		_, listed = call(t, server.URL, token, "GET", base, nil, nil)
		t.Fatalf("webhook deliveries = %d; channel = %v", len(delivered), findChannel(listed, hookID))
	}
	var payload notify.Payload
	if err := json.Unmarshal(delivered[0].body, &payload); err != nil || payload.Project.ID != projectID || len(payload.Events) != 1 || payload.Events[0].Type != "work.created" || payload.Events[0].Category != "tasks" || payload.Channel.ID != hookID {
		t.Fatalf("payload = %s %v", delivered[0].body, err)
	}
	if chats := destination.take("telegram"); len(chats) != 1 || !strings.Contains(string(chats[0].body), "First task") {
		t.Fatalf("telegram deliveries = %v", chats)
	}
	if len(destination.take("/alerts")) != 0 {
		t.Fatal("a channel received a category it did not choose")
	}
	tick()
	if len(destination.take("/hook")) != 0 || len(destination.take("telegram")) != 0 {
		t.Fatal("an event was delivered twice")
	}

	// A failing destination keeps its cursor, backs off, and recovers.
	destination.status = http.StatusInternalServerError
	call(t, server.URL, token, "POST", "/v1/work-items", workInput("Second task"), map[string]string{"Idempotency-Key": state.ID()})
	tick()
	if len(destination.take("/hook")) != 1 {
		t.Fatal("the failing delivery was not attempted")
	}
	_, listed = call(t, server.URL, token, "GET", base, nil, nil)
	failing := findChannel(listed, hookID)
	if failing["last_status"] != "HTTP 500" || failing["consecutive_failures"] != float64(1) || failing["next_attempt_at"] == nil {
		t.Fatalf("failing channel = %v", failing)
	}
	tick()
	if len(destination.take("/hook")) != 0 {
		t.Fatal("a backed-off channel was retried at once")
	}
	destination.status = http.StatusOK
	if _, err := app.Store.Pool.Exec(t.Context(), "UPDATE project_notification_channels SET next_attempt_at=NULL WHERE id=$1", hookID); err != nil {
		t.Fatal(err)
	}
	tick()
	retried := destination.take("/hook")
	if len(retried) != 1 || !bytes.Contains(retried[0].body, []byte("work.created")) {
		t.Fatalf("recovery deliveries = %d", len(retried))
	}
	_, listed = call(t, server.URL, token, "GET", base, nil, nil)
	if recovered := findChannel(listed, hookID); recovered["consecutive_failures"] != float64(0) || recovered["last_status"] != "HTTP 200" {
		t.Fatalf("recovered channel = %v", recovered)
	}

	// Pausing stops delivery; changing categories takes effect; removal is final.
	if status, _ = call(t, server.URL, token, "PATCH", base+"/"+hookID, map[string]any{"status": "paused"}, nil); status != 200 {
		t.Fatal(status)
	}
	call(t, server.URL, token, "POST", "/v1/work-items", workInput("Third task"), map[string]string{"Idempotency-Key": state.ID()})
	destination.take("telegram")
	tick()
	if len(destination.take("/hook")) != 0 {
		t.Fatal("a paused channel delivered")
	}
	if status, _ = call(t, server.URL, token, "PATCH", base+"/"+quietID, map[string]any{"categories": []string{"tasks"}, "name": "Pager (tasks)"}, nil); status != 200 {
		t.Fatal(status)
	}
	if status, _ = call(t, server.URL, token, "PATCH", base+"/"+hookID, map[string]any{"categories": []string{}}, nil); status != 400 {
		t.Fatalf("empty categories = %d", status)
	}
	if status, _ = call(t, server.URL, token, "DELETE", base+"/"+chatID, nil, nil); status != 200 {
		t.Fatal(status)
	}
	if status, _ = call(t, server.URL, token, "DELETE", base+"/"+chatID, nil, nil); status != 404 {
		t.Fatalf("second delete = %d", status)
	}
	_, listed = call(t, server.URL, token, "GET", base, nil, nil)
	if len(listed["channels"].([]any)) != 2 {
		t.Fatalf("channels after delete = %v", listed["channels"])
	}
	var sealed int
	if err := app.Store.Pool.QueryRow(t.Context(), "SELECT count(*) FROM project_notification_channels WHERE id=$1", chatID).Scan(&sealed); err != nil || sealed != 0 {
		t.Fatalf("the deleted channel (and its sealed token) still exists: %d %v", sealed, err)
	}
}

func findChannel(listed map[string]any, id string) map[string]any {
	for _, c := range listed["channels"].([]any) {
		if channel := c.(map[string]any); channel["id"] == id {
			return channel
		}
	}
	panic(fmt.Sprintf("channel %s not listed", id))
}

func nopLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
