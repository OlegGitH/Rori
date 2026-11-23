// Package cyberguard defines bounded contracts shared by collection,
// investigation and approved protection. Model text never grants authority.
package cyberguard

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"
)

const MaxBatchEvents = 64

var ErrInvalid = errors.New("invalid CyberGuard input")
var Vendors = []string{"native", "application", "crowdsec", "wazuh", "suricata", "gateway", "verifier"}

func Has(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
func Digest(value any) string {
	raw, _ := json.Marshal(value)
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var normalized any
	if decoder.Decode(&normalized) == nil {
		raw, _ = json.Marshal(normalized)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

type ObservationInput struct {
	SourceID   string            `json:"source_id"`
	Kind       string            `json:"kind"`
	OccurredAt time.Time         `json:"occurred_at"`
	Severity   string            `json:"severity"`
	Summary    string            `json:"summary"`
	Attributes map[string]string `json:"attributes"`
	Synthetic  bool              `json:"synthetic"`
}

func (o ObservationInput) Validate(now time.Time) error {
	if strings.TrimSpace(o.SourceID) == "" || len(o.SourceID) > 160 || !Has([]string{"http.request", "auth.failed", "identity.changed", "file.changed", "network.alert", "process.alert", "vendor.alert", "source.health"}, o.Kind) || !Has([]string{"info", "low", "medium", "high", "critical"}, o.Severity) || o.OccurredAt.IsZero() || o.OccurredAt.After(now.Add(5*time.Minute)) || o.OccurredAt.Before(now.Add(-30*24*time.Hour)) || len(o.Summary) > 2000 || len(o.Attributes) > 24 {
		return ErrInvalid
	}
	for key, value := range o.Attributes {
		if len(key) > 80 || len(value) > 1000 || Has([]string{"token", "authorization", "password", "api_key", "cookie", "secret", "raw_body"}, strings.ToLower(key)) {
			return fmt.Errorf("%w: unbounded or secret-bearing attributes", ErrInvalid)
		}
	}
	return nil
}

type Batch struct {
	Key      string             `json:"operation_key"`
	Sequence int64              `json:"sequence"`
	Events   []ObservationInput `json:"events"`
}

func (b Batch) Validate(now time.Time) error {
	if b.Key == "" || len(b.Key) > 160 || b.Sequence < 1 || len(b.Events) > MaxBatchEvents {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for _, o := range b.Events {
		if err := o.Validate(now); err != nil {
			return err
		}
		if seen[o.SourceID] {
			return ErrInvalid
		}
		seen[o.SourceID] = true
	}
	return nil
}

type CollectorInput struct {
	AssetID          string `json:"asset_id"`
	ProjectID        string `json:"project_id"`
	Name             string `json:"name"`
	Vendor           string `json:"vendor"`
	HeartbeatSeconds int    `json:"heartbeat_seconds"`
}

func (c *CollectorInput) Validate() error {
	if c.HeartbeatSeconds == 0 {
		c.HeartbeatSeconds = 60
	}
	if c.AssetID == "" || c.ProjectID == "" || strings.TrimSpace(c.Name) == "" || len(c.Name) > 120 || !Has(Vendors, c.Vendor) || c.HeartbeatSeconds < 15 || c.HeartbeatSeconds > 3600 {
		return ErrInvalid
	}
	return nil
}

type Collector struct {
	ID  string `json:"id"`
	Ref string `json:"ref"`
	CollectorInput
	Status       string     `json:"status"`
	LastSequence int64      `json:"last_sequence"`
	LastSeen     *time.Time `json:"last_seen"`
	LastEventAt  *time.Time `json:"last_event_at"`
	LastError    string     `json:"last_error"`
	CreatedAt    time.Time  `json:"created_at"`
	Token        string     `json:"token,omitempty"`
}
type Observation struct {
	ID          string `json:"id"`
	Ref         string `json:"ref"`
	AssetID     string `json:"asset_id"`
	CollectorID string `json:"collector_id"`
	ProjectID   string `json:"project_id"`
	ObservationInput
	Hash       string    `json:"hash"`
	ReceivedAt time.Time `json:"received_at"`
}
type Acknowledgement struct {
	CollectorID string   `json:"collector_id"`
	Sequence    int64    `json:"sequence"`
	EventIDs    []string `json:"event_ids"`
	Duplicate   bool     `json:"duplicate"`
}
type EvidenceManifest struct {
	ID        string          `json:"id"`
	Ref       string          `json:"ref"`
	CaseID    string          `json:"case_id,omitempty"`
	ProjectID string          `json:"project_id"`
	Digest    string          `json:"digest"`
	Content   json.RawMessage `json:"content"`
	CreatedAt time.Time       `json:"created_at"`
}
type CaseInput struct {
	ProjectID      string   `json:"project_id"`
	Title          string   `json:"title"`
	AssetIDs       []string `json:"asset_ids"`
	ObservationIDs []string `json:"observation_ids"`
	Summary        string   `json:"summary"`
	Key            string   `json:"operation_key"`
}

func (c CaseInput) Validate() error {
	if c.ProjectID == "" || strings.TrimSpace(c.Title) == "" || len(c.Title) > 200 || c.Key == "" || len(c.Key) > 160 || len(c.AssetIDs) < 1 || len(c.AssetIDs) > 16 || len(c.ObservationIDs) > 64 || len(c.Summary) > 4000 {
		return ErrInvalid
	}
	return nil
}

type Case struct {
	ID  string `json:"id"`
	Ref string `json:"ref"`
	CaseInput
	Status     string    `json:"status"`
	EvidenceID string    `json:"evidence_id"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}
type PatternInput struct {
	ProjectID     string `json:"project_id"`
	Name          string `json:"name"`
	Kind          string `json:"event_kind"`
	Threshold     int    `json:"threshold"`
	WindowSeconds int    `json:"window_seconds"`
	Severity      string `json:"severity"`
	Technique     string `json:"technique"`
	Rationale     string `json:"rationale"`
	Key           string `json:"operation_key"`
}

func (p PatternInput) Validate() error {
	if p.ProjectID == "" || strings.TrimSpace(p.Name) == "" || len(p.Name) > 160 || !Has([]string{"auth.failed", "network.alert", "file.changed", "process.alert", "vendor.alert"}, p.Kind) || p.Threshold < 1 || p.Threshold > 1000 || p.WindowSeconds < 10 || p.WindowSeconds > 86400 || !Has([]string{"low", "medium", "high", "critical"}, p.Severity) || len(p.Technique) > 80 || len(p.Rationale) > 4000 || p.Key == "" || len(p.Key) > 160 {
		return ErrInvalid
	}
	return nil
}

type Pattern struct {
	ID  string `json:"id"`
	Ref string `json:"ref"`
	PatternInput
	Revision  int       `json:"revision"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}
type ProposalInput struct {
	ProjectID       string `json:"project_id"`
	CaseID          string `json:"case_id"`
	AssetID         string `json:"asset_id"`
	EvidenceID      string `json:"evidence_id"`
	Action          string `json:"action"`
	Address         string `json:"address"`
	DurationSeconds int    `json:"duration_seconds"`
	LimitPerMinute  int    `json:"limit_per_minute"`
	Reason          string `json:"reason"`
	Key             string `json:"operation_key"`
}

func (p *ProposalInput) Validate() error {
	if p.DurationSeconds == 0 {
		p.DurationSeconds = 600
	}
	addr, err := netip.ParseAddr(p.Address)
	if err != nil || addr.IsUnspecified() || addr.IsMulticast() || p.ProjectID == "" || p.CaseID == "" || p.AssetID == "" || p.EvidenceID == "" || !Has([]string{"block_ip", "rate_limit"}, p.Action) || p.DurationSeconds < 30 || p.DurationSeconds > 3600 || strings.TrimSpace(p.Reason) == "" || len(p.Reason) > 2000 || p.Key == "" || len(p.Key) > 160 {
		return ErrInvalid
	}
	p.Address = addr.Unmap().String()
	if p.Action == "rate_limit" && (p.LimitPerMinute < 1 || p.LimitPerMinute > 600) {
		return ErrInvalid
	}
	if p.Action == "block_ip" {
		p.LimitPerMinute = 0
	}
	return nil
}

type Proposal struct {
	ID  string `json:"id"`
	Ref string `json:"ref"`
	ProposalInput
	Hash        string     `json:"proposal_hash"`
	Synthetic   bool       `json:"synthetic"`
	ApprovalID  string     `json:"approval_id"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	ExpiresAt   time.Time  `json:"expires_at"`
	ApprovedBy  string     `json:"approved_by,omitempty"`
	ActiveUntil *time.Time `json:"active_until"`
	LastError   string     `json:"last_error"`
}
type Receipt struct {
	ID           string          `json:"id"`
	Ref          string          `json:"ref"`
	ProposalID   string          `json:"proposal_id"`
	Operation    string          `json:"operation"`
	PreviousHash string          `json:"previous_hash"`
	Hash         string          `json:"hash"`
	PublicKey    string          `json:"public_key"`
	Signature    string          `json:"signature"`
	Evidence     json.RawMessage `json:"evidence"`
	CreatedAt    time.Time       `json:"created_at"`
}
type IntegrationInput struct {
	ProjectID   string `json:"project_id"`
	Vendor      string `json:"vendor"`
	Name        string `json:"name"`
	AssetID     string `json:"asset_id"`
	CollectorID string `json:"collector_id"`
	Notes       string `json:"notes"`
}
type Integration struct {
	ID  string `json:"id"`
	Ref string `json:"ref"`
	IntegrationInput
	Status     string     `json:"status"`
	LastTestAt *time.Time `json:"last_test_at"`
	LastError  string     `json:"last_error"`
	CreatedAt  time.Time  `json:"created_at"`
}
type Schedule struct {
	ProjectID       string    `json:"project_id"`
	AgentID         string    `json:"agent_id"`
	Enabled         bool      `json:"enabled"`
	IntervalMinutes int       `json:"interval_minutes"`
	LastTaskID      string    `json:"last_task_id"`
	NextAt          time.Time `json:"next_at"`
	Mode            string    `json:"mode"`
}
