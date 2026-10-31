package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"paro/internal/agents"
	"paro/internal/domain"
	"paro/internal/market"
	"paro/internal/model"
	"paro/internal/state"
	"sort"
)

// Freeze narrower capability schemas for news research. Source capture occurs
// in the guarded API path; agents need no device, filesystem or execution tool.
func (s *Server) scopeInvestmentImpact(ctx context.Context, in state.Submit, c state.Config) (state.Config, error) {
	if in.WorkID == "" {
		return c, nil
	}
	raw, err := s.Store.WorkItem(ctx, in.WorkID)
	if err != nil {
		return c, err
	}
	var work struct {
		Brief state.WorkBrief `json:"brief"`
	}
	if json.Unmarshal(raw, &work) != nil {
		return c, state.ErrInvalid
	}
	if work.Brief.Source != "investment-market-impact-request/v1" {
		return c, nil
	}
	return newsImpactConfig(c), nil
}
func newsImpactConfig(c state.Config) state.Config {
	c.PromptVersion += "-news-impact-v1"
	c.Executive = agents.Executive + "\nThis is a bounded economic-news assessment. Delegate research with the exact captured sources, get an accepted independent critic review, and synthesize the requested JSON. No device, filesystem, code, external search or write authority is granted. Missing context must remain explicit; do not invent data."
	allowed := map[string]bool{"delegate_research": true, "review_work": true, "get_job": true, "resume_job": true}
	tools := []model.Tool{}
	for _, tool := range c.Tools {
		if allowed[tool.Name] {
			tools = append(tools, tool)
		}
	}
	c.Tools = tools
	c.RoleTools = map[string][]string{}
	c.Specialists = map[string]string{}
	restricted := map[string][]model.Tool{}
	for _, role := range []domain.Role{domain.Research, domain.Critic, domain.Engineering} {
		name := string(role)
		c.Specialists[name], _ = agents.Instructions(role)
		for _, tool := range c.SpecialistTools[name] {
			if tool.Name == agents.SubmitReport {
				restricted[name] = append(restricted[name], tool)
			}
		}
		if len(restricted[name]) > 0 {
			c.Specialists[name] += "\nUse submit_report to finish. That reporting tool is your only function tool. No device, filesystem, code or external retrieval is allowed."
		}
	}
	c.SpecialistTools = restricted
	c.RoleFormats = map[string]*model.Format{string(domain.Critic): agents.CriticReportFormat()}
	return c
}

func (s *Server) investmentImpacts(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.MarketImpacts(r.Context(), r.PathValue("id"))
	s.respond(w, r, out, err, 200)
}

func (s *Server) submitInvestmentImpact(w http.ResponseWriter, r *http.Request) {
	if !validMarketKey(r) {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	var input struct {
		NewsIDs []string `json:"news_ids"`
	}
	if err := decode(w, r, &input); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if len(input.NewsIDs) < 1 || len(input.NewsIDs) > 6 {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	sort.Strings(input.NewsIDs)
	for i, id := range input.NewsIDs {
		if id == "" || (i > 0 && id == input.NewsIDs[i-1]) {
			s.respond(w, r, nil, state.ErrInvalid, 0)
			return
		}
	}
	ctx := r.Context()
	project := r.PathValue("id")
	if _, err := s.Store.Project(ctx, project); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	key := r.Header.Get("Idempotency-Key")
	workID, frozen, err := s.Store.ImpactWorkDelivery(ctx, project, key+":work")
	if err == nil {
		if !sameImpactSelection(frozen, input.NewsIDs) {
			s.respond(w, r, nil, state.ErrConflict, 0)
			return
		}
		run, e := s.submitImpactWork(ctx, project, key, workID, frozen.Model)
		s.respond(w, r, map[string]any{"run": run, "work_id": workID, "reused": true}, e, 202)
		return
	}
	if !errors.Is(err, state.ErrNotFound) {
		s.respond(w, r, nil, err, 0)
		return
	}
	config, err := s.Store.MarketConfig(ctx, project)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	news, err := s.Store.MarketNews(ctx, project)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if news == nil {
		write(w, 409, map[string]string{"error": "Check official news feeds before requesting an assessment."})
		return
	}
	request := market.ImpactRequest{Method: market.ImpactMethod, Model: config.Model, ConfigID: config.ID, NewsRecordID: news.ID, Watchlist: config.Watchlist, Scope: market.ImpactScope(config.Watchlist, config.Model), Sources: []market.ArticleSource{}}
	for _, id := range input.NewsIDs {
		found := false
		for _, n := range news.Items {
			if n.ID == id {
				request.Sources = append(request.Sources, market.ArticleSource{News: n, Fingerprint: market.NewsFingerprint(n)})
				found = true
				break
			}
		}
		if !found {
			s.respond(w, r, nil, state.ErrNotFound, 0)
			return
		}
	}
	if config.Model != "" {
		if err = s.validateInvestmentModel(ctx, config.Model); err != nil {
			s.respond(w, r, nil, err, 0)
			return
		}
	}
	// Only stored official-source URLs may be fetched. Each fetch is bounded and
	// has redirects disabled. Unavailable article bodies stay explicitly headline-only.
	pending := make([]chan market.ArticleSource, len(request.Sources))
	for i, source := range request.Sources {
		ch := make(chan market.ArticleSource, 1)
		pending[i] = ch
		go func(source market.ArticleSource) {
			client, e := s.outbound(ctx, source.News.URL)
			if e != nil {
				ch <- market.HeadlineSource(source.News)
				return
			}
			defer client.CloseIdleConnections()
			ch <- market.FetchArticle(ctx, client, source.News)
		}(source)
	}
	for i, ch := range pending {
		source := <-ch
		source, err = s.Store.SaveImpactSource(ctx, project, "impact-source:"+project+":"+source.Fingerprint, source)
		if err != nil {
			s.respond(w, r, nil, err, 0)
			return
		}
		request.Sources[i] = source
	}
	workID, err = s.Store.CreateImpactWork(ctx, project, key+":work", request)
	if errors.Is(err, state.ErrConflict) {
		workID, frozen, err = s.Store.ImpactWorkDelivery(ctx, project, key+":work")
		if err == nil {
			if !sameImpactSelection(frozen, input.NewsIDs) {
				err = state.ErrConflict
			} else {
				config.Model = frozen.Model
			}
		}
	}
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	run, err := s.submitImpactWork(ctx, project, key, workID, config.Model)
	s.respond(w, r, map[string]any{"run": run, "work_id": workID, "reused": false}, err, 202)
}

func (s *Server) submitImpactWork(ctx context.Context, project, key, workID, model string) (state.Run, error) {
	existing, err := s.Store.ImpactExistingRun(ctx, project, workID)
	if err != nil {
		return state.Run{}, err
	}
	if existing != nil {
		return *existing, nil
	}
	return s.submitRun(ctx, state.Submit{WorkID: workID, Model: model, Key: key + ":run"})
}

func sameImpactSelection(in market.ImpactRequest, ids []string) bool {
	if len(in.Sources) != len(ids) {
		return false
	}
	saved := make([]string, 0, len(in.Sources))
	for _, source := range in.Sources {
		saved = append(saved, source.News.ID)
	}
	sort.Strings(saved)
	for i, id := range ids {
		if saved[i] != id {
			return false
		}
	}
	return true
}
