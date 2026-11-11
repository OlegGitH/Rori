// Package githubread reads repository facts from the GitHub REST API for a
// specialist: metadata, issues, pull requests, files and commits. It only
// sends GET requests and returns bounded, projected results. The caller
// supplies the HTTP client, so the organization's egress rules apply.
package githubread

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	defaultBaseURL = "https://api.github.com"
	maxBody        = 2 << 20
	maxFileText    = 12000
	maxBodyText    = 5000
	maxCommentText = 700
	maxTitle       = 200
	listSize       = 20
	maxEntries     = 100
)

// Resources a query may name.
var Resources = []string{"repo", "issues", "issue", "pulls", "pull", "file", "commits"}

// ErrRefused matches every read refused for a reason the caller can explain
// to the model: invalid input, a host that is not allowed, a missing or
// private repository, or an exhausted rate limit.
var ErrRefused = errors.New("github read refused")

func refuse(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrRefused, fmt.Sprintf(format, args...))
}

var (
	repoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_.-]{1,100}$`)
	refPattern  = regexp.MustCompile(`^[A-Za-z0-9._/-]{0,200}$`)
)

// Query names what to read. Number selects one issue or pull request; Path
// and Ref select a file, directory or commit history; State filters lists.
type Query struct {
	Repo     string `json:"repo"`
	Resource string `json:"resource"`
	Number   int    `json:"number"`
	Path     string `json:"path"`
	Ref      string `json:"ref"`
	State    string `json:"state"`
}

// Result is the saved observation of one read.
type Result struct {
	Repo      string    `json:"repo"`
	Resource  string    `json:"resource"`
	Source    string    `json:"source"`
	Data      any       `json:"data"`
	Truncated bool      `json:"truncated"`
	SHA256    string    `json:"sha256"`
	FetchedAt time.Time `json:"fetched_at"`
}

// Reader holds trusted construction inputs, never request-provided authority.
type Reader struct {
	// Client sends the requests. Redirects are never followed.
	Client *http.Client
	// Allow decides whether the API host may be read. Nil allows it.
	Allow func(ctx context.Context, host string) error
	// Token is an optional read-only credential. Every organization of the
	// installation reads with it, so it must not reach private repositories
	// that some of them may not see.
	Token   string
	BaseURL string
}

func clip(text string, limit int, truncated *bool) string {
	text = strings.ToValidUTF8(text, "�")
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	*truncated = true
	return string([]rune(text)[:limit])
}

// Read performs the query. Text fields come from repository users and are
// untrusted third-party content.
func (r *Reader) Read(ctx context.Context, q Query) (Result, error) {
	q.Repo, q.Path, q.Ref = strings.TrimSpace(q.Repo), strings.Trim(strings.TrimSpace(q.Path), "/"), strings.TrimSpace(q.Ref)
	if !repoPattern.MatchString(q.Repo) || strings.HasSuffix(q.Repo, "/.") || strings.HasSuffix(q.Repo, "/..") {
		return Result{}, refuse("repo must be owner/name")
	}
	if !refPattern.MatchString(q.Ref) || strings.Contains(q.Ref, "..") {
		return Result{}, refuse("ref must be a branch, tag or commit")
	}
	if len(q.Path) > 512 {
		return Result{}, refuse("path is too long")
	}
	var segments []string
	for _, segment := range strings.Split(q.Path, "/") {
		if segment == "." || segment == ".." || (segment == "" && q.Path != "") {
			return Result{}, refuse("path must be a plain repository path")
		}
		segments = append(segments, url.PathEscape(segment))
	}
	state := q.State
	if state == "" {
		state = "open"
	}
	if state != "open" && state != "closed" && state != "all" {
		return Result{}, refuse("state must be open, closed or all")
	}
	if (q.Resource == "issue" || q.Resource == "pull") && (q.Number < 1 || q.Number > 1<<30) {
		return Result{}, refuse("number must name the issue or pull request")
	}
	base := "/repos/" + q.Repo
	list := url.Values{"state": {state}, "per_page": {strconv.Itoa(listSize)}, "sort": {"updated"}, "direction": {"desc"}}
	result := Result{Repo: q.Repo, Resource: q.Resource, FetchedAt: time.Now().UTC()}
	digest := sha256.New()
	get := func(path string, target any) error {
		raw, err := r.get(ctx, path)
		if err != nil {
			return err
		}
		digest.Write(raw)
		if json.Unmarshal(raw, target) != nil {
			return errors.New("GitHub returned an unreadable answer")
		}
		return nil
	}
	var err error
	switch q.Resource {
	case "repo":
		result.Source = base
		var repo repository
		if err = get(result.Source, &repo); err == nil {
			repo.Description = clip(repo.Description, maxBodyText, &result.Truncated)
			result.Data = repo
		}
	case "issues":
		result.Source = base + "/issues?" + list.Encode()
		var issues []issue
		if err = get(result.Source, &issues); err == nil {
			result.Data = summaries(issues, &result.Truncated)
		}
	case "pulls":
		result.Source = base + "/pulls?" + list.Encode()
		var pulls []issue
		if err = get(result.Source, &pulls); err == nil {
			result.Data = summaries(pulls, &result.Truncated)
		}
	case "issue", "pull":
		kind := map[string]string{"issue": "/issues/", "pull": "/pulls/"}[q.Resource]
		result.Source = base + kind + strconv.Itoa(q.Number)
		var item issue
		if err = get(result.Source, &item); err != nil {
			break
		}
		detail := map[string]any{"item": summaries([]issue{item}, &result.Truncated)[0], "body": clip(item.Body, maxBodyText, &result.Truncated)}
		if q.Resource == "pull" {
			var files []struct {
				Filename  string `json:"filename"`
				Status    string `json:"status"`
				Additions int    `json:"additions"`
				Deletions int    `json:"deletions"`
			}
			if err = get(result.Source+"/files?per_page=30", &files); err != nil {
				break
			}
			detail["files"], detail["merged"], detail["additions"], detail["deletions"], detail["changed_files"] = files, item.Merged, item.Additions, item.Deletions, item.ChangedFiles
		} else {
			var comments []struct {
				User      account   `json:"user"`
				CreatedAt time.Time `json:"created_at"`
				Body      string    `json:"body"`
			}
			if err = get(result.Source+"/comments?per_page=8", &comments); err != nil {
				break
			}
			for i := range comments {
				comments[i].Body = clip(comments[i].Body, maxCommentText, &result.Truncated)
			}
			detail["comments"] = comments
		}
		result.Data = detail
	case "file":
		result.Source = base + "/contents/" + strings.Join(segments, "/")
		if q.Ref != "" {
			result.Source += "?" + url.Values{"ref": {q.Ref}}.Encode()
		}
		var raw json.RawMessage
		if err = get(result.Source, &raw); err == nil {
			result.Data, err = contents(raw, &result.Truncated)
		}
	case "commits":
		query := url.Values{"per_page": {strconv.Itoa(listSize)}}
		if q.Ref != "" {
			query.Set("sha", q.Ref)
		}
		if q.Path != "" {
			query.Set("path", q.Path)
		}
		result.Source = base + "/commits?" + query.Encode()
		var commits []struct {
			SHA    string `json:"sha"`
			Commit struct {
				Message string `json:"message"`
				Author  struct {
					Name string    `json:"name"`
					Date time.Time `json:"date"`
				} `json:"author"`
			} `json:"commit"`
		}
		if err = get(result.Source, &commits); err != nil {
			break
		}
		out := make([]map[string]any, 0, len(commits))
		for _, c := range commits {
			subject, _, _ := strings.Cut(c.Commit.Message, "\n")
			out = append(out, map[string]any{"sha": c.SHA, "subject": clip(subject, maxTitle, &result.Truncated), "author": clip(c.Commit.Author.Name, 80, &result.Truncated), "date": c.Commit.Author.Date})
		}
		result.Data = out
	default:
		return Result{}, refuse("resource must be one of %s", strings.Join(Resources, ", "))
	}
	if err != nil {
		return Result{}, err
	}
	result.SHA256 = hex.EncodeToString(digest.Sum(nil))
	return result, nil
}

type account struct {
	Login string `json:"login"`
}

type repository struct {
	FullName      string    `json:"full_name"`
	Description   string    `json:"description"`
	Private       bool      `json:"private"`
	Archived      bool      `json:"archived"`
	Fork          bool      `json:"fork"`
	DefaultBranch string    `json:"default_branch"`
	Language      string    `json:"language"`
	Stars         int       `json:"stargazers_count"`
	Forks         int       `json:"forks_count"`
	OpenIssues    int       `json:"open_issues_count"`
	License       *license  `json:"license"`
	Topics        []string  `json:"topics"`
	CreatedAt     time.Time `json:"created_at"`
	PushedAt      time.Time `json:"pushed_at"`
}

type license struct {
	SPDX string `json:"spdx_id"`
}

type issue struct {
	Number   int     `json:"number"`
	Title    string  `json:"title"`
	State    string  `json:"state"`
	Draft    bool    `json:"draft"`
	User     account `json:"user"`
	Comments int     `json:"comments"`
	Labels   []struct {
		Name string `json:"name"`
	} `json:"labels"`
	PullRequest  *struct{} `json:"pull_request"`
	Head         *branch   `json:"head"`
	Base         *branch   `json:"base"`
	Body         string    `json:"body"`
	Merged       bool      `json:"merged"`
	Additions    int       `json:"additions"`
	Deletions    int       `json:"deletions"`
	ChangedFiles int       `json:"changed_files"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type branch struct {
	Ref string `json:"ref"`
}

