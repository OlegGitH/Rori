package connector

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const MaxOutput = 16 * 1024 * 1024

// Report is generated content, not a grant of authority or proof of test execution.
type Report struct {
	Status    string   `json:"status"`
	Summary   string   `json:"summary"`
	NextSteps string   `json:"next_steps"`
	Tests     []string `json:"tests"`
	Artifacts []string `json:"artifacts"`
}

func (r Report) Validate() bool {
	if r.Status != "completed" && r.Status != "checkpoint" && r.Status != "blocked" {
		return false
	}
	if strings.TrimSpace(r.Summary) == "" || len(r.Summary) > maxReportSummary || len(r.NextSteps) > maxReportNextSteps || len(r.Tests) > maxReportItems || len(r.Artifacts) > maxReportItems {
		return false
	}
	for _, list := range [][]string{r.Tests, r.Artifacts} {
		for _, v := range list {
			if len(v) > maxReportItem {
				return false
			}
		}
	}
	return r.Status != "checkpoint" || strings.TrimSpace(r.NextSteps) != ""
}

type Snapshot struct {
	SessionID string
	Text      string
	Tokens    *int64
	ErrorCode string
	Events    int
}
type Running interface {
	Snapshot() Snapshot
	Done() <-chan error
	Stop()
}
type Runner interface {
	Start(context.Context, CommandSpec) (Running, error)
}
type ProcessRunner struct{}
type process struct {
	mu       sync.Mutex
	snapshot Snapshot
	done     chan error
	cancel   context.CancelFunc
}

func (p *process) Snapshot() Snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.snapshot
	if out.Tokens != nil {
		copy := *out.Tokens
		out.Tokens = &copy
	}
	return out
}
func (p *process) Done() <-chan error { return p.done }
func (p *process) Stop()              { p.cancel() }

