package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/OlegGitH/Rori/internal/durable"
	"github.com/OlegGitH/Rori/internal/insight"
	"github.com/OlegGitH/Rori/internal/state"
)

// templateConfig is the configuration a new standard-tier run would receive
// now: connected routes, the resumable contract, and organization policy.
func (s *Server) templateConfig(ctx context.Context) (state.Config, state.OrganizationSettings, map[string]state.ToolPolicy, error) {
	roleModels, err := s.connectedRoleModels(ctx)
	if err != nil {
		return state.Config{}, state.OrganizationSettings{}, nil, err
	}
	config := durable.ConfigWithPolicy(s.Model, roleModels, "standard", 0, "")
	if !s.LegacySpecialists {
		fallbacks, err := s.connectedFallbacks(ctx)
		if err != nil {
			return state.Config{}, state.OrganizationSettings{}, nil, err
		}
		config = durable.WithResumableSpecialists(config, fallbacks)
	}
	settings, err := s.Store.Settings(ctx)
	if err != nil {
		return state.Config{}, state.OrganizationSettings{}, nil, err
	}
	policies, err := s.Store.ToolPolicies(ctx)
	if err != nil {
		return state.Config{}, state.OrganizationSettings{}, nil, err
	}
	return durable.ApplyOrganizationPolicy(config, settings, policies), settings, policies, nil
}

type authoritySubject struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
}

type authorityView struct {
	Subject      authoritySubject     `json:"subject"`
	Subjects     []authoritySubject   `json:"subjects"`
	Capabilities []insight.Capability `json:"capabilities"`
}

// authority resolves what one subject may do: an agent role, a computer
// (device:ID), or a member role (human:ROLE).
func (s *Server) authority(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	template, settings, policies, err := s.templateConfig(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	devices, err := s.Store.AgentDevices(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	view := authorityView{Subjects: []authoritySubject{{"jarvis", "Rori (executive)", "agent"}, {"research", "Research specialist", "agent"}, {"engineering", "Engineering specialist", "agent"}, {"critic", "Critic", "agent"}}}
	for _, device := range devices {
		view.Subjects = append(view.Subjects, authoritySubject{"device:" + device.ID, device.Name + " (" + device.Ref + ")", "computer"})
	}
	for _, role := range []string{"admin", "operator", "viewer"} {
		view.Subjects = append(view.Subjects, authoritySubject{"human:" + role, strings.ToUpper(role[:1]) + role[1:] + " member", "human"})
	}
	subject := r.URL.Query().Get("subject")
	if subject == "" {
		subject = "jarvis"
	}
	for _, candidate := range view.Subjects {
		if candidate.ID == subject {
			view.Subject = candidate
		}
	}
	if view.Subject.ID == "" {
		s.respond(w, r, nil, state.ErrNotFound, 0)
		return
	}
	switch {
	case strings.HasPrefix(subject, "device:"):
		for _, device := range devices {
			if "device:"+device.ID == subject {
				view.Capabilities = insight.ResolveDevice(device, settings, policies)
			}
		}
	case strings.HasPrefix(subject, "human:"):
		view.Capabilities = insight.ResolveHumanRole(strings.TrimPrefix(subject, "human:"))
	default:
		view.Capabilities = insight.ResolveRole(subject, template, settings, policies, durable.ToolCatalog(template))
	}
	write(w, http.StatusOK, view)
}

func (s *Server) delegations(w http.ResponseWriter, r *http.Request) {
	limit, err := number(r, "limit", 20)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	runs, err := s.Store.Delegations(r.Context(), limit)
	s.respond(w, r, runs, err, http.StatusOK)
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.Store.Settings(r.Context())
	s.respond(w, r, settings, err, http.StatusOK)
}

func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	var in state.OrganizationSettings
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	settings, err := s.Store.UpdateSettings(r.Context(), in)
	s.respond(w, r, settings, err, http.StatusOK)
}

func (s *Server) court(w http.ResponseWriter, r *http.Request) {
	cases, err := s.Store.CourtCases(r.Context(), 150)
	s.respond(w, r, cases, err, http.StatusOK)
}

func (s *Server) rule(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Ruling string   `json:"ruling"`
		Score  *float64 `json:"score"`
		Note   string   `json:"note"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	err := s.Store.Rule(r.Context(), r.PathValue("job"), in.Ruling, in.Score, in.Note)
	s.respond(w, r, map[string]string{"job": r.PathValue("job"), "ruling": in.Ruling}, err, http.StatusOK)
}

// trustScores computes risk and trust for every agent role and computer.
func (s *Server) trustScores(ctx context.Context) ([]insight.IdentityScore, error) {
	template, _, _, err := s.templateConfig(ctx)
	if err != nil {
		return nil, err
	}
	facts, err := s.Store.TrustFacts(ctx)
	if err != nil {
		return nil, err
	}
	devices, err := s.Store.AgentDevices(ctx)
	if err != nil {
		return nil, err
	}
	scores := []insight.IdentityScore{insight.Score("jarvis", "Rori", "executive", insight.Grants{Delegation: true, MemoryRead: true}, state.IdentityFacts{Total: facts.Runs.Total, Completed: facts.Runs.Completed, Failed: facts.Runs.Failed}, false)}
	for _, role := range []string{"research", "engineering", "critic"} {
		var tools []string
		for _, tool := range template.SpecialistTools[role] {
			tools = append(tools, tool.Name)
		}
		label := strings.ToUpper(role[:1]) + role[1:] + " specialist"
		if role == "critic" {
			label = "Critic"
		}
		scores = append(scores, insight.Score(role, label, "specialist", insight.RoleGrants(tools), facts.Roles[role], role != "critic"))
	}
	for _, device := range devices {
		scores = append(scores, insight.Score("device:"+device.ID, device.Name, "computer", insight.DeviceGrants(device.Capabilities), facts.Devices[device.ID], false))
	}
	return scores, nil
}

func (s *Server) trust(w http.ResponseWriter, r *http.Request) {
	scores, err := s.trustScores(r.Context())
	s.respond(w, r, scores, err, http.StatusOK)
}
