package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type Role string

const (
	Research    Role = "research"
	Engineering Role = "engineering"
	Critic      Role = "critic"
)

type JobStatus string

const (
	Planned          JobStatus = "planned"
	Queued           JobStatus = "queued"
	Running          JobStatus = "running"
	Waiting          JobStatus = "waiting"
	ApprovalRequired JobStatus = "approval_required"
	Completed        JobStatus = "completed"
	Failed           JobStatus = "failed"
)

// Report is the common, validated contract between specialists and Rori.
// Evidence is supplied context or explicitly identified model knowledge in V0.1.
type Report struct {
	Summary       string   `json:"summary"`
	Findings      []string `json:"findings"`
	Evidence      []string `json:"evidence"`
	Uncertainties []string `json:"uncertainties"`
	FollowUps     []string `json:"follow_ups"`
	// Score and Verdict are a critic's rating of the reviewed work: 0-10 and
	// accept, revise, or reject. The model steward learns route quality
	// from them.
	Score   *float64 `json:"score,omitempty"`
	Verdict string   `json:"verdict,omitempty"`
}

func (r Report) Validate() error {
	if strings.TrimSpace(r.Summary) == "" {
		return errors.New("report summary is empty")
	}
	if r.Score != nil && (*r.Score < 0 || *r.Score > 10) {
		return errors.New("report score must be between 0 and 10")
	}
	if r.Verdict != "" && r.Verdict != "accept" && r.Verdict != "revise" && r.Verdict != "reject" {
		return errors.New("report verdict must be accept, revise, or reject")
	}
	for _, list := range [][]string{r.Findings, r.Evidence, r.Uncertainties, r.FollowUps} {
		if list == nil {
			return errors.New("report arrays must be present and non-null")
		}
		for _, item := range list {
			if strings.TrimSpace(item) == "" {
				return errors.New("report contains an empty item")
			}
		}
	}
	return nil
}

type Job struct {
	ID              string    `json:"id"`
	RunID           string    `json:"run_id"`
	ParentJobID     string    `json:"parent_job_id,omitempty"`
	ProjectID       string    `json:"project_id,omitempty"`
	Objective       string    `json:"objective"`
	Context         string    `json:"context"`
	AssignedRole    Role      `json:"assigned_role"`
	Status          JobStatus `json:"status"`
	Priority        int       `json:"priority"`
	SuccessCriteria []string  `json:"success_criteria"`
	AllowedTools    []string  `json:"allowed_tools"`
	Result          *Report   `json:"result,omitempty"`
	Error           string    `json:"error,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// Transition defines the lifecycle supported by the synchronous V0.1 executor.
// Waiting and approval states are reserved for a future durable executor.
func (j *Job) Transition(next JobStatus) error {
	valid := (j.Status == Planned && next == Queued) ||
		(j.Status == Queued && (next == Running || next == Failed)) ||
		(j.Status == Running && (next == Completed || next == Failed))
	if !valid {
		return fmt.Errorf("invalid job transition %s -> %s", j.Status, next)
	}
	j.Status = next
	j.UpdatedAt = time.Now().UTC()
	return nil
}
