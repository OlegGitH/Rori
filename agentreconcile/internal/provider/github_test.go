package provider

import (
	"agentreconcile/internal/domain"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// fakeGitHub models the parts of the GitHub issues API the connector relies on,
// including a lost create response and a lagging listing.
type fakeGitHub struct {
	mu        sync.Mutex
	issues    []githubIssue
	dropNext  bool
	hideReads int
	pageSize  int
	created   int
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer synthetic-github-token-0123456789" || r.Header.Get("X-GitHub-Api-Version") == "" {
		w.WriteHeader(401)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.Method == "POST" && r.URL.Path == "/repos/acme/sandbox/issues":
		var in struct {
			Title  string   `json:"title"`
			Body   string   `json:"body"`
			Labels []string `json:"labels"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil || len(in.Labels) != 1 || in.Labels[0] != githubLabel {
			w.WriteHeader(422)
			return
		}
		f.created++
		body := in.Body
		f.issues = append([]githubIssue{{Number: int64(7580 + f.created), Title: in.Title, Body: &body}}, f.issues...)
		if f.dropNext {
			f.dropNext = false
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close()
			return
		}
		w.Header().Set("X-GitHub-Request-Id", "GH-REQ-1")
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(f.issues[0])
	case r.Method == "GET" && r.URL.Path == "/repos/acme/sandbox/issues":
		if r.URL.Query().Get("labels") != githubLabel || r.URL.Query().Get("state") != "all" {
			w.WriteHeader(400)
			return
		}
		visible := f.issues
		if f.hideReads > 0 {
			f.hideReads--
			visible = nil
		}
		size := f.pageSize
		if size == 0 {
			size = 100
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		start := (page - 1) * size
		end := min(start+size, len(visible))
		if start > len(visible) {
			start = len(visible)
		}
		if end < len(visible) {
			w.Header().Set("Link", fmt.Sprintf(`<https://api.github.com/x?page=%d>; rel="next"`, page+1))
		}
		_ = json.NewEncoder(w).Encode(visible[start:end])
	default:
		w.WriteHeader(404)
	}
}

// Created reads the create counter under the lock; handlers may still be
// running when a client observes a dropped connection.
func (f *fakeGitHub) Created() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.created
}

