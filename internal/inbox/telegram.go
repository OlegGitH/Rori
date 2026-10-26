// Package inbox validates and normalizes untrusted Telegram Bot API updates.
// It does not authenticate a webhook, persist data, or grant content authority.
package inbox

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalid     = errors.New("invalid Telegram intake")
	ErrDenied      = errors.New("Telegram source denied")
	ErrUnsupported = errors.New("unsupported Telegram update")
)

const (
	MaxRawBytes  = 1 << 20
	MaxTextBytes = 64 << 10
)

// Policy uses canonical decimal Telegram IDs, never usernames. Receiving a
// forwarded message requires both a permitted user and receiving chat. Direct
// channel updates require AllowedChannels. SourceChannels optionally restricts
// forwarded origins and direct channel sources; unknown origins then fail closed.
type Policy struct {
	AllowedUsers    []string `json:"allowed_users"`
	AllowedChats    []string `json:"allowed_chats"`
	AllowedChannels []string `json:"allowed_channels"`
	SourceChannels  []string `json:"source_channels"`
}

type Message struct {
	UpdateID     int64      `json:"update_id"`
	ChatID       string     `json:"chat_id"`
	MessageID    int64      `json:"message_id"`
	SenderID     string     `json:"sender_id"`
	Kind         string     `json:"kind"`
	Text         string     `json:"text"`
	SourceChatID string     `json:"source_chat_id"`
	SourceURL    string     `json:"source_url"`
	EditedAt     *time.Time `json:"edited_at,omitempty"`
	SentAt       time.Time  `json:"sent_at"`
	ContentHash  string     `json:"content_hash"`
}

func ValidatePolicy(p Policy) error {
	for index, ids := range [][]string{p.AllowedUsers, p.AllowedChats, p.AllowedChannels, p.SourceChannels} {
		if len(ids) > 100 {
			return fmt.Errorf("%w: at most 100 IDs per policy list", ErrInvalid)
		}
		seen := make(map[string]bool, len(ids))
		for _, id := range ids {
			n, err := strconv.ParseInt(id, 10, 64)
			if err != nil || n == 0 || strconv.FormatInt(n, 10) != id || (index == 0 && n < 0) || seen[id] {
				return fmt.Errorf("%w: policy IDs must be unique canonical nonzero integers", ErrInvalid)
			}
			seen[id] = true
		}
	}
	if (len(p.AllowedUsers) == 0 || len(p.AllowedChats) == 0) && len(p.AllowedChannels) == 0 {
		return fmt.Errorf("%w: allow users and chats, or explicit channels", ErrInvalid)
	}
	return nil
}

