package notify

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/webhook"
)

func allow(context.Context, string) error { return nil }

func channel(kind, config string) state.NotificationChannel {
	return state.NotificationChannel{ID: "ch1", Ref: "NCH-001", ProjectID: "p1", ProjectRef: "PRJ-003", ProjectTitle: "Billing\nsystem", Kind: kind, Name: "Ops", Config: json.RawMessage(config)}
}

var sampleEvents = []state.ChannelEvent{
	{ID: 41, Type: "approval.requested", Category: "approvals", Outcome: "requested", Actor: "agent:JOB-4", CreatedAt: time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC), JobRef: "JOB-4"},
	{ID: 44, Type: "run.failed", Category: "attention", Outcome: "failed", CreatedAt: time.Date(2026, 11, 11, 9, 5, 0, 0, time.UTC), WorkRef: "WRK-9", WorkTitle: "Refund\r\nBcc: x@evil.test"},
}

func TestParseConfigAcceptsOnlyWhatAKindUses(t *testing.T) {
	good := map[string]string{
		"email":    `{"recipients":["ops@example.com","OPS@example.com","dev@example.org"]}`,
		"telegram": `{"chat_id":"-1001234567890"}`,
		"webhook":  `{"url":"https://hooks.example.com/rori"}`,
		"api_call": `{"url":"https://api.example.com/v1/alerts","method":"put","header_name":"X-Api-Key"}`,
	}
	for kind, raw := range good {
		if _, err := ParseConfig(kind, json.RawMessage(raw)); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
	}
	if c, _ := ParseConfig("email", json.RawMessage(good["email"])); len(c.Recipients) != 2 {
		t.Errorf("duplicate recipients were kept: %v", c.Recipients)
	}
	if c, _ := ParseConfig("api_call", json.RawMessage(good["api_call"])); c.Method != "PUT" {
		t.Errorf("method = %q", c.Method)
	}
	bad := map[string][]string{
		"email": {`{"recipients":[]}`, `{"recipients":["Eve <eve@example.com>"]}`, `{"recipients":["a@example.com\r\nBcc: b@example.com"]}`, `{"recipients":["nodomain"]}`,
			`{"recipients":["a@b.co","c@b.co","d@b.co","e@b.co","f@b.co","g@b.co"]}`, `{"recipients":["a@example.com"],"url":"https://x.example"}`},
		"telegram": {`{"chat_id":"abc"}`, `{"chat_id":"@ab"}`, `{}`},
		"webhook":  {`{"url":"http://hooks.example.com/x"}`, `{"url":"https://user:pw@hooks.example.com/x"}`, `{"url":"https://hooks.example.com/x#frag"}`, `{"url":"ftp://x.example"}`, `{"url":""}`, `{"url":"https://h.example","method":"GET"}`},
		"api_call": {`{"url":"https://a.example","method":"DELETE"}`, `{"url":"https://a.example","header_name":"Host"}`, `{"url":"https://a.example","header_name":"X Bad"}`, `{"url":"https://a.example","header_name":"Idempotency-Key"}`, `{"url":"https://a.example","extra":1}`},
		"sms":      {`{}`},
	}
	for kind, list := range bad {
		for _, raw := range list {
			if _, err := ParseConfig(kind, json.RawMessage(raw)); err == nil {
				t.Errorf("%s accepted %s", kind, raw)
			}
		}
	}
	if _, err := ParseConfig("webhook", json.RawMessage(`{"url":"http://127.0.0.1:8080/x"}`)); err != nil {
		t.Errorf("local http was refused: %v", err)
	}
}

func TestValidateSecret(t *testing.T) {
	token := "123456789:" + strings.Repeat("A", 35)
	api := Config{HeaderName: "Authorization"}
	for name, c := range map[string]struct {
		kind, secret string
		config       Config
		ok           bool
	}{
		"telegram token":      {"telegram", token, Config{}, true},
		"telegram bad":        {"telegram", "not-a-token", Config{}, false},
		"telegram none":       {"telegram", "", Config{}, false},
		"api with header":     {"api_call", "Bearer abc", api, true},
		"api header no value": {"api_call", "", api, false},
		"api value no header": {"api_call", "abc", Config{}, false},
		"api neither":         {"api_call", "", Config{}, true},
		"api injection":       {"api_call", "abc\r\nX-Evil: 1", api, false},
		"webhook given":       {"webhook", "mine", Config{}, false},
		"email given":         {"email", "x", Config{}, false},
		"email none":          {"email", "", Config{}, true},
	} {
		if err := ValidateSecret(c.kind, c.config, c.secret); (err == nil) != c.ok {
			t.Errorf("%s: err=%v", name, err)
		}
	}
}

