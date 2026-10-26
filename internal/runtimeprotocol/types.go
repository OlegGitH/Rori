// Package runtimeprotocol contains credential-free wire contracts shared by the
// local connector and control plane. It does not load provider SDKs or secrets.
package runtimeprotocol

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var Reference = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)

func Provider(runtime string) string {
	switch runtime {
	case "codex":
		return "openai"
	case "claude":
		return "anthropic"
	case "gemini":
		return "google-gemini"
	}
	return ""
}
func ValidMode(mode string) bool { return mode == "read-only" || mode == "workspace-write" }

type Registration struct {
	ID            string `json:"id"`
	Runtime       string `json:"runtime"`
	Version       string `json:"version"`
	Model         string `json:"model,omitempty"`
	HostRef       string `json:"host_ref,omitempty"`
	AccountRef    string `json:"account_ref"`
	WorkspaceRef  string `json:"workspace_ref"`
	RequestedMode string `json:"requested_mode"`
	Hours         int    `json:"hours"`
	MaxTasks      int    `json:"max_tasks"`
	MaxChunks     int    `json:"max_chunks"`
	ChunkMinutes  int    `json:"chunk_minutes"`
	Instance      string `json:"instance"`
	AuthState     string `json:"auth_state"`
}

func (in Registration) Validate() error {
	if len(in.Model) > 128 || strings.ContainsAny(in.Model, "\x00\r\n") || (in.HostRef != "" && !Reference.MatchString(in.HostRef)) {
		return fmt.Errorf("invalid model or host reference")
	}
	if !Reference.MatchString(in.ID) || !Reference.MatchString(in.Instance) || Provider(in.Runtime) == "" || !Reference.MatchString(in.AccountRef) || !Reference.MatchString(in.WorkspaceRef) || len(in.Version) > 100 || !ValidMode(in.RequestedMode) {
		return fmt.Errorf("invalid worker identity or runtime")
	}
	if in.Hours < 1 || in.Hours > 7 || in.MaxTasks < 1 || in.MaxTasks > 50 || in.MaxChunks < 1 || in.MaxChunks > 20 || in.ChunkMinutes < 1 || in.ChunkMinutes > 60 {
		return fmt.Errorf("invalid finite worker policy")
	}
	if in.AuthState != "ready" && in.AuthState != "needs_sign_in" && in.AuthState != "missing_cli" && in.AuthState != "unsupported_version" {
		return fmt.Errorf("invalid sign-in state")
	}
	return nil
}

type Worker struct {
	ProjectID           string     `json:"project_id"`
	ObservedTokensTotal int64      `json:"observed_tokens_total"`
	ObservedTokenChunks int        `json:"observed_token_chunks"`
	QuotaBlocked        bool       `json:"quota_blocked"`
	ID                  string     `json:"id"`
	AgentID             string     `json:"agent_id"`
	Name                string     `json:"name"`
	Runtime             string     `json:"runtime"`
	Version             string     `json:"version"`
	Model               string     `json:"model"`
	HostRef             string     `json:"host_ref"`
	AccountRef          string     `json:"account_ref"`
	WorkspaceRef        string     `json:"workspace_ref"`
	RequestedMode       string     `json:"requested_mode"`
	AllowedMode         string     `json:"allowed_mode"`
	Hours               int        `json:"hours"`
	MaxTasks            int        `json:"max_tasks"`
	MaxChunks           int        `json:"max_chunks"`
	ChunkMinutes        int        `json:"chunk_minutes"`
	DesiredState        string     `json:"desired_state"`
	ObservedState       string     `json:"observed_state"`
	WaitingReason       string     `json:"waiting_reason"`
	PolicyVersion       int        `json:"policy_version"`
	RetryVersion        int        `json:"retry_version"`
	LastSeen            time.Time  `json:"last_seen"`
	StartedAt           *time.Time `json:"started_at"`
	DeadlineAt          *time.Time `json:"deadline_at"`
	CurrentTaskID       *string    `json:"current_task_id"`
	CurrentAttemptID    *string    `json:"current_attempt_id"`
	QuotaUntil          *time.Time `json:"quota_until"`
	TasksStarted        int        `json:"tasks_started"`
}
type Pulse struct {
	RetryVersion int        `json:"retry_version"`
	Instance     string     `json:"instance"`
	State        string     `json:"state"`
	Reason       string     `json:"reason"`
	AttemptID    string     `json:"attempt_id,omitempty"`
	TaskLease    string     `json:"task_lease,omitempty"`
	Release      bool       `json:"release,omitempty"`
	QuotaUntil   *time.Time `json:"quota_until,omitempty"`
}

