package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"paro/internal/inbox"
	"paro/internal/state"
	"paro/internal/vault"
	"strconv"
	"strings"
	"testing"
	"time"
)

type inboxAPIBot struct {
	hook string
	id   string
}

func (b *inboxAPIBot) Identity(context.Context, string) (inbox.BotInfo, error) {
	return inbox.BotInfo{ID: b.id, Username: "fixture_bot"}, nil
}
func (b *inboxAPIBot) Webhook(context.Context, string) (inbox.WebhookInfo, error) {
	return inbox.WebhookInfo{URL: b.hook}, nil
}
func (*inboxAPIBot) Updates(context.Context, string, int64) ([]json.RawMessage, error) {
	return nil, nil
}
func TestInboxPilotHumanBoundary(t *testing.T) {
	for _, method := range []string{"personal_token", "bootstrap_token", "workos_session", "service_token", "alien_token", "collector_token"} {
		r := httptest.NewRequest("POST", "/", nil)
		p := principalFor(state.User{Role: "admin"}, method, "c")
		r = r.WithContext(context.WithValue(r.Context(), principalKey{}, p))
		w := httptest.NewRecorder()
		got := inboxHuman(w, r)
		want := method == "personal_token" || method == "bootstrap_token" || method == "workos_session"
		if got != want {
			t.Fatal(method, got)
		}
	}
}
func TestIntegrationInboxPilotBotHTTPSecretAndExplicitEnable(t *testing.T) {
	bot := &inboxAPIBot{hook: "https://existing.example.test/private", id: strconv.FormatInt(time.Now().UnixNano(), 10)}
	cipher, e := vault.New(make([]byte, 32))
	if e != nil {
		t.Fatal(e)
	}
	var configured *Server
	server, owner := applicationRoleServer(t, func(s *Server) { s.InboxBot = bot; s.Vault = cipher; configured = s })
	status, p := call(t, server.URL, owner, "POST", "/v1/projects", map[string]string{"title": "Inbox bot HTTP fixture"}, nil)
	if status != 201 {
		t.Fatal(status, p)
	}
	base := "/v1/projects/" + p["id"].(string) + "/inbox"
	status, c := call(t, server.URL, owner, "POST", base+"/connections", map[string]any{"name": "Permitted source", "policy": map[string]any{"allowed_users": []string{"42"}, "allowed_chats": []string{"42"}}, "operation_key": state.ID()}, nil)
	if status != 201 {
		t.Fatal(status, c)
	}
	path := base + "/connections/" + c["connection"].(map[string]any)["id"].(string) + "/bot"
	token := "123456:abcdefghijklmnopqrstuvwxyz123456789"
	status, r := call(t, server.URL, owner, "POST", path, map[string]string{"token": token}, nil)
	raw, _ := json.Marshal(r)
	if status != 200 || strings.Contains(string(raw), token) || strings.Contains(string(raw), "ciphertext") {
		t.Fatal(status, r)
	}
	revision := int(r["bot"].(map[string]any)["revision"].(float64))
	status, r = call(t, server.URL, owner, "POST", path+"/test", map[string]string{}, nil)
	if status != 200 || r["polling_available"] != false || strings.Contains(string(inboxTestJSON(r)), bot.hook) {
		t.Fatal(status, r)
	}
	status, r = call(t, server.URL, owner, "PUT", path, map[string]any{"enabled": true, "expected_revision": revision}, nil)
	if status != http.StatusConflict {
		t.Fatal("existing webhook overridden", status, r)
	}
	bot.hook = ""
	status, r = call(t, server.URL, owner, "PUT", path, map[string]any{"enabled": true, "expected_revision": revision}, nil)
	if status != 200 {
		t.Fatal(status, r)
	}
	revision = int(r["bot"].(map[string]any)["revision"].(float64))
	configured.Vault = nil // stopping intake must work even when decryption is unavailable.
	status, r = call(t, server.URL, owner, "PUT", path, map[string]any{"enabled": false, "expected_revision": revision}, nil)
	if status != 200 {
		t.Fatal(status, r)
	}
}
func inboxTestJSON(v any) []byte { r, _ := json.Marshal(v); return r }