func TestComposeKeepsOneLinePerEventAndNoControlCharacters(t *testing.T) {
	m := Compose(channel("email", `{}`), sampleEvents, "https://rori.example/projects/p1", false)
	if m.Subject != "[Rori] PRJ-003 Billing system: 2 new events (approvals, attention)" {
		t.Errorf("subject = %q", m.Subject)
	}
	if strings.ContainsAny(m.Subject, "\r\n") || strings.Contains(m.Body, "\r") || strings.Count(m.Body, "\n• ") != 2 {
		t.Errorf("body:\n%s", m.Body)
	}
	if !strings.Contains(m.Body, "Run failed (WRK-9 Refund Bcc: x@evil.test) — failed") || !strings.Contains(m.Body, "Open in Rori: https://rori.example/projects/p1") {
		t.Errorf("body:\n%s", m.Body)
	}
	if test := Compose(channel("email", `{}`), nil, "", true); !strings.Contains(test.Subject, "Test notification") {
		t.Errorf("test subject = %q", test.Subject)
	}
}

func TestWebhookIsSignedAndAPICallCarriesItsCredential(t *testing.T) {
	var mu sync.Mutex
	var got []*http.Request
	var bodies [][]byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		got, bodies = append(got, r), append(bodies, raw)
		mu.Unlock()
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
			return
		}
		if r.URL.Path == "/fail" {
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer server.Close()
	sender := &Sender{HTTP: server.Client(), Checker: egress.CheckerFunc(func(context.Context, string) error { return nil }), EgressOptions: egress.Options{LocalEndpoints: []string{server.URL}},
		ConsoleURL: "https://rori.example", Now: func() time.Time { return time.Unix(1_800_000_000, 0) }}

	hook := channel("webhook", fmt.Sprintf(`{"url":%q}`, server.URL+"/hook"))
	status, err := sender.Send(context.Background(), Delivery{Channel: hook, Secret: "whsec_secret", OrganizationID: "org1", Events: sampleEvents})
	if err != nil || status != "HTTP 200" {
		t.Fatalf("webhook: %q %v", status, err)
	}
	request, body := got[0], bodies[0]
	if request.Header.Get("Rori-Signature") != webhook.Sign("whsec_secret", 1_800_000_000, body) || request.Header.Get("Rori-Timestamp") != "1800000000" || request.Header.Get("Idempotency-Key") != "ch1_44" {
		t.Errorf("headers = %v", request.Header)
	}
	var payload Payload
	if json.Unmarshal(body, &payload) != nil || payload.ID != "ch1_44" || payload.Project.Title != "Billing system" || len(payload.Events) != 2 || payload.Link != "https://rori.example/projects/p1" || payload.OrganizationID != "org1" {
		t.Errorf("payload = %s", body)
	}
	if strings.Contains(string(body), "whsec_secret") || strings.Contains(string(body), "Actor\":\"\"") {
		t.Errorf("the secret leaked into the body")
	}

	api := channel("api_call", fmt.Sprintf(`{"url":%q,"method":"PUT","header_name":"X-Api-Key"}`, server.URL+"/alerts"))
	if status, err = sender.Send(context.Background(), Delivery{Channel: api, Secret: "key-123", Events: sampleEvents[:1]}); err != nil || status != "HTTP 200" {
		t.Fatalf("api call: %q %v", status, err)
	}
	if r := got[1]; r.Method != "PUT" || r.Header.Get("X-Api-Key") != "key-123" || r.Header.Get("Rori-Signature") != "" || r.Header.Get("Idempotency-Key") != "ch1_41" {
		t.Errorf("api request = %s %v", r.Method, r.Header)
	}

	count := len(got)
	failing := channel("api_call", fmt.Sprintf(`{"url":%q,"header_name":"X-Api-Key"}`, server.URL+"/fail"))
	if status, err = sender.Send(context.Background(), Delivery{Channel: failing, Secret: "k", Events: sampleEvents}); err == nil || status != "HTTP 502" {
		t.Errorf("a 502 must fail: %q %v", status, err)
	}
	redirecting := channel("api_call", fmt.Sprintf(`{"url":%q,"header_name":"X-Api-Key"}`, server.URL+"/redirect"))
	if status, err = sender.Send(context.Background(), Delivery{Channel: redirecting, Secret: "k", Events: sampleEvents}); err == nil || len(got) != count+2 {
		t.Errorf("a redirect must fail without being followed: %q %v requests=%d", status, err, len(got)-count)
	}
	if status, err = sender.Send(context.Background(), Delivery{Channel: hook, Secret: "s", Test: true}); err != nil || !strings.Contains(string(bodies[len(bodies)-1]), `"test":true`) {
		t.Errorf("test delivery: %q %v", status, err)
	}
}

