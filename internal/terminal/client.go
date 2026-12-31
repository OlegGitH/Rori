package terminal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/state"
)

type Client struct {
	BaseURL, Token string
	HTTP           *http.Client
	PollInterval   time.Duration
}

func New(base, token string) (*Client, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return nil, errors.New("server must be an HTTP(S) URL without credentials")
	}
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("RORI_API_TOKEN is required")
	}
	return &Client{BaseURL: strings.TrimRight(base, "/"), Token: token, HTTP: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, PollInterval: time.Second}, nil
}
func (c *Client) Do(ctx context.Context, method, path, key string, in any) (json.RawMessage, error) {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	const maxResponse = 16 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxResponse {
		return nil, errors.New("API response exceeds 16 MiB; narrow the query")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var e struct {
			Error       string `json:"error"`
			ActiveRunID string `json:"active_run_id"`
		}
		_ = json.Unmarshal(data, &e)
		if e.Error == "" {
			e.Error = http.StatusText(resp.StatusCode)
		}
		if e.ActiveRunID != "" {
			e.Error += " (active run: " + e.ActiveRunID + ")"
		}
		return nil, fmt.Errorf("API %d: %s", resp.StatusCode, e.Error)
	}
	if !json.Valid(data) {
		return nil, errors.New("API returned invalid JSON")
	}
	return data, nil
}

func (c *Client) drainEvents(ctx context.Context, id string, seq *int64, trace io.Writer) error {
	if trace == nil {
		return nil
	}
	for {
		data, err := c.Do(ctx, "GET", fmt.Sprintf("/v1/runs/%s/events?after=%d", url.PathEscape(id), *seq), "", nil)
		if err != nil {
			return err
		}
		var events []state.Event
		if err = json.Unmarshal(data, &events); err != nil {
			return err
		}
		for _, event := range events {
			if err = json.NewEncoder(trace).Encode(event); err != nil {
				return err
			}
			if event.Seq != nil {
				*seq = *event.Seq
			}
		}
		if len(events) < 200 {
			return nil
		}
	}
}

// Wait returns the final run, including failed and canceled runs.
// An error means the client could not finish waiting or collecting events.
func (c *Client) Wait(ctx context.Context, id string, trace io.Writer) (*state.Run, error) {
	var seq int64
	for {
		if err := c.drainEvents(ctx, id, &seq, trace); err != nil {
			return nil, detach(id, err)
		}
		data, err := c.Do(ctx, "GET", "/v1/runs/"+url.PathEscape(id), "", nil)
		if err != nil {
			return nil, detach(id, err)
		}
		var run state.Run
		if err = json.Unmarshal(data, &run); err != nil {
			return nil, err
		}
		switch run.Status {
		case "completed", "failed", "canceled":
			// Completion may have committed after the earlier event poll.
			if err = c.drainEvents(ctx, id, &seq, trace); err != nil {
				return nil, err
			}
			return &run, nil
		}
		timer := time.NewTimer(c.PollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, detach(id, ctx.Err())
		case <-timer.C:
		}
	}
}
func detach(id string, err error) error {
	return fmt.Errorf("detached from run %s; work continues on the backend (use /status or /wait): %w", id, err)
}