// With mutates the fake under its lock.
func (f *fakeGitHub) With(change func(*fakeGitHub)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

func githubFixture(t *testing.T) (*fakeGitHub, *GitHub, domain.Operation) {
	t.Helper()
	fake := &fakeGitHub{}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	g := &GitHub{BaseURL: server.URL, Repo: "acme/sandbox", Token: "synthetic-github-token-0123456789", Client: &http.Client{Timeout: time.Second}}
	o := domain.Operation{ID: uuid.NewString(), CreatedAt: time.Now().UTC(), Input: domain.Input{Payload: domain.Payload{Customer: "customer 104 --> x", Title: "Failed payment", Body: "Card declined twice."}}}
	return fake, g, o
}

func TestGitHubSuccessIsVerifiedByMarker(t *testing.T) {
	fake, g, o := githubFixture(t)
	other := "unrelated issue"
	fake.With(func(f *fakeGitHub) {
		f.issues = append(f.issues, githubIssue{Number: 1, Title: "Other", Body: &other}, githubIssue{Number: 2, Title: "PR", Body: &other, PullRequest: json.RawMessage(`{}`)})
	})
	result := g.Execute(context.Background(), o, uuid.NewString())
	if result.Transport != domain.TransportResponse || result.HTTPStatus != 201 || result.Category != "" || result.ProviderRequestID != "GH-REQ-1" {
		t.Fatal(result)
	}
	evidence := g.Verify(context.Background(), o, nil)
	if !evidence.Complete || len(evidence.Entities) != 1 || evidence.Entities[0].Fingerprint != domain.Digest(o.Input.Payload) {
		t.Fatalf("%+v", evidence)
	}
	o.State = domain.Verifying
	o.Attempts, o.Deadline, o.Input.Policy = 1, time.Now().Add(time.Hour), domain.Policy{MaxAttempts: 3, MaxChecks: 6}
	if d := domain.Decide(o, []domain.Attempt{{Transport: domain.TransportResponse}}, g.Capabilities(), evidence, time.Now().UTC()); d.State != domain.Completed {
		t.Fatal(d)
	}
}

func TestGitHubLostResponseIsAmbiguousAndNeverRetried(t *testing.T) {
	fake, g, o := githubFixture(t)
	fake.With(func(f *fakeGitHub) { f.dropNext, f.hideReads = true, 1 })
	result := g.Execute(context.Background(), o, uuid.NewString())
	if result.Transport != domain.TransportAmbiguous || fake.Created() != 1 {
		t.Fatal(result, fake.Created())
	}
	o.Attempts, o.Deadline, o.Input.Policy = 1, time.Now().Add(time.Hour), domain.Policy{MaxAttempts: 3, MaxChecks: 6}
	attempts := []domain.Attempt{{Transport: result.Transport}}
	lagging := g.Verify(context.Background(), o, attempts)
	if d := domain.Decide(o, attempts, g.Capabilities(), lagging, time.Now().UTC()); d.State != domain.Unknown || len(lagging.Entities) != 0 {
		t.Fatal("lagging listing treated as proof", d, lagging)
	}
	found := g.Verify(context.Background(), o, attempts)
	if d := domain.Decide(o, attempts, g.Capabilities(), found, time.Now().UTC()); d.State != domain.Completed || fake.Created() != 1 {
		t.Fatal(d, fake.Created())
	}
}

func TestGitHubPaginationAndTruncation(t *testing.T) {
	fake, g, o := githubFixture(t)
	g.Execute(context.Background(), o, uuid.NewString())
	fake.With(func(f *fakeGitHub) {
		for i := 0; i < 5; i++ {
			body := "filler"
			f.issues = append([]githubIssue{{Number: int64(100 + i), Title: "Filler", Body: &body}}, f.issues...)
		}
		f.pageSize = 2
	})
	if e := g.Verify(context.Background(), o, nil); !e.Complete || len(e.Entities) != 1 {
		t.Fatalf("paged lookup %+v", e)
	}
	g.MaxPages = 2
	if e := g.Verify(context.Background(), o, nil); e.Complete || len(e.Entities) != 0 {
		t.Fatalf("truncated lookup must be incomplete %+v", e)
	}
}

func TestGitHubEditedIssueDoesNotMatch(t *testing.T) {
	fake, g, o := githubFixture(t)
	g.Execute(context.Background(), o, uuid.NewString())
	fake.With(func(f *fakeGitHub) { f.issues[0].Title = "Edited by a human" })
	e := g.Verify(context.Background(), o, nil)
	o.Deadline, o.Input.Policy = time.Now().Add(time.Hour), domain.Policy{MaxAttempts: 3, MaxChecks: 6}
	if d := domain.Decide(o, nil, g.Capabilities(), e, time.Now().UTC()); d.State != domain.Manual {
		t.Fatal(d)
	}
}

func TestGitHubFailureClassification(t *testing.T) {
	for _, tc := range []struct {
		status  int
		headers map[string]string
		want    string
	}{{429, nil, "rate_limit"}, {403, map[string]string{"X-RateLimit-Remaining": "0"}, "rate_limit"}, {403, nil, "authentication"}, {422, nil, "invalid_request"}, {502, nil, "transient"}, {201, nil, ""}, {302, nil, "unexpected_status"}} {
		r := &http.Response{StatusCode: tc.status, Header: http.Header{}}
		for k, v := range tc.headers {
			r.Header.Set(k, v)
		}
		if got := githubCategory(r); got != tc.want {
			t.Fatal(tc.status, got)
		}
	}
	_, g, o := githubFixture(t)
	g.BaseURL = "http://127.0.0.1:1"
	if r := g.Execute(context.Background(), o, uuid.NewString()); r.Transport != domain.TransportNotSent {
		t.Fatal("refused connection must be provably not sent", r)
	}
}

// TestGitHubLive runs only against a sandbox repository the operator names
// explicitly. It creates one real issue and is skipped by default.
func TestGitHubLive(t *testing.T) {
	repo, token := os.Getenv("AR_GITHUB_LIVE_REPO"), os.Getenv("AR_GITHUB_LIVE_TOKEN")
	if repo == "" || token == "" {
		t.Skip("set AR_GITHUB_LIVE_REPO and AR_GITHUB_LIVE_TOKEN to run against a sandbox repository")
	}
	g := &GitHub{BaseURL: "https://api.github.com", Repo: repo, Token: token, Client: &http.Client{Timeout: 10 * time.Second}}
	o := domain.Operation{ID: uuid.NewString(), CreatedAt: time.Now().UTC(), Input: domain.Input{Payload: domain.Payload{Customer: "synthetic-104", Title: "AgentReconcile live connector test", Body: "Synthetic test issue; safe to close."}}}
	if r := g.Execute(context.Background(), o, uuid.NewString()); r.HTTPStatus != 201 {
		t.Fatal(r)
	}
	for i := 0; i < 10; i++ {
		if e := g.Verify(context.Background(), o, nil); len(e.Entities) == 1 && e.Entities[0].Fingerprint == domain.Digest(o.Input.Payload) {
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("live issue not observed within 10s")
}
