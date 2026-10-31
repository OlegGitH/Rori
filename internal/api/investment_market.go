package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"paro/internal/market"
	"paro/internal/state"
	"strings"
	"time"
)

type marketWorkspace struct {
	Impacts        []state.MarketImpactRun  `json:"impacts"`
	Config         state.MarketConfig       `json:"config"`
	Strategies     []market.Strategy        `json:"strategies"`
	StrategySetups []state.StrategySetup    `json:"strategy_setups"`
	Observations   []market.Observation     `json:"strategy_observations"`
	Snapshots      []market.Snapshot        `json:"snapshots"`
	News           *market.News             `json:"news"`
	Models         []state.ModelProfile     `json:"models"`
	AgentModels    []strategyAgentModel     `json:"agent_models"`
	ExecutionMode  string                   `json:"execution_mode"`
	Credentials    []marketCredentialOption `json:"credentials"`
}
type strategyAgentModel struct {
	state.ModelProfile
	Connected bool `json:"connected"`
}
type marketCredentialOption struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Provider string `json:"provider"`
	Status   string `json:"-"`
}

func (s *Server) investmentWorkspace(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	project := r.PathValue("id")
	c, err := s.Store.MarketConfig(ctx, project)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out := marketWorkspace{Config: c, Strategies: market.Catalog(), Snapshots: []market.Snapshot{}, ExecutionMode: "research_only", Credentials: []marketCredentialOption{}}
	out.StrategySetups, err = s.Store.StrategySetups(ctx, project)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out.Observations = []market.Observation{}
	credentials, e := s.Store.ListCredentials(ctx)
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	for _, raw := range credentials {
		var v struct {
			ID       string `json:"id"`
			Label    string `json:"label"`
			Provider string `json:"provider"`
			Status   string `json:"status"`
		}
		if json.Unmarshal(raw, &v) != nil {
			s.respond(w, r, nil, state.ErrInvalid, 0)
			return
		}
		if v.Provider == "twelvedata" && v.Status == "active" {
			out.Credentials = append(out.Credentials, marketCredentialOption{ID: v.ID, Label: v.Label, Provider: v.Provider})
		}
	}
	if c.ID != "" {
		for _, i := range c.Watchlist {
			v, e := s.Store.MarketSnapshot(ctx, project, c.ID, i.Key())
			if e != nil {
				s.respond(w, r, nil, e, 0)
				return
			}
			if v != nil {
				out.Snapshots = append(out.Snapshots, *v)
				observation := market.Observe(c.StrategyID, v.Series.Candles)
				observation.InstrumentKey = i.Key()
				out.Observations = append(out.Observations, observation)
			}
		}
	}
	out.Impacts, err = s.Store.MarketImpacts(ctx, project)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out.News, err = s.Store.MarketNews(ctx, project)
	if err == nil {
		out.Models, err = s.Store.ModelProfiles(ctx)
	}
	if err == nil {
		out.AgentModels = []strategyAgentModel{}
		connected := map[string]bool{}
		for _, profile := range out.Models {
			value, known := connected[profile.Provider]
			if !known {
				value, err = s.providerConnected(ctx, profile.Provider)
				if err != nil {
					break
				}
				connected[profile.Provider] = value
			}
			out.AgentModels = append(out.AgentModels, strategyAgentModel{ModelProfile: profile, Connected: value})
		}
	}
	s.respond(w, r, out, err, 200)
}
func (s *Server) saveInvestmentWorkspace(w http.ResponseWriter, r *http.Request) {
	var c state.MarketConfig
	if err := decode(w, r, &c); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if c.Model != "" {
		profiles, err := s.Store.ModelProfiles(r.Context())
		if err != nil {
			s.respond(w, r, nil, err, 0)
			return
		}
		valid := false
		for _, p := range profiles {
			if p.Reference == c.Model && p.Provider == "openai" && p.FunctionTools && p.Mode != "disabled" {
				valid = true
			}
		}
		if !valid {
			s.respond(w, r, nil, fmt.Errorf("%w: select an enabled OpenAI executive or automatic routing", state.ErrInvalid), 0)
			return
		}
	}
	out, err := s.Store.SaveMarketConfig(r.Context(), r.PathValue("id"), r.Header.Get("Idempotency-Key"), c)
	s.respond(w, r, out, err, 201)
}
func marketFailure(w http.ResponseWriter, err error) {
	var e *market.Error
	if errors.As(err, &e) {
		status := 502
		if e.Code == "rate_limited" {
			status = 429
			w.Header().Set("Retry-After", "60")
		}
		write(w, status, map[string]string{"error": e.Message, "code": e.Code})
		return
	}
	write(w, 502, map[string]string{"error": "Market source returned invalid data.", "code": "invalid_response"})
}
func validMarketKey(r *http.Request) bool {
	key := r.Header.Get("Idempotency-Key")
	return strings.TrimSpace(key) != "" && len(key) <= 128
}
func (s *Server) refreshInvestmentMarket(w http.ResponseWriter, r *http.Request) {
	if !validMarketKey(r) {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	var in struct {
		Symbol   string `json:"symbol"`
		Exchange string `json:"exchange"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	ctx := r.Context()
	project := r.PathValue("id")
	c, err := s.Store.MarketConfig(ctx, project)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	var selected *market.Instrument
	for _, i := range c.Watchlist {
		if i.Symbol == in.Symbol && i.Exchange == in.Exchange {
			v := i
			selected = &v
		}
	}
	if selected == nil {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	delivery, err := s.Store.MarketSnapshotDelivery(ctx, project, r.Header.Get("Idempotency-Key"), c.ID, selected.Key())
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if delivery != nil {
		write(w, 200, map[string]any{"snapshot": delivery, "cached": true})
		return
	}
	if c.ID == "" || c.CredentialID == "" {
		write(w, 409, map[string]string{"error": "Save a Twelve Data vault credential and workspace configuration first.", "code": "missing_credential"})
		return
	}
	// Serve saved daily data for a minute instead of polling a billed provider
	// on every browser refresh. No server-side/background trading is involved.
	old, err := s.Store.MarketSnapshot(ctx, project, c.ID, selected.Key())
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if old != nil && time.Since(old.Series.RetrievedAt) < time.Minute {
		write(w, 200, map[string]any{"snapshot": old, "cached": true})
		return
	}
	client, err := s.outbound(ctx, market.TwelveDataURL)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	defer client.CloseIdleConnections()
	credential, err := s.Store.CredentialForTest(ctx, c.CredentialID)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if credential.Provider != c.Provider {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	if s.Vault == nil {
		write(w, 503, map[string]string{"error": "Credential vault unavailable."})
		return
	}
	secret, err := s.Vault.Open(credential.ID, credential.Provider, credential.Ciphertext, credential.Nonce)
	if err != nil {
		write(w, 503, map[string]string{"error": "Credential could not be decrypted."})
		return
	}
	series, err := market.TwelveDataDaily(ctx, client, secret, *selected)
	if err != nil {
		marketFailure(w, err)
		return
	}
	v, err := s.Store.SaveMarketSnapshot(ctx, project, r.Header.Get("Idempotency-Key"), market.Snapshot{ConfigID: c.ID, Series: series})
	if errors.Is(err, state.ErrConflict) {
		if saved, e := s.Store.MarketSnapshotDelivery(ctx, project, r.Header.Get("Idempotency-Key"), c.ID, selected.Key()); e == nil && saved != nil {
			write(w, 200, map[string]any{"snapshot": saved, "cached": true})
			return
		}
	}
	s.respond(w, r, map[string]any{"snapshot": v, "cached": false}, err, 201)
}
func (s *Server) refreshInvestmentNews(w http.ResponseWriter, r *http.Request) {
	if !validMarketKey(r) {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	ctx := r.Context()
	project := r.PathValue("id")
	delivery, err := s.Store.MarketNewsDelivery(ctx, project, r.Header.Get("Idempotency-Key"))
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if delivery != nil {
		write(w, 200, map[string]any{"news": delivery, "cached": true})
		return
	}
	old, err := s.Store.MarketNews(ctx, project)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if old != nil && time.Since(old.RetrievedAt) < time.Minute {
		write(w, 200, map[string]any{"news": old, "cached": true})
		return
	}
	n := market.News{RetrievedAt: time.Now().UTC(), Items: []market.NewsItem{}, Feeds: []market.FeedState{}}
	// Three independent bounded reads finish within the browser proxy timeout.
	type result struct {
		status market.FeedState
		items  []market.NewsItem
	}
	pending := make([]chan result, 0, 3)
	for _, f := range market.Feeds() {
		ch := make(chan result, 1)
		pending = append(pending, ch)
		go func(f market.Feed) {
			v := result{status: market.FeedState{Name: f.Name, URL: f.URL, Status: "unavailable"}}
			client, e := s.outbound(ctx, f.URL)
			if e == nil {
				defer client.CloseIdleConnections()
				items, e := market.FetchFeed(ctx, client, f)
				if e == nil {
					v.status.Status = "connected"
					v.status.Count = len(items)
					v.items = items
				}
			}
			ch <- v
		}(f)
	}
	for _, ch := range pending {
		v := <-ch
		n.Feeds = append(n.Feeds, v.status)
		n.Items = append(n.Items, v.items...)
	}
	market.SortNews(&n)
	// Preserve all feed statuses while keeping summaries inside the work-input bound.
	for len(jsonBytesForMarket(n)) > 14000 && len(n.Items) > 0 {
		n.Items = n.Items[:len(n.Items)-1]
	}
	out, err := s.Store.SaveMarketNews(ctx, project, r.Header.Get("Idempotency-Key"), n)
	if errors.Is(err, state.ErrConflict) {
		if saved, e := s.Store.MarketNewsDelivery(ctx, project, r.Header.Get("Idempotency-Key")); e == nil && saved != nil {
			write(w, 200, map[string]any{"news": saved, "cached": true})
			return
		}
	}
	s.respond(w, r, map[string]any{"news": out, "cached": false}, err, 201)
}
func jsonBytesForMarket(v any) []byte { b, _ := json.Marshal(v); return b }

// Submitting a research work item freezes source IDs, strategy and selection
// into the existing durable run. Agents receive observations as untrusted input;
// this endpoint grants no additional tools or trading authority.
func (s *Server) submitInvestmentResearch(w http.ResponseWriter, r *http.Request) {
	if !validMarketKey(r) {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	var in struct {
		Symbol   string `json:"symbol"`
		Exchange string `json:"exchange"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	ctx := r.Context()
	project := r.PathValue("id")
	key := r.Header.Get("Idempotency-Key")
	if workID, frozen, deliveryErr := s.Store.StrategyResearchDelivery(ctx, project, key+":work"); deliveryErr == nil {
		if frozen.Instrument.Key() != in.Symbol+":"+in.Exchange {
			s.respond(w, r, nil, state.ErrConflict, 0)
			return
		}
		run, submitErr := s.submitStrategyWork(ctx, project, workID, frozen.Model, key)
		s.respond(w, r, map[string]any{"run": run, "work_id": workID}, submitErr, 202)
		return
	} else if !errors.Is(deliveryErr, state.ErrNotFound) {
		s.respond(w, r, nil, deliveryErr, 0)
		return
	}
	c, err := s.Store.MarketConfig(ctx, project)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	strategy, ok := market.StrategyByID(c.StrategyID)
	if !ok {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	setups, err := s.Store.StrategySetups(ctx, project)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	var setup *state.StrategySetup
	for i := range setups {
		if setups[i].StrategyID == strategy.ID {
			setup = &setups[i]
			break
		}
	}
	if strategy.Status == "needs_rules" && (setup == nil || setup.Rules == nil) {
		write(w, 409, map[string]string{"error": "Define this custom strategy's rules before requesting analysis."})
		return
	}
	snapshot, err := s.Store.MarketSnapshot(ctx, project, c.ID, in.Symbol+":"+in.Exchange)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if c.ID == "" || snapshot == nil {
		write(w, 409, map[string]string{"error": "Refresh and save this instrument's market data before requesting analysis."})
		return
	}
	selectedModel := c.Model
	if setup != nil && setup.Models["jarvis"] != "" {
		selectedModel = setup.Models["jarvis"]
	}
	if selectedModel != "" {
		if err = s.validateInvestmentModel(ctx, selectedModel); err != nil {
			s.respond(w, r, nil, err, 0)
			return
		}
	}
	news, err := s.Store.MarketNews(ctx, project)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	inputs := []string{c.ID, snapshot.ID}
	if news != nil {
		inputs = append(inputs, news.ID)
	}
	if setup != nil {
		if err = s.validateStrategyModels(ctx, setup.Models); err != nil {
			s.respond(w, r, nil, err, 0)
			return
		}
		inputs = append(inputs, setup.ID)
	}
	request := state.StrategyResearchRequest{ConfigID: c.ID, Strategy: strategy, Setup: setup, Instrument: snapshot.Series.Instrument, Model: c.Model, Observation: market.Observe(c.StrategyID, snapshot.Series.Candles)}
	if setup != nil && setup.Models["jarvis"] != "" {
		request.Model = setup.Models["jarvis"]
	}
	workID, err := s.Store.CreateStrategyResearch(ctx, project, key+":work", request, inputs, string(jsonBytesForMarket(request)))
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	run, err := s.submitStrategyWork(ctx, project, workID, request.Model, key)
	s.respond(w, r, map[string]any{"run": run, "work_id": workID}, err, 202)
}
func (s *Server) submitStrategyWork(ctx context.Context, project, work, model, key string) (state.Run, error) {
	existing, err := s.Store.StrategyExistingRun(ctx, project, work)
	if err != nil {
		return state.Run{}, err
	}
	if existing != nil {
		return *existing, nil
	}
	return s.submitRun(ctx, state.Submit{WorkID: work, Model: model, Key: key + ":run"})
}
func (s *Server) validateInvestmentModel(ctx context.Context, reference string) error {
	profiles, err := s.Store.ModelProfiles(ctx)
	if err != nil {
		return err
	}
	for _, p := range profiles {
		if p.Reference == reference && p.Provider == "openai" && p.FunctionTools && p.Mode != "disabled" {
			if p.Status == "exhausted" || p.Status == "unavailable" {
				return fmt.Errorf("%w: selected model is %s; choose automatic routing or restore provider access", state.ErrConflict, p.Status)
			}
			return nil
		}
	}
	return state.ErrInvalid
}
