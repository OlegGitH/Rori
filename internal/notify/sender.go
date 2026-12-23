package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/webhook"
)

const (
	telegramBase    = "https://api.telegram.org"
	telegramLimit   = 4000
	requestTimeout  = 20 * time.Second
	maxResponseRead = 64 << 10
)

// Delivery is one message to one channel. Secret is the opened credential, if
// the kind has one.
type Delivery struct {
	Channel        state.NotificationChannel
	Secret         string
	OrganizationID string
	Events         []state.ChannelEvent
	Test           bool
}

// Sender sends deliveries. Zero values are usable except Checker, which makes
// the organization's network rules apply.
type Sender struct {
	// HTTP is the base client; its timeout is kept, its redirects are not
	// followed.
	HTTP *http.Client
	// Checker applies the organization's network rules to every request.
	Checker       egress.Checker
	EgressOptions egress.Options
	// Mail is the outgoing mail server; nil makes email unavailable.
	Mail *MailConfig
	// ConsoleURL is the console's address, used for links in messages.
	ConsoleURL string
	// TelegramURL overrides the Telegram API address in tests.
	TelegramURL string
	Now         func() time.Time
}

// Kinds lists the channel kinds this installation can deliver through.
func (s *Sender) Kinds() []string {
	kinds := []string{}
	for _, kind := range state.ChannelKinds {
		if kind != state.ChannelEmail || (s != nil && s.Mail != nil) {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

func (s *Sender) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Sender) link(projectID string) string {
	if s.ConsoleURL == "" {
		return ""
	}
	return strings.TrimRight(s.ConsoleURL, "/") + "/projects/" + url.PathEscape(projectID)
}

// Host returns the host a channel contacts, so a caller can check the
// organization's network rules before saving or sending.
func (s *Sender) Host(kind string, c Config) string {
	switch kind {
	case state.ChannelEmail:
		if s != nil && s.Mail != nil {
			return s.Mail.Host
		}
	case state.ChannelTelegram:
		if parsed, err := url.Parse(s.telegramBase()); err == nil {
			return parsed.Hostname()
		}
	default:
		if parsed, err := url.Parse(c.URL); err == nil {
			return parsed.Hostname()
		}
	}
	return ""
}

func (s *Sender) telegramBase() string {
	if s.TelegramURL != "" {
		return strings.TrimRight(s.TelegramURL, "/")
	}
	return telegramBase
}

func (s *Sender) client() *http.Client {
	base := http.Client{Timeout: requestTimeout}
	if s.HTTP != nil {
		base = *s.HTTP
	}
	base.Jar = nil
	// A redirect would carry a custom credential header to another host.
	base.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if s.Checker == nil {
		return &base
	}
	return egress.Client(&base, s.Checker, s.EgressOptions)
}

// Send performs the delivery and returns a short status for the channel. An
// error means the message may not have arrived, so the caller retries; a
// blocked destination returns an error that wraps egress.ErrBlocked.
func (s *Sender) Send(ctx context.Context, d Delivery) (string, error) {
	config, err := ParseConfig(d.Channel.Kind, d.Channel.Config)
	if err != nil {
		return "invalid configuration", err
	}
	if host := s.Host(d.Channel.Kind, config); host != "" && s.Checker != nil {
		if err = s.Checker.CheckEgress(ctx, host); err != nil {
			return "blocked by network rules", err
		}
	}
	message := Compose(d.Channel, d.Events, s.link(d.Channel.ProjectID), d.Test)
	switch d.Channel.Kind {
	case state.ChannelEmail:
		return s.email(ctx, d, config, message)
	case state.ChannelTelegram:
		return s.telegram(ctx, d, config, message)
	case state.ChannelWebhook, state.ChannelAPICall:
		return s.http(ctx, d, config, message)
	}
	return "unsupported kind", errUnsupportedKind
}

func (s *Sender) email(ctx context.Context, d Delivery, c Config, m Message) (string, error) {
	if s.Mail == nil {
		return "email is not configured", errors.New("this installation has no outgoing mail server")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := s.Mail.Send(ctx, c.Recipients, m.Subject, m.Body); err != nil {
		return "email failed: " + clean(err.Error(), 200), err
	}
	return fmt.Sprintf("email sent to %d recipient(s)", len(c.Recipients)), nil
}

func (s *Sender) telegram(ctx context.Context, d Delivery, c Config, m Message) (string, error) {
	text := m.Subject + "\n\n" + m.Body
	if runes := []rune(text); len(runes) > telegramLimit {
		text = string(runes[:telegramLimit-1]) + "…"
	}
	body, _ := json.Marshal(map[string]any{"chat_id": c.ChatID, "text": text, "disable_web_page_preview": true})
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	// The bot token is part of the URL path; no error below may include it.
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.telegramBase()+"/bot"+d.Secret+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return "telegram request invalid", errors.New("the Telegram request could not be built")
	}
	request.Header.Set("Content-Type", "application/json")
	client := s.client()
	// Each delivery owns a fresh guarded transport; release its idle pool.
	defer client.CloseIdleConnections()
	response, err := client.Do(request)
	if err != nil {
		if errors.Is(err, egress.ErrBlocked) {
			// The transport's error names the full URL, which holds the token.
			return "blocked by network rules", &egress.BlockedError{Host: s.Host(state.ChannelTelegram, c)}
		}
		return "telegram unreachable", errors.New("Telegram could not be reached")
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(response.Body, maxResponseRead))
	var answer struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	_ = json.Unmarshal(raw, &answer)
	if response.StatusCode == http.StatusOK && answer.OK {
		return "telegram sent", nil
	}
	reason := clean(answer.Description, 160)
	if reason == "" {
		reason = "HTTP " + strconv.Itoa(response.StatusCode)
	}
	return "telegram refused: " + reason, errors.New("Telegram refused the message: " + reason)
}

// Payload is the JSON body of a webhook or API call.
type Payload struct {
	ID             string               `json:"id"`
	Test           bool                 `json:"test,omitempty"`
	OrganizationID string               `json:"organization_id"`
	SentAt         time.Time            `json:"sent_at"`
	Project        PayloadProject       `json:"project"`
	Channel        PayloadChannel       `json:"channel"`
	Summary        string               `json:"summary"`
	Link           string               `json:"link,omitempty"`
	Events         []state.ChannelEvent `json:"events"`
}

type PayloadProject struct {
	ID    string `json:"id"`
	Ref   string `json:"ref"`
	Title string `json:"title"`
}

type PayloadChannel struct {
	ID   string `json:"id"`
	Ref  string `json:"ref"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// BuildPayload assembles the body. Its ID is stable for the same batch, so a
// receiver can drop a delivery it already processed.
func (s *Sender) BuildPayload(d Delivery, m Message) Payload {
	id := d.Channel.ID + "_test_" + strconv.FormatInt(s.now().Unix(), 10)
	events := d.Events
	if !d.Test && len(events) > 0 {
		id = d.Channel.ID + "_" + strconv.FormatInt(events[len(events)-1].ID, 10)
	}
	if events == nil {
		events = []state.ChannelEvent{}
	}
	return Payload{ID: id, Test: d.Test, OrganizationID: d.OrganizationID, SentAt: s.now().UTC(),
		Project: PayloadProject{ID: d.Channel.ProjectID, Ref: d.Channel.ProjectRef, Title: clean(d.Channel.ProjectTitle, 200)},
		Channel: PayloadChannel{ID: d.Channel.ID, Ref: d.Channel.Ref, Name: d.Channel.Name, Kind: d.Channel.Kind},
		Summary: m.Subject, Link: s.link(d.Channel.ProjectID), Events: events}
}

func (s *Sender) http(ctx context.Context, d Delivery, c Config, m Message) (string, error) {
	payload := s.BuildPayload(d, m)
	body, err := json.Marshal(payload)
	if err != nil {
		return "payload invalid", err
	}
	method := http.MethodPost
	if d.Channel.Kind == state.ChannelAPICall && c.Method != "" {
		method = c.Method
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, method, c.URL, bytes.NewReader(body))
	if err != nil {
		return "invalid URL", err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "Rori-Notifications/1")
	request.Header.Set("Idempotency-Key", payload.ID)
	if d.Channel.Kind == state.ChannelWebhook {
		timestamp := s.now().Unix()
		request.Header.Set("Rori-Webhook-Id", payload.ID)
		request.Header.Set("Rori-Timestamp", strconv.FormatInt(timestamp, 10))
		request.Header.Set("Rori-Signature", webhook.Sign(d.Secret, timestamp, body))
	} else if c.HeaderName != "" && d.Secret != "" {
		request.Header.Set(c.HeaderName, d.Secret)
	}
	client := s.client()
	// Each delivery owns a fresh guarded transport; release its idle pool.
	defer client.CloseIdleConnections()
	response, err := client.Do(request)
	if err != nil {
		if errors.Is(err, egress.ErrBlocked) {
			return "blocked by network rules", err
		}
		return "network error", errors.New("the destination could not be reached")
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, maxResponseRead))
	status := fmt.Sprintf("HTTP %d", response.StatusCode)
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return status, fmt.Errorf("the destination answered %s", status)
	}
	return status, nil
}