func summaries(items []issue, truncated *bool) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		labels := []string{}
		for _, label := range item.Labels {
			if len(labels) < 8 {
				labels = append(labels, clip(label.Name, 50, truncated))
			}
		}
		summary := map[string]any{"number": item.Number, "title": clip(item.Title, maxTitle, truncated), "state": item.State, "author": item.User.Login,
			"labels": labels, "comments": item.Comments, "created_at": item.CreatedAt, "updated_at": item.UpdatedAt}
		if item.PullRequest != nil || item.Head != nil {
			summary["pull_request"] = true
		}
		if item.Head != nil && item.Base != nil {
			summary["head"], summary["base"], summary["draft"] = item.Head.Ref, item.Base.Ref, item.Draft
		}
		out = append(out, summary)
	}
	return out
}

// contents projects a file or a directory listing.
func contents(raw json.RawMessage, truncated *bool) (any, error) {
	type entry struct {
		Name     string `json:"name"`
		Path     string `json:"path"`
		Type     string `json:"type"`
		Size     int    `json:"size"`
		SHA      string `json:"sha"`
		Encoding string `json:"encoding,omitempty"`
		Content  string `json:"content,omitempty"`
	}
	var entries []entry
	if json.Unmarshal(raw, &entries) == nil {
		if len(entries) > maxEntries {
			entries, *truncated = entries[:maxEntries], true
		}
		listing := make([]map[string]any, 0, len(entries))
		for _, e := range entries {
			listing = append(listing, map[string]any{"name": e.Name, "type": e.Type, "size": e.Size})
		}
		return map[string]any{"type": "directory", "entries": listing}, nil
	}
	var file entry
	if json.Unmarshal(raw, &file) != nil || file.Type != "file" {
		return nil, refuse("the path is not a file or directory that can be read")
	}
	if file.Encoding != "base64" {
		return nil, refuse("the file is too large to read through the contents API (%d bytes)", file.Size)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(file.Content, "\n", ""))
	if err != nil || !utf8.Valid(decoded) {
		return nil, refuse("the file is not text")
	}
	return map[string]any{"type": "file", "path": file.Path, "size": file.Size, "blob_sha": file.SHA, "text": clip(string(decoded), maxFileText, truncated)}, nil
}