func TestBlockedDestinationsAreNeverContacted(t *testing.T) {
	var hits int
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer server.Close()
	deny := egress.CheckerFunc(func(_ context.Context, host string) error { return &egress.BlockedError{Host: host} })
	sender := &Sender{HTTP: server.Client(), Checker: deny, TelegramURL: server.URL, EgressOptions: egress.Options{LocalEndpoints: []string{server.URL}}}
	token := "123456789:" + strings.Repeat("B", 35)
	for _, d := range []Delivery{
		{Channel: channel("webhook", fmt.Sprintf(`{"url":%q}`, server.URL)), Secret: "s"},
		{Channel: channel("telegram", `{"chat_id":"42"}`), Secret: token},
	} {
		status, err := sender.Send(context.Background(), d)
		if !errors.Is(err, egress.ErrBlocked) || status != "blocked by network rules" || strings.Contains(err.Error(), token) {
			t.Errorf("%s: %q %v", d.Channel.Kind, status, err)
		}
	}
	if hits != 0 {
		t.Fatalf("a blocked destination was contacted %d times", hits)
	}
}

func TestTelegramSendsPlainTextAndNeverLeaksTheToken(t *testing.T) {
	token := "123456789:" + strings.Repeat("C", 35)
	var path string
	var sent map[string]any
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&sent)
		w.WriteHeader(status)
		if status == http.StatusOK {
			fmt.Fprint(w, `{"ok":true}`)
		} else {
			fmt.Fprint(w, `{"ok":false,"description":"Forbidden: bot was blocked by the user"}`)
		}
	}))
	defer server.Close()
	sender := &Sender{HTTP: server.Client(), TelegramURL: server.URL}
	events := make([]state.ChannelEvent, 0, 20)
	for i := 0; i < 20; i++ {
		events = append(events, state.ChannelEvent{ID: int64(i + 1), Type: "approval.requested", Category: "approvals", WorkTitle: strings.Repeat("long title ", 30), WorkRef: "WRK-1"})
	}
	result, err := sender.Send(context.Background(), Delivery{Channel: channel("telegram", `{"chat_id":"-100123"}`), Secret: token, Events: events})
	if err != nil || result != "telegram sent" || path != "/bot"+token+"/sendMessage" || sent["chat_id"] != "-100123" || sent["parse_mode"] != nil {
		t.Fatalf("result=%q err=%v path=%q sent=%v", result, err, path, sent)
	}
	if text := sent["text"].(string); len([]rune(text)) > telegramLimit || !strings.HasPrefix(text, "[Rori] PRJ-003 Billing system: 20 new events") {
		t.Errorf("text length %d: %.80q", len([]rune(text)), text)
	}
	status = http.StatusForbidden
	result, err = sender.Send(context.Background(), Delivery{Channel: channel("telegram", `{"chat_id":"-100123"}`), Secret: token, Events: events[:1]})
	if err == nil || !strings.Contains(result, "bot was blocked by the user") || strings.Contains(err.Error()+result, token) {
		t.Errorf("result=%q err=%v", result, err)
	}
	server.Close()
	result, err = sender.Send(context.Background(), Delivery{Channel: channel("telegram", `{"chat_id":"-100123"}`), Secret: token, Events: events[:1]})
	if err == nil || strings.Contains(err.Error()+result, token) || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("an unreachable Telegram leaked: %q %v", result, err)
	}
}

// fakeSMTP accepts one plain-text session and records the envelope and message.
type fakeSMTP struct {
	addr     string
	mu       sync.Mutex
	from     string
	rcpts    []string
	message  string
	rejectTo string
}

func startSMTP(t *testing.T) *fakeSMTP {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{addr: listener.Addr().String()}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go f.serve(connection)
		}
	}()
	return f
}