// Normalize accepts exactly one supported update and preserves text literally.
// ContentHash describes normalized source content, not a global deduplication
// key. Callers must deduplicate using bot identity and Telegram update identity.
func Normalize(raw []byte, p Policy) (Message, error) {
	var out Message
	if err := ValidatePolicy(p); err != nil {
		return out, err
	}
	if len(raw) == 0 || len(raw) > MaxRawBytes || !utf8.Valid(raw) {
		return out, fmt.Errorf("%w: payload size or encoding", ErrInvalid)
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	v, err := decodeValue(d, 0)
	if err != nil {
		return out, fmt.Errorf("%w: malformed JSON", ErrInvalid)
	}
	if _, err = d.Token(); err != io.EOF {
		return out, fmt.Errorf("%w: trailing JSON", ErrInvalid)
	}
	u, ok := v.(map[string]any)
	if !ok {
		return out, fmt.Errorf("%w: update must be an object", ErrInvalid)
	}
	updateID, err := integer(u, "update_id", false)
	if err != nil || updateID < 0 {
		return out, fmt.Errorf("%w: update_id", ErrInvalid)
	}
	var kind string
	for _, k := range []string{"message", "edited_message", "channel_post", "edited_channel_post"} {
		if _, present := u[k]; present {
			if kind != "" {
				return out, fmt.Errorf("%w: ambiguous update", ErrInvalid)
			}
			kind = k
		}
	}
	if kind == "" {
		return out, ErrUnsupported
	}
	// Known unsupported event variants may not accompany a supported variant.
	for _, k := range []string{"business_connection", "business_message", "edited_business_message", "deleted_business_messages", "guest_message", "message_reaction", "message_reaction_count", "inline_query", "chosen_inline_result", "callback_query", "shipping_query", "pre_checkout_query", "purchased_paid_media", "poll", "poll_answer", "my_chat_member", "chat_member", "chat_join_request", "chat_boost", "removed_chat_boost", "managed_bot", "subscription", "stopped_message_generation"} {
		if _, present := u[k]; present {
			return out, fmt.Errorf("%w: ambiguous update", ErrInvalid)
		}
	}
	m, ok := u[kind].(map[string]any)
	if !ok {
		return out, fmt.Errorf("%w: message must be an object", ErrInvalid)
	}
	messageID, err := integer(m, "message_id", true)
	if err != nil {
		return out, err
	}
	date, err := integer(m, "date", true)
	if err != nil || date > 253402300799 {
		return out, fmt.Errorf("%w: date", ErrInvalid)
	}
	chat, chatID, err := identity(m["chat"], false)
	if err != nil {
		return out, err
	}
	channel := kind == "channel_post" || kind == "edited_channel_post"
	chatType, _ := chat["type"].(string)
	if (channel && chatType != "channel") || (!channel && chatType != "private" && chatType != "group" && chatType != "supergroup") {
		return out, fmt.Errorf("%w: inconsistent chat type", ErrInvalid)
	}
	out = Message{UpdateID: updateID, ChatID: chatID, MessageID: messageID, Kind: kind, SentAt: time.Unix(date, 0).UTC()}
	if from, exists := m["from"]; exists {
		_, out.SenderID, err = identity(from, true)
		if err != nil {
			return Message{}, err
		}
	}
	if channel {
		if !contains(p.AllowedChannels, chatID) {
			return Message{}, ErrDenied
		}
	} else if !contains(p.AllowedChats, chatID) || out.SenderID == "" || !contains(p.AllowedUsers, out.SenderID) {
		return Message{}, ErrDenied
	}
	if _, exists := m["edit_date"]; exists {
		n, e := integer(m, "edit_date", true)
		if e != nil || n > 253402300799 {
			return Message{}, fmt.Errorf("%w: edit_date", ErrInvalid)
		}
		t := time.Unix(n, 0).UTC()
		out.EditedAt = &t
	}
	if strings.HasPrefix(kind, "edited_") && out.EditedAt == nil {
		return Message{}, fmt.Errorf("%w: missing edit_date", ErrInvalid)
	}
	text, err := optionalString(m, "text")
	if err != nil {
		return Message{}, err
	}
	caption, err := optionalString(m, "caption")
	if err != nil {
		return Message{}, err
	}
	if text != "" && caption != "" {
		return Message{}, fmt.Errorf("%w: ambiguous text and caption", ErrInvalid)
	}
	out.Text = text
	if text == "" {
		out.Text = caption
	}
	if len(out.Text) > MaxTextBytes || strings.ContainsRune(out.Text, 0) {
		return Message{}, fmt.Errorf("%w: text size or encoding", ErrInvalid)
	}
	media, err := mediaContent(m)
	if err != nil {
		return Message{}, err
	}
	if out.Text == "" && len(media) == 0 {
		return Message{}, ErrUnsupported
	}
	var sourceMessageID int64
	if channel {
		out.SourceChatID = chatID
		sourceMessageID = messageID
		out.SourceURL = sourceURL(chat, messageID)
	}
	if origin, exists := m["forward_origin"]; exists {
		o, ok := origin.(map[string]any)
		if !ok {
			return Message{}, fmt.Errorf("%w: forward_origin", ErrInvalid)
		}
		if _, err := integer(o, "date", true); err != nil {
			return Message{}, err
		}
		typ, err := optionalString(o, "type")
		if err != nil || typ == "" {
			return Message{}, fmt.Errorf("%w: origin type", ErrInvalid)
		}
		// A forwarded origin supersedes the receiving channel as source.
		out.SourceChatID = ""
		out.SourceURL = ""
		sourceMessageID = 0
		switch typ {
		case "channel", "chat":
			key := "chat"
			if typ == "chat" {
				key = "sender_chat"
			}
			source, id, e := identity(o[key], false)
			if e != nil {
				return Message{}, e
			}
			out.SourceChatID = id
			if typ == "channel" {
				if source["type"] != "channel" {
					return Message{}, fmt.Errorf("%w: source channel type", ErrInvalid)
				}
				sourceMessageID, e = integer(o, "message_id", true)
				if e != nil {
					return Message{}, e
				}
				out.SourceURL = sourceURL(source, sourceMessageID)
			}
		case "user":
			if _, _, err = identity(o["sender_user"], true); err != nil {
				return Message{}, err
			}
		case "hidden_user":
			if name, e := optionalString(o, "sender_user_name"); e != nil || name == "" {
				return Message{}, fmt.Errorf("%w: hidden origin", ErrInvalid)
			}
		default:
			// Future origins remain unknown and cannot satisfy a source allowlist.
		}
	}
	if len(p.SourceChannels) > 0 && !contains(p.SourceChannels, out.SourceChatID) {
		return Message{}, ErrDenied
	}
	// Exclude transport/update identity, edit timestamps and untrusted display
	// names. Include media so captionless replacements produce a new version.
	canonical, err := json.Marshal(struct {
		SourceChatID    string         `json:"source_chat_id"`
		SourceMessageID int64          `json:"source_message_id"`
		Text            string         `json:"text"`
		Media           map[string]any `json:"media"`
	}{out.SourceChatID, sourceMessageID, out.Text, media})
	if err != nil {
		return Message{}, fmt.Errorf("%w: canonical content", ErrInvalid)
	}
	hash := sha256.Sum256(canonical)
	out.ContentHash = hex.EncodeToString(hash[:])
	return out, nil
}

func contains(ids []string, value string) bool {
	for _, id := range ids {
		if id == value {
			return true
		}
	}
	return false
}

func integer(m map[string]any, key string, positive bool) (int64, error) {
	n, ok := m[key].(json.Number)
	if !ok {
		return 0, fmt.Errorf("%w: integral %s required", ErrInvalid, key)
	}
	i, err := strconv.ParseInt(string(n), 10, 64)
	if err != nil || (positive && i <= 0) {
		return 0, fmt.Errorf("%w: integral %s out of range", ErrInvalid, key)
	}
	return i, nil
}

func identity(v any, user bool) (map[string]any, string, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, "", fmt.Errorf("%w: identity object required", ErrInvalid)
	}
	i, err := integer(m, "id", user)
	if err != nil || i == 0 {
		return nil, "", fmt.Errorf("%w: invalid identity", ErrInvalid)
	}
	return m, strconv.FormatInt(i, 10), nil
}