type limitedBuffer struct {
	mu sync.Mutex
	bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(data)
	remaining := b.limit - b.Buffer.Len()
	if remaining > 0 {
		if remaining > n {
			remaining = n
		}
		_, _ = b.Buffer.Write(data[:remaining])
	}
	return n, nil
}
func (b *limitedBuffer) String() string { b.mu.Lock(); defer b.mu.Unlock(); return b.Buffer.String() }
func (ProcessRunner) Start(ctx context.Context, spec CommandSpec) (Running, error) {
	child, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(child, spec.Name, spec.Args...)
	cmd.Env = spec.Env
	cmd.Dir = spec.Dir
	cmd.Stdin = strings.NewReader(spec.Input)
	var stderr limitedBuffer
	stderr.limit = 32768
	cmd.Stderr = &stderr
	output, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	prepareProcess(cmd)
	if err = cmd.Start(); err != nil {
		cancel()
		return nil, errors.New("cannot start local CLI")
	}
	rawCleanup, err := containProcess(cmd)
	if err != nil {
		cancel()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, errors.New("cannot establish local process containment")
	}
	var once sync.Once
	cleanup := func() { once.Do(rawCleanup) }
	go func() { <-child.Done(); cleanup() }()
	p := &process{done: make(chan error, 1), cancel: cancel}
	go func() {
		defer cleanup()
		defer cancel()
		scanErr := p.read(spec.Name, output)
		if scanErr != nil {
			cancel()
		}
		waitErr := cmd.Wait()
		p.mu.Lock()
		if waitErr != nil && p.snapshot.ErrorCode == "" {
			p.snapshot.ErrorCode = ClassifyFailure(stderr.String())
		}
		p.mu.Unlock()
		if scanErr != nil {
			p.done <- scanErr
		} else if waitErr != nil {
			p.done <- errors.New("local CLI exited without success")
		} else {
			p.done <- nil
		}
		close(p.done)
	}()
	return p, nil
}
func (p *process) read(kind string, source io.Reader) error {
	scanner := bufio.NewScanner(io.LimitReader(source, MaxOutput+1))
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	count := 0
	for scanner.Scan() {
		line := scanner.Bytes()
		count += len(line) + 1
		if count > MaxOutput {
			p.mu.Lock()
			p.snapshot.ErrorCode = "output_limit"
			p.mu.Unlock()
			return errors.New("CLI output limit exceeded")
		}
		p.mu.Lock()
		parseEvent(kind, line, &p.snapshot)
		p.mu.Unlock()
	}
	return scanner.Err()
}
func ClassifyFailure(message string) string {
	lower := strings.ToLower(message)
	for _, part := range []string{"unauthorized", "not logged in", "authentication", "sign in", "login required", "failed to authenticate", "oauth session expired", "refresh token expired", "refresh token has expired", "401"} {
		if strings.Contains(lower, part) {
			return "sign_in"
		}
	}
	for _, part := range []string{"usage limit", "usage_limit_reached", "rate limit", "rate_limit_exceeded", "rate_limit_error", "quota", "resource_exhausted", "429"} {
		if strings.Contains(lower, part) {
			return "quota"
		}
	}
	return "client_error"
}
func parseEvent(kind string, line []byte, s *Snapshot) {
	var event map[string]json.RawMessage
	if json.Unmarshal(line, &event) != nil {
		return
	}
	s.Events++
	var typ string
	_ = json.Unmarshal(event["type"], &typ)
	text := func(key string) string { var value string; _ = json.Unmarshal(event[key], &value); return value }
	if sid := text("session_id"); sid != "" {
		s.SessionID = sid
	}
	if sid := text("thread_id"); sid != "" {
		s.SessionID = sid
	}
	switch kind {
	case "codex":
		if typ == "item.completed" {
			var item struct {
				Type string `json:"type"`
				Text string `json:"text"`
			}
			if json.Unmarshal(event["item"], &item) == nil && item.Type == "agent_message" {
				s.Text = item.Text
			}
		}
		if typ == "turn.completed" {
			readUsage(event["usage"], s)
		}
	case "claude":
		if typ == "assistant" {
			var message struct {
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			}
			if json.Unmarshal(event["message"], &message) == nil {
				for _, content := range message.Content {
					if content.Type == "text" {
						s.Text = content.Text
					}
				}
			}
		}
		if typ == "result" {
			if result := text("result"); result != "" {
				s.Text = result
			}
			if raw := event["structured_output"]; len(raw) > 0 && string(raw) != "null" {
				s.Text = string(raw)
			}
			readUsage(event["usage"], s)
			var bad bool
			_ = json.Unmarshal(event["is_error"], &bad)
			if bad {
				s.ErrorCode = ClassifyFailure(string(event["result"]) + " " + string(event["errors"]))
			}
		}
	case "gemini":
		if typ == "message" && text("role") == "assistant" {
			var delta bool
			_ = json.Unmarshal(event["delta"], &delta)
			if delta {
				s.Text += text("content")
			} else {
				s.Text = text("content")
			}
		}
		if typ == "result" {
			readUsage(event["stats"], s)
			if text("status") == "error" {
				s.ErrorCode = ClassifyFailure(string(event["error"]))
			}
		}
	}
	if typ == "error" || typ == "turn.failed" {
		s.ErrorCode = ClassifyFailure(string(event["error"]) + " " + string(event["message"]))
	}
	if len(s.Text) > 32000 {
		s.Text = s.Text[:32000]
	}
}
func readUsage(raw json.RawMessage, s *Snapshot) {
	var usage map[string]int64
	if json.Unmarshal(raw, &usage) != nil {
		return
	}
	total, ok := usage["total_tokens"]
	if !ok {
		input, i := usage["input_tokens"]
		output, o := usage["output_tokens"]
		if !i && !o {
			return
		}
		total = input + output
	}
	if total >= 0 && total <= 1000000000 {
		s.Tokens = &total
	}
}
func DecodeReport(text string) (Report, error) {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```json\n") {
		text = strings.TrimSuffix(strings.TrimPrefix(text, "```json\n"), "```")
	} else if strings.HasPrefix(text, "```\n") {
		text = strings.TrimSuffix(strings.TrimPrefix(text, "```\n"), "```")
	}
	var report Report
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&report); err != nil {
		return report, errors.New("CLI did not return the required report JSON")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF || !report.Validate() {
		return report, fmt.Errorf("invalid bounded report")
	}
	return report, nil
}

// Default interval stays well below both the 90-second process lease and five-minute task lease.
const PulseInterval = 10 * time.Second
