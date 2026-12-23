// Package notify delivers a project's notifications to its channels: email,
// Telegram, a signed webhook, or a plain API call. Destinations are validated
// when a channel is saved, every request passes the organization's network
// rules, and secrets are used only for the request that needs them.
package notify

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/OlegGitH/Rori/internal/state"
)

// Config is the non-secret part of a channel; which fields apply depends on
// its kind.
type Config struct {
	URL        string   `json:"url,omitempty"`         // webhook, api_call
	Method     string   `json:"method,omitempty"`      // api_call
	HeaderName string   `json:"header_name,omitempty"` // api_call: header that carries the secret
	ChatID     string   `json:"chat_id,omitempty"`     // telegram
	Recipients []string `json:"recipients,omitempty"`  // email
}

const (
	maxRecipients = 5
	maxURL        = 500
	maxSecret     = 1024
)

var (
	chatIDPattern      = regexp.MustCompile(`^(-?[0-9]{1,20}|@[A-Za-z][A-Za-z0-9_]{4,31})$`)
	botTokenPattern    = regexp.MustCompile(`^[0-9]{5,15}:[A-Za-z0-9_-]{30,50}$`)
	headerNamePattern  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{0,63}$`)
	forbiddenHeaders   = []string{"host", "content-length", "content-type", "transfer-encoding", "connection", "cookie", "set-cookie", "user-agent", "accept", "te", "trailer", "upgrade", "expect", "idempotency-key", "proxy-authorization", "proxy-authenticate", "keep-alive"}
	errUnsupportedKind = errors.New("unknown channel kind")
)

// ErrInvalid marks a channel setting the user can correct.
var ErrInvalid = state.ErrInvalid

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// ParseConfig validates the settings of a channel of the given kind. Unknown
// fields and fields that do not belong to the kind are rejected, so a stored
// configuration never carries something no sender reads.
func ParseConfig(kind string, raw json.RawMessage) (Config, error) {
	var c Config
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil {
		return Config{}, invalid("config must be an object with the fields of a %s channel", kind)
	}
	if decoder.More() {
		return Config{}, invalid("config must be one JSON object")
	}
	allowed := map[string]bool{}
	switch kind {
	case state.ChannelEmail:
		allowed["recipients"] = true
	case state.ChannelTelegram:
		allowed["chat_id"] = true
	case state.ChannelWebhook:
		allowed["url"] = true
	case state.ChannelAPICall:
		allowed["url"], allowed["method"], allowed["header_name"] = true, true, true
	default:
		return Config{}, errUnsupportedKind
	}
	present := map[string]bool{"url": c.URL != "", "method": c.Method != "", "header_name": c.HeaderName != "", "chat_id": c.ChatID != "", "recipients": len(c.Recipients) > 0}
	for field, set := range present {
		if set && !allowed[field] {
			return Config{}, invalid("%s is not a setting of a %s channel", field, kind)
		}
	}
	switch kind {
	case state.ChannelEmail:
		recipients, err := parseRecipients(c.Recipients)
		if err != nil {
			return Config{}, err
		}
		c.Recipients = recipients
	case state.ChannelTelegram:
		c.ChatID = strings.TrimSpace(c.ChatID)
		if !chatIDPattern.MatchString(c.ChatID) {
			return Config{}, invalid("chat_id must be a numeric chat id or a @channel username")
		}
	case state.ChannelWebhook, state.ChannelAPICall:
		target, err := ParseURL(c.URL)
		if err != nil {
			return Config{}, err
		}
		c.URL = target.String()
		if kind == state.ChannelAPICall {
			c.Method = strings.ToUpper(strings.TrimSpace(c.Method))
			if c.Method == "" {
				c.Method = "POST"
			}
			if !slices.Contains([]string{"POST", "PUT", "PATCH"}, c.Method) {
				return Config{}, invalid("method must be POST, PUT or PATCH")
			}
			if c.HeaderName != "" && (!headerNamePattern.MatchString(c.HeaderName) || slices.Contains(forbiddenHeaders, strings.ToLower(c.HeaderName))) {
				return Config{}, invalid("header_name must be a plain header name that is not managed by Rori")
			}
		}
	}
	return c, nil
}

// ParseURL accepts an https URL, or http only for the local machine, without
// credentials or a fragment.
func ParseURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	parsed, err := url.Parse(raw)
	local := err == nil && slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, parsed.Hostname())
	switch {
	case err != nil || raw == "" || len(raw) > maxURL || parsed.Hostname() == "" || parsed.User != nil || parsed.Fragment != "":
		return nil, invalid("url must be an https URL without credentials, at most %d characters", maxURL)
	case parsed.Scheme != "https" && !(parsed.Scheme == "http" && local):
		return nil, invalid("url must use https")
	}
	return parsed, nil
}

func parseRecipients(in []string) ([]string, error) {
	if len(in) < 1 || len(in) > maxRecipients {
		return nil, invalid("an email channel needs 1 to %d recipients", maxRecipients)
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, entry := range in {
		entry = strings.TrimSpace(entry)
		address, err := mail.ParseAddress(entry)
		if err != nil || address.Name != "" || address.Address != entry || len(entry) > 254 || strings.ContainsAny(entry, "\r\n<>,;\"") || !strings.Contains(entry[strings.LastIndex(entry, "@"):], ".") {
			return nil, invalid("%q is not a plain email address", entry)
		}
		key := strings.ToLower(entry)
		if !seen[key] {
			seen[key] = true
			out = append(out, entry)
		}
	}
	return out, nil
}

// ValidateSecret checks the credential a kind needs, if any. A webhook's
// signing secret is generated by Rori, so none may be supplied; email needs
// none either.
func ValidateSecret(kind string, c Config, secret string) error {
	if strings.ContainsAny(secret, "\r\n\x00") || len(secret) > maxSecret {
		return invalid("the secret contains characters that are not allowed")
	}
	switch kind {
	case state.ChannelTelegram:
		if !botTokenPattern.MatchString(secret) {
			return invalid("secret must be the bot token from @BotFather")
		}
	case state.ChannelAPICall:
		if (secret != "") != (c.HeaderName != "") {
			return invalid("header_name and secret must be given together, or both left empty")
		}
	default:
		if secret != "" {
			return invalid("a %s channel takes no secret", kind)
		}
	}
	return nil
}

// Target is a short description of where a channel delivers, safe to show.
func (c Config) Target(kind string) string {
	switch kind {
	case state.ChannelEmail:
		return strings.Join(c.Recipients, ", ")
	case state.ChannelTelegram:
		return "chat " + c.ChatID
	}
	if parsed, err := url.Parse(c.URL); err == nil {
		return parsed.Scheme + "://" + parsed.Host + parsed.EscapedPath()
	}
	return c.URL
}
