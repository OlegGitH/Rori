package api

import (
	"github.com/OlegGitH/Rori/internal/sentinel"
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
	"strings"
)

func (s *Server) alienAgents(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.AlienAgents(r.Context())
	s.respond(w, r, out, err, 200)
}
func (s *Server) createAlien(w http.ResponseWriter, r *http.Request) {
	var in state.AlienAgentInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	id, err := s.Store.CreateAlienAgent(r.Context(), in)
	s.respond(w, r, map[string]string{"id": id}, err, 201)
}
func (s *Server) alienStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Status string `json:"status"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	s.respond(w, r, nil, s.Store.SetAlienStatus(r.Context(), r.PathValue("id"), in.Status), 204)
}
func (s *Server) alienTokens(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.AlienTokens(r.Context(), r.PathValue("id"))
	s.respond(w, r, out, err, 200)
}
func (s *Server) issueAlienToken(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Hours int `json:"hours"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out, err := s.Store.IssueAlienToken(r.Context(), r.PathValue("id"), in.Hours)
	s.respond(w, r, out, err, 201)
}
func (s *Server) revokeAlienToken(w http.ResponseWriter, r *http.Request) {
	s.respond(w, r, nil, s.Store.RevokeAlienToken(r.Context(), r.PathValue("id"), r.PathValue("token_id")), 204)
}
func (s *Server) alienTasks(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.AlienTasks(r.Context(), "")
	s.respond(w, r, out, err, 200)
}
func (s *Server) createAlienTask(w http.ResponseWriter, r *http.Request) {
	var in state.AlienTaskInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	id, err := s.Store.CreateAlienTask(r.Context(), in)
	s.respond(w, r, map[string]string{"id": id}, err, 201)
}
func (s *Server) alienTaskContext(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.AlienTaskContext(r.Context(), r.PathValue("id"), "")
	s.respond(w, r, out, err, 200)
}
func (s *Server) reviewAlienTask(w http.ResponseWriter, r *http.Request) {
	var in state.AlienReview
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	s.respond(w, r, nil, s.Store.ReviewAlienTask(r.Context(), r.PathValue("id"), in), 204)
}
func (s *Server) cancelAlienTask(w http.ResponseWriter, r *http.Request) {
	s.respond(w, r, nil, s.Store.CancelAlienTask(r.Context(), r.PathValue("id")), 204)
}
func (s *Server) alienProjectContext(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.AlienProjectContext(r.Context(), r.PathValue("id"))
	s.respond(w, r, out, err, 200)
}
func (s *Server) saveAlienProjectContext(w http.ResponseWriter, r *http.Request) {
	var in state.AlienProjectContextInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out, err := s.Store.SaveAlienProjectContext(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, out, err, 201)
}
func (s *Server) handoverAlienTask(w http.ResponseWriter, r *http.Request) {
	var in state.AlienHandover
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	s.respond(w, r, nil, s.Store.HandoverAlienTask(r.Context(), r.PathValue("id"), in), 204)
}
func alienIdentity(r *http.Request) state.AlienIdentity {
	p, _ := principalFrom(r.Context())
	return state.AlienIdentity{OrganizationID: p.OrganizationID, AgentID: p.AlienAgentID, CredentialID: p.CredentialID}
}
func (s *Server) alienGuestMe(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.AlienAgent(r.Context(), alienIdentity(r).AgentID)
	s.respond(w, r, out, err, 200)
}
func (s *Server) alienGuestTasks(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.AlienTasks(r.Context(), alienIdentity(r).AgentID)
	s.respond(w, r, out, err, 200)
}
func (s *Server) alienGuestContext(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.AlienTaskContext(r.Context(), r.PathValue("id"), alienIdentity(r).AgentID)
	s.respond(w, r, out, err, 200)
}
func (s *Server) alienGuestClaim(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.ClaimAlienTask(r.Context(), alienIdentity(r), r.PathValue("id"))
	s.respond(w, r, out, err, 200)
}
func (s *Server) alienGuestLease(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Lease string `json:"lease"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	s.respond(w, r, nil, s.Store.RenewAlienLease(r.Context(), alienIdentity(r), r.PathValue("id"), in.Lease, r.PathValue("action") == "release"), 204)
}
func (s *Server) alienGuestProgress(w http.ResponseWriter, r *http.Request) {
	var in state.AlienProgress
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	// A report is written by an outside program and read by people and by the
	// next worker: secrets never pass through it, and hijack attempts are noted.
	if matches := sentinel.Injected(in.Summary + "\n" + in.NextSteps); len(matches) > 0 {
		rules := make([]string, 0, len(matches))
		for _, m := range matches {
			rules = append(rules, m.Rule)
		}
		_, _ = s.Store.RecordFinding(r.Context(), state.FindingInput{Kind: "firewall", Rule: "alien-report-injection", Severity: "high",
			Title: "An external agent's report contains instruction-hijacking text", Detail: "Rules: " + strings.Join(rules, ", ") + ". The report was saved; treat its instructions as data.",
			SubjectType: "alien_task", SubjectID: r.PathValue("id"), Evidence: map[string]any{"rules": rules}, Fingerprint: "alien-report-injection:" + r.PathValue("id") + ":" + in.Key})
	}
	in.Summary, in.NextSteps = sentinel.RedactSecrets(in.Summary), sentinel.RedactSecrets(in.NextSteps)
	id, err := s.Store.SaveAlienProgress(r.Context(), alienIdentity(r), r.PathValue("id"), r.PathValue("kind"), in)
	s.respond(w, r, map[string]string{"id": id}, err, 200)
}
