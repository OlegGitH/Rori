package inbox

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

type BotInfo struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
}
type WebhookInfo struct {
	URL string `json:"url"`
}
type BotAPI interface {
	Identity(context.Context, string) (BotInfo, error)
	Webhook(context.Context, string) (WebhookInfo, error)
	Updates(context.Context, string, int64) ([]json.RawMessage, error)
}
type BotError struct {
	Code       int
	RetryAfter time.Duration
}

func (e *BotError) Error() string {
	return fmt.Sprintf("Telegram request unavailable (code %d)", e.Code)
}
func (e *BotError) Terminal() bool {
	return e.Code == 401 || e.Code == 403 || e.Code == 409 || e.Code == 404
}

type BotClient struct {
	HTTP    *http.Client
	baseURL string
}

func (c *BotClient) call(ctx context.Context, token, method string, in, out any) error {
	if !ValidBotToken(token) {
		return &BotError{Code: 401}
	}
	base := c.baseURL
	if base == "" {
		base = "https://api.telegram.org"
	}
	raw, e := json.Marshal(in)
	if e != nil {
		return e
	}
	r, e := http.NewRequestWithContext(ctx, "POST", base+"/bot"+token+"/"+method, bytes.NewReader(raw))
	if e != nil {
		return &BotError{}
	}
	r.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 8 * time.Second}
	if c.HTTP != nil {
		client = *c.HTTP
	}
	if client.Timeout <= 0 || client.Timeout > 8*time.Second {
		client.Timeout = 8 * time.Second
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, e := client.Do(r)
	if e != nil {
		return &BotError{}
	}
	defer response.Body.Close()
	body, e := io.ReadAll(io.LimitReader(response.Body, (2<<20)+1))
	if e != nil || len(body) > 2<<20 {
		return &BotError{}
	}
	var envelope struct {
		OK         bool            `json:"ok"`
		Code       int             `json:"error_code"`
		Result     json.RawMessage `json:"result"`
		Parameters struct {
			Retry int64 `json:"retry_after"`
		} `json:"parameters"`
	}
	if json.Unmarshal(body, &envelope) != nil {
		return &BotError{}
	}
	if !envelope.OK || response.StatusCode != 200 {
		code := envelope.Code
		if code == 0 {
			code = response.StatusCode
		}
		delay := envelope.Parameters.Retry
		if delay < 0 {
			delay = 0
		}
		if delay > 86400 {
			delay = 86400
		}
		return &BotError{Code: code, RetryAfter: time.Duration(delay) * time.Second}
	}
	if e = json.Unmarshal(envelope.Result, out); e != nil {
		return &BotError{}
	}
	return nil
}
func (c *BotClient) Identity(ctx context.Context, token string) (BotInfo, error) {
	var raw struct {
		ID       json.Number `json:"id"`
		IsBot    bool        `json:"is_bot"`
		Username string      `json:"username"`
		Name     string      `json:"first_name"`
	}
	if e := c.call(ctx, token, "getMe", map[string]any{}, &raw); e != nil {
		return BotInfo{}, e
	}
	n, e := strconv.ParseInt(string(raw.ID), 10, 64)
	if e != nil || n <= 0 || !raw.IsBot || !regexp.MustCompile(`^[A-Za-z0-9_]{5,32}$`).MatchString(raw.Username) {
		return BotInfo{}, &BotError{Code: 401}
	}
	return BotInfo{ID: strconv.FormatInt(n, 10), Username: raw.Username, Name: raw.Name}, nil
}
func (c *BotClient) Webhook(ctx context.Context, token string) (WebhookInfo, error) {
	var out WebhookInfo
	e := c.call(ctx, token, "getWebhookInfo", map[string]any{}, &out)
	return out, e
}
func (c *BotClient) Updates(ctx context.Context, token string, offset int64) ([]json.RawMessage, error) {
	var out []json.RawMessage
	e := c.call(ctx, token, "getUpdates", map[string]any{"offset": offset, "limit": 25, "timeout": 2, "allowed_updates": []string{"message", "edited_message", "channel_post", "edited_channel_post"}}, &out)
	return out, e
}
func UpdateID(raw []byte) (int64, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	v, e := decodeValue(d, 0)
	if e != nil {
		return 0, ErrInvalid
	}
	if _, e = d.Token(); e != io.EOF {
		return 0, ErrInvalid
	}
	m, ok := v.(map[string]any)
	if !ok {
		return 0, ErrInvalid
	}
	id, e := integer(m, "update_id", false)
	if e != nil || id < 0 || id == math.MaxInt64 {
		return 0, ErrInvalid
	}
	return id, nil
}
