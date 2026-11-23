package cyberguard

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
)

type ProtocolError struct{ Status int }

func (e *ProtocolError) Error() string {
	if e.Status == 0 {
		return "collector connection temporarily unavailable"
	}
	return fmt.Sprintf("collector request rejected (HTTP %d)", e.Status)
}
func TemporaryProtocolError(err error) bool {
	var e *ProtocolError
	return errors.As(err, &e) && (e.Status == 0 || e.Status == 429 || e.Status >= 500)
}

func ValidateOrigin(value string) (*url.URL, error) {
	u, e := url.Parse(value)
	if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, ErrInvalid
	}
	local := Has([]string{"localhost", "127.0.0.1", "::1"}, u.Hostname())
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return nil, fmt.Errorf("remote origins require HTTPS")
	}
	u.Path = ""
	return u, nil
}
func (c *ProtocolClient) Call(ctx context.Context, path, method string, in, out any) error {
	u, e := ValidateOrigin(c.Origin)
	if e != nil {
		return e
	}
	if !strings.HasPrefix(c.Token, "jv_col_") || !strings.HasPrefix(path, "/v1/cyberguard/collector/") {
		return ErrInvalid
	}
	var body []byte
	if in != nil {
		body, e = json.Marshal(in)
		if e != nil {
			return e
		}
	}
	r, e := http.NewRequestWithContext(ctx, method, u.String()+path, bytes.NewReader(body))
	if e != nil {
		return e
	}
	r.Header.Set("Authorization", "Bearer "+c.Token)
	r.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 15 * time.Second}
	if c.HTTP != nil {
		client = *c.HTTP
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, e := client.Do(r)
	if e != nil {
		return &ProtocolError{}
	}
	defer resp.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if e != nil || len(raw) > 1<<20 {
		return fmt.Errorf("invalid collector response")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &ProtocolError{Status: resp.StatusCode}
	}
	if out != nil {
		return json.Unmarshal(raw, out)
	}
	return nil
}
func VerifyTarget(ctx context.Context, target string, in EnforcementReport, requests int) (EnforcementReport, error) {
	u, e := ValidateOrigin(target)
	if e != nil || requests < 1 || requests > 601 {
		return in, ErrInvalid
	}
	u.Path = "/_cyberguard/probe"
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for i := 0; i < requests; i++ {
		r, e := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
		if e != nil {
			return in, e
		}
		resp, e := client.Do(r)
		if e != nil {
			return in, fmt.Errorf("verification connection unavailable")
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		if resp.StatusCode != 204 && resp.StatusCode != 403 && resp.StatusCode != 429 {
			return in, fmt.Errorf("unexpected verification response")
		}
		in.ObservedAt = time.Now().UTC().Truncate(time.Microsecond)
		in.ClientAddress = resp.Header.Get("X-CyberGuard-Client")
		in.RequestID = resp.Header.Get("X-CyberGuard-Request")
		in.TargetOrigin = target
		in.ResponseStatus = resp.StatusCode
		in.Outcome = "allowed"
		if resp.StatusCode == 403 || resp.StatusCode == 429 {
			if resp.Header.Get("X-CyberGuard-Policy") != in.ProposalID || resp.Header.Get("X-CyberGuard-Hash") != in.Hash {
				return in, fmt.Errorf("restriction belongs to a different proposal")
			}
			in.Outcome = "restricted"
			break
		}
	}
	if in.RequestID == "" || in.ClientAddress == "" {
		return in, fmt.Errorf("target did not return gateway evidence")
	}
	return in, nil
}
