package api

import (
	"net/http"
	"paro/internal/state"
)

func (s *Server) incomeBoard(w http.ResponseWriter, r *http.Request) {
	project := r.PathValue("id")
	ideas, err := s.Store.IncomeOpportunities(r.Context(), project)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	work, err := s.Store.IncomeWork(r.Context(), project)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	usage, err := s.Store.UsageForProject(r.Context(), project)
	s.respond(w, r, map[string]any{"opportunities": ideas, "work": work, "usage": usage, "execution_mode": "validation_and_drafts", "actual_revenue_pln": nil}, err, 200)
}
func (s *Server) createIncomeOpportunity(w http.ResponseWriter, r *http.Request) {
	var in state.IncomeOpportunityInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	in.Key = r.Header.Get("Idempotency-Key")
	out, err := s.Store.CreateIncomeOpportunity(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, out, err, 201)
}
func (s *Server) incomeImplement(w http.ResponseWriter, r *http.Request) {
	// This operation has a stable per-opportunity identity; re-delivery cannot
	// create a second work item or model run, even from a different user.
	id, err := s.Store.EnsureIncomeImplementation(r.Context(), r.PathValue("id"), r.PathValue("idea"))
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	s.launchIncomeWork(w, r, id)
}
func (s *Server) incomeResearch(w http.ResponseWriter, r *http.Request) {
	var in state.IncomeResearchInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	id, err := s.Store.CreateIncomeResearch(r.Context(), r.PathValue("id"), r.Header.Get("Idempotency-Key"), in)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	s.launchIncomeWork(w, r, id)
}
func (s *Server) launchIncomeWork(w http.ResponseWriter, r *http.Request, id string) {
	work, err := s.Store.IncomeWorkToStart(r.Context(), r.PathValue("id"), id)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	// Existing work is returned without consuming another budget admission.
	var run state.Run
	if work.RunID != "" {
		run, err = s.Store.Run(r.Context(), work.RunID)
	} else {
		run, err = s.submitRun(r.Context(), state.Submit{WorkID: work.ID, Key: "income-run:" + work.ID})
	}
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	write(w, 202, map[string]any{"work_id": work.ID, "run_id": run.ID, "status": run.Status, "workflow_id": run.WorkflowID})
}

// incomeStartWork recovers a saved task after admission failed or the browser
// lost its response. The server derives the run identity from saved work only.
func (s *Server) incomeStartWork(w http.ResponseWriter, r *http.Request) {
	s.launchIncomeWork(w, r, r.PathValue("work"))
}