func (r *Reader) get(ctx context.Context, path string) ([]byte, error) {
	base := r.BaseURL
	if base == "" {
		base = defaultBaseURL
	}
	target, err := url.Parse(base + path)
	if err != nil {
		return nil, refuse("the request could not be formed")
	}
	if r.Allow != nil {
		if err = r.Allow(ctx, target.Hostname()); err != nil {
			return nil, refuse("%s", err.Error())
		}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, refuse("the request could not be formed")
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	request.Header.Set("User-Agent", "rori-control-plane")
	if r.Token != "" {
		request.Header.Set("Authorization", "Bearer "+r.Token)
	}
	client := http.Client{Timeout: 20 * time.Second}
	if r.Client != nil {
		client = *r.Client
	}
	client.Jar = nil
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusOK:
	case response.StatusCode == http.StatusNotFound:
		return nil, refuse("not found, or the repository is private")
	case response.StatusCode == http.StatusMovedPermanently:
		return nil, refuse("the repository was renamed or moved; use its current owner/name")
	case response.StatusCode == http.StatusTooManyRequests, response.StatusCode == http.StatusForbidden && response.Header.Get("X-RateLimit-Remaining") == "0":
		return nil, refuse("the GitHub rate limit is exhausted; try again later")
	case response.StatusCode == http.StatusUnauthorized, response.StatusCode == http.StatusForbidden:
		return nil, refuse("GitHub denied access (HTTP %d)", response.StatusCode)
	default:
		return nil, fmt.Errorf("GitHub answered HTTP %d", response.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxBody {
		return nil, refuse("the answer is larger than %d bytes", maxBody)
	}
	return raw, nil
}
