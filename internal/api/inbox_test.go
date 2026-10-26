package api

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"paro/internal/state"
)

func TestInboxSetupAuthorityAndBodyBoundary(t *testing.T) {
	for _, role := range []string{"admin", "operator", "viewer"} {
		r := httptest.NewRequest("POST", "http://localhost/v1/projects/p/inbox/connections", nil)
		p := principalFor(state.User{ID: "test", Role: role}, "personal_token", "test")
		r = r.WithContext(context.WithValue(r.Context(), principalKey{}, p))
		w := httptest.NewRecorder()
		if inboxAdmin(w, r) != (role == "admin") {
			t.Fatal("setup authority", role)
		}
		read := httptest.NewRequest("GET", "http://localhost/v1/projects/p/inbox", nil)
		if !authorized(p, read) {
			t.Fatal("read denied", role)
		}
	}
	for _, tc := range []struct {
		kind, body string
		status     int
	}{{"text/plain", "{}", 415}, {"application/json", strings.Repeat(" ", 1<<20+1), 413}} {
		r := httptest.NewRequest("POST", "http://localhost", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", tc.kind)
		w := httptest.NewRecorder()
		if _, ok := inboxBody(w, r); ok || w.Code != tc.status {
			t.Fatal("body boundary", w.Code)
		}
	}
}
func TestIntegrationInboxHTTPAdmissionSecretsAndStatus(t *testing.T) {
	server, owner := integrationServer(t)
	status, p := call(t, server.URL, owner, "POST", "/v1/projects", map[string]string{"title": "Inbox HTTP fixture"}, nil)
	if status != 201 {
		t.Fatal(status, p)
	}
	base := "/v1/projects/" + p["id"].(string) + "/inbox"
	status, created := call(t, server.URL, owner, "POST", base+"/connections", map[string]any{"name": "Manual acceptance source", "policy": map[string]any{"allowed_users": []string{"42"}, "allowed_chats": []string{"42"}}, "operation_key": state.ID()}, nil)
	if status != 201 {
		t.Fatal(status, created)
	}
	c := created["connection"].(map[string]any)
	secret := created["webhook_secret"].(string)
	connection := c["id"].(string)
	if c["secret_hash"] != nil || c["transport_status"] != "unverified" {
		t.Fatal("secret/status leak", c)
	}
	raw := map[string]any{"update_id": int64(123), "message": map[string]any{"message_id": int64(1), "date": int64(1700000000), "from": map[string]any{"id": int64(42)}, "chat": map[string]any{"id": int64(42), "type": "private"}, "text": "Webhook fixture—not a real Telegram delivery"}}
	webhook := "/v1/telegram/inbox/" + connection + "/webhook"
	status, _ = call(t, server.URL, "", "POST", webhook, raw, nil)
	if status != 401 {
		t.Fatal("no secret admitted", status)
	}
	status, receipt := call(t, server.URL, "", "POST", webhook, raw, map[string]string{"X-Telegram-Bot-Api-Secret-Token": secret})
	if status != 200 {
		t.Fatal(status, receipt)
	}
	status, replay := call(t, server.URL, "", "POST", webhook, raw, map[string]string{"X-Telegram-Bot-Api-Secret-Token": secret})
	if status != 200 || replay["duplicate"] != true || replay["item_id"] != receipt["item_id"] {
		t.Fatal("duplicate", status, replay)
	}
	status, board := call(t, server.URL, owner, "GET", base, nil, nil)
	if status != 200 || board["classification_status"] != "not_implemented" || board["pending_count"] != float64(1) {
		t.Fatal(status, board)
	}
	status, detail := call(t, server.URL, owner, "GET", base+"/items/"+receipt["item_id"].(string), nil, nil)
	if status != 200 || detail["item"].(map[string]any)["status"] != "pending_classification" {
		t.Fatal(status, detail)
	}
	// Bot contents cannot smuggle a caller-selected tenant into repository scope.
	status, _ = call(t, server.URL, "", "GET", base, nil, nil)
	if status != 401 {
		t.Fatal("anonymous read", status)
	}
	encoded := bytes.NewBufferString(`{"status":"disabled"}`)
	req, _ := http.NewRequest("PATCH", server.URL+base+"/connections/"+connection, encoded)
	req.Header.Set("Authorization", "Bearer "+owner)
	req.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 204 {
		t.Fatal(response.StatusCode)
	}
	status, _ = call(t, server.URL, "", "POST", webhook, raw, map[string]string{"X-Telegram-Bot-Api-Secret-Token": secret})
	if status != 401 {
		t.Fatal("disabled admission", status)
	}
}
