package connector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type APIError struct{ Status int }

func (e *APIError) Error() string { return fmt.Sprintf("control plane HTTP %d", e.Status) }

type API interface {
	Call(context.Context, string, string, any, any) error
}
type Client struct {
	Base  string
	Token string
	HTTP  *http.Client
}

func NewClient(base, token string) (*Client, error) {
	if err := ValidateOrigin(base); err != nil {
		return nil, err
	}
	return &Client{Base: strings.TrimRight(base, "/"), Token: token, HTTP: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect refused") }}}, nil
}
func (c *Client) Call(ctx context.Context, method, path string, body, out any) error {
	if !strings.HasPrefix(path, "/v1/alien/") {
		return errors.New("connector cannot call owner APIs")
	}
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	if body == nil {
		data = nil
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	response, err := c.HTTP.Do(req)
	if err != nil {
		return errors.New("control plane unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return &APIError{Status: response.StatusCode}
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 4*1024*1024+1))
	if err != nil {
		return errors.New("cannot read control plane response")
	}
	if len(raw) > 4*1024*1024 {
		return errors.New("control plane response exceeded limit")
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}