func optionalString(m map[string]any, key string) (string, error) {
	v, exists := m[key]
	if !exists {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("%w: %s must be a string", ErrInvalid, key)
	}
	return s, nil
}

var publicUsername = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{4,31}$`)

func sourceURL(chat map[string]any, messageID int64) string {
	username, _ := chat["username"].(string)
	if !publicUsername.MatchString(username) || messageID <= 0 || chat["type"] != "channel" {
		return ""
	}
	return "https://t.me/" + username + "/" + strconv.FormatInt(messageID, 10)
}

func mediaContent(m map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for _, key := range []string{"animation", "audio", "document", "photo", "sticker", "video", "video_note", "voice"} {
		v, exists := m[key]
		if !exists {
			continue
		}
		files := []any{v}
		if key == "photo" {
			var ok bool
			files, ok = v.([]any)
			if !ok || len(files) == 0 {
				return nil, fmt.Errorf("%w: invalid photo metadata", ErrInvalid)
			}
		}
		for _, file := range files {
			metadata, ok := file.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("%w: invalid media metadata", ErrInvalid)
			}
			id, err := optionalString(metadata, "file_id")
			if err != nil || id == "" {
				return nil, fmt.Errorf("%w: missing media file_id", ErrInvalid)
			}
		}
		out[key] = v
	}
	return out, nil
}

// decodeValue rejects duplicate keys at every level; silently choosing one of
// two identity fields would make validation dependent on a JSON implementation.
// Unknown fields remain permitted, with bounded nesting and total raw size.
func decodeValue(d *json.Decoder, depth int) (any, error) {
	if depth > 64 {
		return nil, ErrInvalid
	}
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	delim, ok := t.(json.Delim)
	if !ok {
		return t, nil
	}
	switch delim {
	case '{':
		m := map[string]any{}
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return nil, err
			}
			key, ok := k.(string)
			if !ok {
				return nil, ErrInvalid
			}
			if _, exists := m[key]; exists {
				return nil, ErrInvalid
			}
			v, err := decodeValue(d, depth+1)
			if err != nil {
				return nil, err
			}
			m[key] = v
		}
		end, err := d.Token()
		if err != nil || end != json.Delim('}') {
			return nil, ErrInvalid
		}
		return m, nil
	case '[':
		var a []any
		for d.More() {
			v, err := decodeValue(d, depth+1)
			if err != nil {
				return nil, err
			}
			a = append(a, v)
		}
		end, err := d.Token()
		if err != nil || end != json.Delim(']') {
			return nil, ErrInvalid
		}
		return a, nil
	default:
		return nil, ErrInvalid
	}
}