func (in Pulse) Validate() bool {
	if !Reference.MatchString(in.Instance) {
		return false
	}
	switch in.State {
	case "ready", "working", "paused", "stopped", "needs_sign_in", "missing_cli", "unsupported_version", "waiting_quota", "blocked", "interrupted", "window_complete":
	default:
		return false
	}
	switch in.Reason {
	case "", "quota", "sign_in", "client_error", "invalid_report", "lease_lost", "window_end", "operator_stop", "chunk_timeout", "output_limit", "configuration", "permission_change":
	default:
		return false
	}
	return in.QuotaUntil == nil || in.QuotaUntil.Before(time.Now().Add(7*24*time.Hour))
}

type ClaimInput struct {
	Instance string `json:"instance"`
	TaskID   string `json:"task_id"`
	Key      string `json:"operation_key"`
}
type Manifest struct {
	Schema         int      `json:"schema"`
	Runtime        string   `json:"runtime"`
	WorkerID       string   `json:"worker_id"`
	AttemptID      string   `json:"attempt_id"`
	SessionID      string   `json:"session_id,omitempty"`
	WorkspaceRef   string   `json:"workspace_ref"`
	Mode           string   `json:"mode"`
	PolicyVersion  int      `json:"policy_version"`
	Phase          string   `json:"phase"`
	BaseRevision   string   `json:"base_revision,omitempty"`
	ChangesHash    string   `json:"changes_hash,omitempty"`
	TokensObserved *int64   `json:"tokens_observed,omitempty"`
	ChangedFiles   []string `json:"changed_files,omitempty"`
	CompletedSteps []string `json:"completed_steps,omitempty"`
}

func (in Manifest) Validate() bool {
	if in.Schema != 1 || Provider(in.Runtime) == "" || !Reference.MatchString(in.WorkerID) || !Reference.MatchString(in.AttemptID) || !Reference.MatchString(in.WorkspaceRef) || !ValidMode(in.Mode) || in.PolicyVersion < 1 {
		return false
	}
	if in.SessionID != "" && !Reference.MatchString(in.SessionID) {
		return false
	}
	switch in.Phase {
	case "started", "progress", "completed", "checkpoint", "blocked", "quota", "interrupted":
	default:
		return false
	}
	if len(in.BaseRevision) > 128 || len(in.ChangesHash) > 128 || len(in.ChangedFiles) > 30 || len(in.CompletedSteps) > 20 {
		return false
	}
	if in.TokensObserved != nil && (*in.TokensObserved < 0 || *in.TokensObserved > 1000000000) {
		return false
	}
	for _, list := range [][]string{in.ChangedFiles, in.CompletedSteps} {
		for _, v := range list {
			if len(v) > 1000 || strings.ContainsRune(v, 0) {
				return false
			}
		}
	}
	return true
}

type Task struct {
	ID           string          `json:"id"`
	Ref          string          `json:"ref"`
	AgentID      string          `json:"agent_id"`
	ProjectID    string          `json:"project_id"`
	Title        string          `json:"title"`
	Instructions string          `json:"instructions"`
	Criteria     []string        `json:"criteria"`
	Status       string          `json:"status"`
	LeaseActive  bool            `json:"lease_active"`
	Context      json.RawMessage `json:"context"`
}
type Progress struct {
	Summary       string    `json:"summary"`
	NextSteps     string    `json:"next_steps"`
	Artifacts     []string  `json:"artifacts"`
	Tests         []string  `json:"tests"`
	Lease         string    `json:"lease"`
	Key           string    `json:"operation_key"`
	UsageReported bool      `json:"usage_reported"`
	Manifest      *Manifest `json:"runtime_manifest,omitempty"`
}
type Entry struct {
	ID      string       `json:"id"`
	Kind    string       `json:"kind"`
	Actor   string       `json:"actor,omitempty"`
	Payload EntryPayload `json:"payload"`
}

// Historical entries include operator reviews and handovers, not only model
// progress. Keep their typed context when decoding a claim; otherwise a retry
// silently loses the corrections that caused it to be requested.
// This is read-side context, not an extension of the guest write protocol.
type EntryPayload struct {
	Progress
	Note            string `json:"note,omitempty"`
	Decision        string `json:"decision,omitempty"`
	ReportID        string `json:"report_id,omitempty"`
	SourceWorkerID  string `json:"source_worker_id,omitempty"`
	TargetWorkerID  string `json:"target_worker_id,omitempty"`
	AgentID         string `json:"agent_id,omitempty"`
	ExpectedAgentID string `json:"expected_agent_id,omitempty"`
	Reason          string `json:"reason,omitempty"`
	CheckpointID    string `json:"checkpoint_id,omitempty"`
	PolicyVersion   int64  `json:"policy_version,omitempty"`
	Automatic       bool   `json:"automatic,omitempty"`
}
type Claim struct {
	Task           Task            `json:"task"`
	Lease          string          `json:"lease"`
	Entries        []Entry         `json:"entries"`
	ProjectContext json.RawMessage `json:"project_context"`
}
type RuntimeClaim struct {
	AttemptID string `json:"attempt_id"`
	Worker    Worker `json:"worker"`
	Claim     Claim  `json:"claim"`
}
