// Package webhook signs and delivers audit events to subscriber endpoints.
package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/state"
)

// Payload is the body every subscriber receives.
type Payload struct {
	ID             string        `json:"id"`
	OrganizationID string        `json:"organization_id"`
	SentAt         time.Time     `json:"sent_at"`
	Events         []state.Event `json:"events"`
}

// Sign returns the signature header value for body sent at timestamp. A
// receiver recomputes HMAC-SHA256 over "timestamp.body" with its secret.
func Sign(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10) + "."))
	mac.Write(body)
	return "v1=" + hex.EncodeToString(mac.Sum(nil))
}

// Deliver posts payload to url and reports the response status. Any status
// outside 2xx is an error so the caller backs off and keeps its cursor.
func Deliver(ctx context.Context, client *http.Client, url, secret string, payload Payload) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	timestamp := time.Now().Unix()
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "Rori-Webhooks/1")
	// The Jarvis-* headers are the product's former name. They carry the same
	// values and stay until receivers have moved to the Rori-* names.
	for _, prefix := range []string{"Rori-", "Jarvis-"} {
		request.Header.Set(prefix+"Webhook-Id", payload.ID)
		request.Header.Set(prefix+"Timestamp", strconv.FormatInt(timestamp, 10))
		request.Header.Set(prefix+"Signature", Sign(secret, timestamp, body))
	}
	response, err := client.Do(request)
	if errors.Is(err, egress.ErrBlocked) {
		return "blocked by network rules", err
	}
	if err != nil {
		return "network error", err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	status := fmt.Sprintf("HTTP %d", response.StatusCode)
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return status, fmt.Errorf("webhook endpoint answered %s", status)
	}
	return status, nil
}
