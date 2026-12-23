package api

import (
	"encoding/json"
	"net/http"

	"github.com/OlegGitH/Rori/internal/insight"
	"github.com/OlegGitH/Rori/internal/state"
)

// controlPlaneSnapshot is a fixed, read-only projection for Mission Control.
// Keeping the resource list here avoids exposing a generic batch query API and
// makes one dashboard refresh count as one authenticated read request.
type controlPlaneSnapshot struct {
	Projects       []json.RawMessage      `json:"projects"`
	Objectives     []json.RawMessage      `json:"objectives"`
	Runs           []json.RawMessage      `json:"runs"`
	Jobs           []json.RawMessage      `json:"jobs"`
	Decisions      []json.RawMessage      `json:"decisions"`
	Approvals      []json.RawMessage      `json:"approvals"`
	Sessions       []json.RawMessage      `json:"sessions"`
	Results        []json.RawMessage      `json:"results"`
	Evidence       []json.RawMessage      `json:"evidence"`
	Artifacts      []json.RawMessage      `json:"artifacts"`
	Devices        []json.RawMessage      `json:"devices"`
	DeviceJobs     []json.RawMessage      `json:"device_jobs"`
	DeviceReceipts []json.RawMessage      `json:"device_receipts"`
	Events         []json.RawMessage      `json:"events"`
	ProjectUsage   []projectUsageSnapshot `json:"project_usage"`
	// Trust holds computed risk and trust per agent role and computer; the
	// console shows these instead of inventing numbers.
	Trust []insight.IdentityScore `json:"trust"`
}

type projectUsageSnapshot struct {
	ProjectID      string   `json:"project_id"`
	ProjectRef     string   `json:"project_ref"`
	ProjectTitle   string   `json:"project_title"`
	InputTokens    int64    `json:"input_tokens"`
	OutputTokens   int64    `json:"output_tokens"`
	TotalTokens    int64    `json:"total_tokens"`
	EstimatedCost  float64  `json:"estimated_cost_usd"`
	Orchestrator   string   `json:"orchestrator"`
	WorkflowEngine string   `json:"workflow_engine"`
	WorkflowTypes  []string `json:"workflow_types"`
}

func (s *Server) controlPlaneSnapshot(w http.ResponseWriter, r *http.Request) {
	result := controlPlaneSnapshot{}
	resources := []struct {
		name   string
		target *[]json.RawMessage
	}{
		{"projects", &result.Projects},
		{"objectives", &result.Objectives},
		{"runs", &result.Runs},
		{"jobs", &result.Jobs},
		{"decisions", &result.Decisions},
		{"approvals", &result.Approvals},
		{"sessions", &result.Sessions},
		{"results", &result.Results},
		{"evidence", &result.Evidence},
		{"artifacts", &result.Artifacts},
		{"devices", &result.Devices},
		{"device_jobs", &result.DeviceJobs},
		{"device_receipts", &result.DeviceReceipts},
		{"events", &result.Events},
	}
	for _, resource := range resources {
		items, err := s.Store.List(r.Context(), resource.name, state.Filter{Limit: 100})
		if err != nil {
			s.respond(w, r, nil, err, 0)
			return
		}
		*resource.target = items
	}

	result.ProjectUsage = make([]projectUsageSnapshot, 0, len(result.Projects))
	for _, raw := range result.Projects {
		var project struct {
			ID    string `json:"id"`
			Ref   string `json:"ref"`
			Title string `json:"title"`
		}
		if err := json.Unmarshal(raw, &project); err != nil {
			s.respond(w, r, nil, err, 0)
			return
		}
		usage, err := s.Store.UsageForProject(r.Context(), project.ID)
		if err != nil {
			s.respond(w, r, nil, err, 0)
			return
		}
		result.ProjectUsage = append(result.ProjectUsage, projectUsageSnapshot{
			ProjectID: project.ID, ProjectRef: project.Ref, ProjectTitle: project.Title,
			InputTokens: usage.Totals.InputTokens, OutputTokens: usage.Totals.OutputTokens,
			TotalTokens: usage.Totals.TotalTokens, EstimatedCost: usage.Totals.EstimatedCostUSD,
			Orchestrator: usage.Orchestration.Orchestrator, WorkflowEngine: usage.Orchestration.WorkflowEngine,
			WorkflowTypes: usage.Orchestration.WorkflowTypes,
		})
	}
	trust, err := s.trustScores(r.Context())
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	result.Trust = trust
	s.respond(w, r, result, nil, http.StatusOK)
}
