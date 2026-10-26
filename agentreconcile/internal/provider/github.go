package provider

import (
	"agentreconcile/internal/domain"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// GitHub creates issues as tickets. GitHub offers no idempotency key for issue
// creation and its listings are not documented as read-your-writes, so the
// connector declares lookup support but never claims that absence is proof.
type GitHub struct {
	BaseURL, Repo, Token string
	Client               *http.Client
	MaxPages             int
}

const githubLabel = "agentreconcile"

var markerPattern = regexp.MustCompile(`\n\n<!-- agentreconcile:operation=([0-9a-f-]{36}) customer=([^ ]*) -->$`)

func marker(o domain.Operation) string {
	return "\n\n<!-- agentreconcile:operation=" + o.ID + " customer=" + url.QueryEscape(o.Input.Payload.Customer) + " -->"
}

func (g *GitHub) Capabilities() domain.Capabilities {
	return domain.Capabilities{NativeIdempotency: false, Lookup: true, ReliableAbsence: false, Eventual: true}
}
func (g *GitHub) request(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var b []byte
	if body != nil {
		b, _ = json.Marshal(body)
	}
	req, e := http.NewRequestWithContext(ctx, method, g.BaseURL+"/repos/"+g.Repo+path, bytes.NewReader(b))
	if e != nil {
		return nil, e
	}
	req.GetBody = nil
	req.Header.Set("Authorization", "Bearer "+g.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return g.Client.Do(req)
}
func githubCategory(r *http.Response) string {
	switch {
	case r.StatusCode == 429 || (r.StatusCode == 403 && (r.Header.Get("Retry-After") != "" || r.Header.Get("X-RateLimit-Remaining") == "0")):
		return "rate_limit"
	case r.StatusCode == 401 || r.StatusCode == 403 || r.StatusCode == 404:
		return "authentication"
	case r.StatusCode == 400 || r.StatusCode == 410 || r.StatusCode == 422:
		return "invalid_request"
	case r.StatusCode >= 500:
		return "transient"
	case r.StatusCode >= 200 && r.StatusCode < 300:
		return ""
	}
	return "unexpected_status"
}
func (g *GitHub) Execute(ctx context.Context, o domain.Operation, attemptID string) domain.Execution {
	result := domain.Execution{Transport: domain.TransportAmbiguous, Category: "transport"}
	connected := WatchConnection(&ctx)
	p := o.Input.Payload
	response, e := g.request(ctx, "POST", "/issues", map[string]any{"title": p.Title, "body": p.Body + marker(o), "labels": []string{githubLabel}})
	if e != nil {
		if !connected.Load() {
			result.Transport, result.Category = domain.TransportNotSent, "connect"
		}
		return result
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<20))
	result.Transport = domain.TransportResponse
	result.HTTPStatus = response.StatusCode
	result.Category = githubCategory(response)
	result.RetryAfter = retryAfter(response.Header.Get("Retry-After"))
	if id := response.Header.Get("X-GitHub-Request-Id"); len(id) <= 128 {
		result.ProviderRequestID = id
	}
	return result
}

type githubIssue struct {
	Number      int64           `json:"number"`
	Title       string          `json:"title"`
	Body        *string         `json:"body"`
	PullRequest json.RawMessage `json:"pull_request"`
}

// Verify lists labelled issues updated since the operation was registered and
// matches the hidden operation marker. A truncated listing is never Complete.
func (g *GitHub) Verify(ctx context.Context, o domain.Operation, attempts []domain.Attempt) domain.Evidence {
	evidence := domain.Evidence{Source: "github_issues_list", ObservedAt: time.Now().UTC(), Entities: []domain.Entity{}}
	pages := g.MaxPages
	if pages <= 0 {
		pages = 10
	}
	query := url.Values{"state": {"all"}, "labels": {githubLabel}, "per_page": {"100"}, "sort": {"created"}, "direction": {"desc"}, "since": {o.CreatedAt.Add(-5 * time.Minute).UTC().Format(time.RFC3339)}}
	for page := 1; page <= pages; page++ {
		query.Set("page", strconv.Itoa(page))
		response, e := g.request(ctx, "GET", "/issues?"+query.Encode(), nil)
		if e != nil {
			return domain.Evidence{Source: evidence.Source, Category: "verification_transport", ObservedAt: time.Now().UTC()}
		}
		var issues []githubIssue
		e = json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&issues)
		next := strings.Contains(response.Header.Get("Link"), `rel="next"`)
		status := response.StatusCode
		category := githubCategory(response)
		wait := retryAfter(response.Header.Get("Retry-After"))
		response.Body.Close()
		if status != 200 {
			return domain.Evidence{Source: evidence.Source, Category: "verification_" + category, ObservedAt: time.Now().UTC(), RetryAfter: wait}
		}
		if e != nil {
			return domain.Evidence{Source: evidence.Source, Category: "invalid_evidence", ObservedAt: time.Now().UTC()}
		}
		for _, issue := range issues {
			if (len(issue.PullRequest) > 0 && string(issue.PullRequest) != "null") || issue.Body == nil {
				continue
			}
			m := markerPattern.FindStringSubmatch(*issue.Body)
			if m == nil || m[1] != o.ID {
				continue
			}
			customer, _ := url.QueryUnescape(m[2])
			observed := domain.Payload{Customer: customer, Title: issue.Title, Body: strings.TrimSuffix(*issue.Body, m[0])}
			evidence.Entities = append(evidence.Entities, domain.Entity{ID: "issue-" + strconv.FormatInt(issue.Number, 10), Fingerprint: domain.Digest(observed)})
		}
		if !next {
			evidence.Complete = true
			return evidence
		}
	}
	return evidence
}
