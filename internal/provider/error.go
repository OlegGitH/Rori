package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Error struct {
	Provider   string
	Status     int
	Code       string
	RequestID  string
	RetryDelay time.Duration
	Transient  bool
	// Quota marks exhausted credits or quota. Overflow marks a request larger
	// than the model accepts. Both are terminal for the same request and
	// credential, but the runtime can recover by failover or compaction.
	Quota    bool
	Overflow bool
}

func (e *Error) Error() string {
	message := fmt.Sprintf("%s HTTP %d", e.Provider, e.Status)
	if e.Code != "" {
		message += " (" + e.Code + ")"
	}
	if e.RequestID != "" {
		message += " (request ID: " + e.RequestID + ")"
	}
	return message
}
func (e *Error) Temporary() bool           { return e.Transient }
func (e *Error) RetryAfter() time.Duration { return e.RetryDelay }
func (e *Error) Exhausted() bool           { return e.Quota }
func (e *Error) ContextOverflow() bool     { return e.Overflow }

func NewHTTPError(name string, status int, requestID string, header http.Header, body []byte) *Error {
	code := providerCode(body)
	transient := status == http.StatusRequestTimeout || status == http.StatusConflict || status == http.StatusTooManyRequests || status >= 500
	terminalCode := strings.ToLower(code)
	for _, value := range []string{"authentication", "invalid_api_key", "billing", "credit", "insufficient_quota", "invalid_request", "permission", "refusal"} {
		if strings.Contains(terminalCode, value) {
			transient = false
			break
		}
	}
	detail := strings.ToLower(code + " " + providerMessage(body))
	quota := status == http.StatusPaymentRequired
	for _, value := range []string{"insufficient_quota", "billing", "credit balance", "credit_balance", "credit_exhausted", "credits", "quota exceeded", "exceeded your current quota", "payment required"} {
		quota = quota || strings.Contains(detail, value)
	}
	overflow := false
	for _, value := range []string{"context_length_exceeded", "context length", "context window", "prompt is too long", "too many tokens", "input is too long", "maximum context"} {
		overflow = overflow || strings.Contains(detail, value)
	}
	if quota || overflow {
		transient = false
	}
	return &Error{Provider: name, Status: status, Code: code, RequestID: requestID, RetryDelay: retryDelay(header), Transient: transient, Quota: quota, Overflow: overflow}
}

// providerMessage extracts a bounded error message for classification only.
// The message is never stored or logged because providers may echo input.
func providerMessage(body []byte) string {
	if len(body) == 0 || len(body) > 1<<20 {
		return ""
	}
	var value any
	if json.Unmarshal(body, &value) != nil {
		return ""
	}
	for depth := 0; depth < 4; depth++ {
		item, ok := value.(map[string]any)
		if !ok {
			return ""
		}
		if text, ok := item["message"].(string); ok {
			if len(text) > 512 {
				text = text[:512]
			}
			return text
		}
		value = item["error"]
	}
	return ""
}

func retryDelay(header http.Header) time.Duration {
	value := strings.TrimSpace(header.Get("Retry-After"))
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}
	if at, err := http.ParseTime(value); err == nil {
		if delay := time.Until(at); delay > 0 {
			return delay
		}
	}
	for _, name := range []string{"x-ratelimit-reset-requests", "x-ratelimit-reset-tokens", "x-ratelimit-reset"} {
		value = strings.TrimSpace(header.Get(name))
		if strings.HasSuffix(value, "ms") {
			if n, err := strconv.Atoi(strings.TrimSuffix(value, "ms")); err == nil && n >= 0 {
				return time.Duration(n) * time.Millisecond
			}
		}
		if strings.HasSuffix(value, "s") {
			if n, err := strconv.Atoi(strings.TrimSuffix(value, "s")); err == nil && n >= 0 {
				return time.Duration(n) * time.Second
			}
		}
	}
	return 0
}

func providerCode(body []byte) string {
	if len(body) == 0 || len(body) > 1<<20 {
		return ""
	}
	var value any
	if json.Unmarshal(body, &value) != nil {
		return ""
	}
	var find func(any) string
	find = func(current any) string {
		switch item := current.(type) {
		case map[string]any:
			for _, key := range []string{"code", "type", "status"} {
				if text, ok := item[key].(string); ok && len(text) <= 128 {
					return text
				}
			}
			if nested, ok := item["error"]; ok {
				return find(nested)
			}
		}
		return ""
	}
	return find(value)
}