func (f *fakeSMTP) serve(c net.Conn) {
	defer c.Close()
	reader := bufio.NewReader(c)
	reply := func(line string) { fmt.Fprint(c, line+"\r\n") }
	reply("220 fake ESMTP")
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		command := strings.ToUpper(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(command, "EHLO"), strings.HasPrefix(command, "HELO"):
			reply("250 fake")
		case strings.HasPrefix(command, "MAIL FROM:"):
			f.mu.Lock()
			f.from = strings.Trim(strings.TrimSpace(line[len("MAIL FROM:"):]), "<>")
			f.mu.Unlock()
			reply("250 ok")
		case strings.HasPrefix(command, "RCPT TO:"):
			to := strings.Trim(strings.TrimSpace(line[len("RCPT TO:"):]), "<>")
			if f.rejectTo != "" && to == f.rejectTo {
				reply("550 5.1.1 mailbox unavailable")
				continue
			}
			f.mu.Lock()
			f.rcpts = append(f.rcpts, to)
			f.mu.Unlock()
			reply("250 ok")
		case command == "DATA":
			reply("354 go")
			var message strings.Builder
			for {
				l, err := reader.ReadString('\n')
				if err != nil || l == ".\r\n" {
					break
				}
				message.WriteString(l)
			}
			f.mu.Lock()
			f.message = message.String()
			f.mu.Unlock()
			reply("250 queued")
		case command == "QUIT":
			reply("221 bye")
			return
		default:
			reply("250 ok")
		}
	}
}

func TestEmailDeliversAnEncodedPlainTextMessage(t *testing.T) {
	smtpServer := startSMTP(t)
	host, port, _ := net.SplitHostPort(smtpServer.addr)
	var portNumber int
	fmt.Sscan(port, &portNumber)
	mailer := &MailConfig{Host: host, Port: portNumber, From: "Rori <rori@example.com>", Security: SecurityNone}
	sender := &Sender{Mail: mailer, ConsoleURL: "https://rori.example"}
	if got := sender.Kinds(); len(got) != 4 || (&Sender{}).Kinds()[0] == "email" {
		t.Errorf("kinds = %v / %v", got, (&Sender{}).Kinds())
	}
	status, err := sender.Send(context.Background(), Delivery{Channel: channel("email", `{"recipients":["ops@example.com","dev@example.org"]}`), Events: sampleEvents})
	if err != nil || status != "email sent to 2 recipient(s)" {
		t.Fatalf("%q %v", status, err)
	}
	smtpServer.mu.Lock()
	defer smtpServer.mu.Unlock()
	if smtpServer.from != "rori@example.com" || strings.Join(smtpServer.rcpts, ",") != "ops@example.com,dev@example.org" {
		t.Errorf("envelope from=%q rcpts=%v", smtpServer.from, smtpServer.rcpts)
	}
	headers, body, _ := strings.Cut(smtpServer.message, "\r\n\r\n")
	if !strings.Contains(headers, "Subject: [Rori] PRJ-003 Billing system: 2 new events (approvals, attention)") || !strings.Contains(headers, "To: ops@example.com, dev@example.org") ||
		!strings.Contains(headers, "Content-Transfer-Encoding: quoted-printable") || strings.Contains(headers, "Bcc") || strings.Count(headers, "Subject:") != 1 {
		t.Errorf("headers:\n%s", headers)
	}
	if strings.Contains(body, "Bcc: x@evil.test\r\n") || !strings.Contains(body, "Open in Rori: https://rori.example/projects/p1") {
		t.Errorf("body:\n%s", body)
	}

	smtpServer.mu.Unlock()
	smtpServer.rejectTo = "dev@example.org"
	status, err = sender.Send(context.Background(), Delivery{Channel: channel("email", `{"recipients":["ops@example.com","dev@example.org"]}`), Events: sampleEvents})
	smtpServer.mu.Lock()
	if err == nil || !strings.Contains(err.Error(), "dev@example.org") || !strings.Contains(status, "email failed") {
		t.Errorf("a refused recipient must fail the delivery: %q %v", status, err)
	}
	if _, err = (&Sender{}).Send(context.Background(), Delivery{Channel: channel("email", `{"recipients":["ops@example.com"]}`)}); err == nil {
		t.Error("email was sent without a mail server")
	}
}

func TestMailConfigValidation(t *testing.T) {
	good := MailConfig{Host: "smtp.example.com", Port: 587, From: "Rori <rori@example.com>", Security: SecurityStartTLS, Username: "u", Password: "p"}
	if err := good.Validate(true); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*MailConfig){
		"no host":          func(m *MailConfig) { m.Host = "" },
		"bad port":         func(m *MailConfig) { m.Port = 0 },
		"bad from":         func(m *MailConfig) { m.From = "not an address" },
		"header in from":   func(m *MailConfig) { m.From = "rori@example.com\r\nBcc: x@evil.test" },
		"bad security":     func(m *MailConfig) { m.Security = "ssl" },
		"plain production": func(m *MailConfig) { m.Security = SecurityNone },
		"user only":        func(m *MailConfig) { m.Password = "" },
	} {
		m := good
		mutate(&m)
		if err := m.Validate(true); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	plain := good
	plain.Security = SecurityNone
	if err := plain.Validate(false); err != nil {
		t.Errorf("development plain mail: %v", err)
	}
}
