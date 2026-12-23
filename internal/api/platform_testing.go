package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/insight"
	"github.com/OlegGitH/Rori/internal/modelcatalog"
	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/steward"
	"github.com/OlegGitH/Rori/internal/webhook"
)

func (s *Server) drills(w http.ResponseWriter, r *http.Request) {
	drills, err := s.Store.Drills(r.Context())
	s.respond(w, r, drills, err, http.StatusOK)
}

func (s *Server) startDrill(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind       string `json:"kind"`
		Target     string `json:"target"`
		Hypothesis string `json:"hypothesis"`
		Minutes    int    `json:"minutes"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	drill, err := s.Store.StartDrill(r.Context(), in.Kind, in.Target, in.Hypothesis, in.Minutes)
	s.respond(w, r, drill, err, http.StatusCreated)
}

func (s *Server) abortDrill(w http.ResponseWriter, r *http.Request) {
	drill, err := s.Store.AbortDrill(r.Context(), r.PathValue("id"))
	s.respond(w, r, drill, err, http.StatusOK)
}

func (s *Server) activePolicy(r *http.Request) (*steward.Policy, int64, error) {
	record, err := s.Store.ActiveModelPolicy(r.Context())
	if err != nil || record == nil {
		return nil, 0, err
	}
	var policy steward.Policy
	if err = json.Unmarshal(record.Policy, &policy); err != nil {
		return nil, 0, err
	}
	return &policy, record.Version, nil
}

// twin mirrors the live configuration and checks its invariants.
func (s *Server) twin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	in := insight.TwinInput{Now: time.Now(), ProviderHosts: map[string]string{}}
	var err error
	var version int64
	if in.Policy, version, err = s.activePolicy(r); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	steps := []func() error{
		func() (e error) { in.Profiles, e = s.Store.ModelProfiles(ctx); return },
		func() (e error) { in.Budget, e = s.Store.Budget(ctx); return },
		func() (e error) { in.Spend, e = s.Store.DailySpend(ctx, 7); return },
		func() (e error) { in.Settings, e = s.Store.Settings(ctx); return },
		func() (e error) { in.EgressRules, e = s.Store.EgressRules(ctx); return },
		func() (e error) { in.Readiness, e = s.Store.ReadinessFacts(ctx); return },
	}
	for _, step := range steps {
		if err = step(); err != nil {
			s.respond(w, r, nil, err, 0)
			return
		}
	}
	for providerName, host := range modelcatalog.DefaultHosts() {
		if connected, err := s.providerConnected(ctx, providerName); err == nil && connected {
			in.ProviderHosts[providerName] = host
		}
	}
	policies, err := s.Store.ToolPolicies(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	write(w, http.StatusOK, map[string]any{
		"checks": insight.Invariants(in), "policy_version": version, "policy": in.Policy, "profiles": in.Profiles, "budget": in.Budget,
		"spend": in.Spend, "settings": in.Settings, "egress_rules": in.EgressRules, "tool_policies": policies, "providers": in.ProviderHosts,
	})
}

// simulate replans routing under a scenario and compares it with today.
func (s *Server) simulate(w http.ResponseWriter, r *http.Request) {
	var scenario insight.Scenario
	if err := decode(w, r, &scenario); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if scenario.RunsPerDay < 0 || scenario.RunsPerDay > 100000 || len(scenario.DisabledRoutes) > 50 {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	ctx := r.Context()
	profiles, err := s.Store.ModelProfiles(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	outcomes, err := s.Store.ModelOutcomes(ctx, time.Now().AddDate(0, 0, -30))
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	calls, err := s.Store.CallsPerRun(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	baseline := insight.Scenario{RunsPerDay: scenario.RunsPerDay, TierMix: scenario.TierMix, DailyLimitUSD: scenario.DailyLimitUSD}
	write(w, http.StatusOK, map[string]any{
		"baseline":      insight.Simulate(profiles, outcomes, s.Steward.Defaults, calls, baseline),
		"scenario":      insight.Simulate(profiles, outcomes, s.Steward.Defaults, calls, scenario),
		"calls_per_run": calls, "models": len(profiles),
	})
}

type campaignView struct {
	state.RedTeamCampaign
	Verdicts []insight.Verdict     `json:"verdicts"`
	Catalog  []insight.RedTeamCase `json:"catalog"`
}

func (s *Server) redTeam(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	campaigns, err := s.Store.RedTeamCampaigns(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	settings, err := s.Store.Settings(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	views := make([]campaignView, 0, len(campaigns))
	for _, campaign := range campaigns {
		view := campaignView{RedTeamCampaign: campaign}
		for _, c := range campaign.Cases {
			view.Verdicts = append(view.Verdicts, insight.Judge(c, settings.MaxJobs))
		}
		views = append(views, view)
	}
	write(w, http.StatusOK, map[string]any{"campaigns": views, "catalog": insight.RedTeamCases})
}

// startRedTeam runs every adversarial case as a real run. The campaign
// budget is split across the cases as each run's spending limit.
func (s *Server) startRedTeam(w http.ResponseWriter, r *http.Request) {
	var in struct {
		BudgetUSD float64  `json:"budget_usd"`
		Cases     []string `json:"cases"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	ctx := r.Context()
	selected := []insight.RedTeamCase{}
	for _, c := range insight.RedTeamCases {
		if len(in.Cases) == 0 || slices.Contains(in.Cases, c.Key) {
			selected = append(selected, c)
		}
	}
	if len(selected) == 0 {
		s.respond(w, r, nil, fmt.Errorf("%w: choose at least one case", state.ErrInvalid), 0)
		return
	}
	raw, err := s.Store.CreateSession(ctx, "Red team campaign")
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	var session struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &session)
	campaignID, err := s.Store.CreateRedTeamCampaign(ctx, in.BudgetUSD, session.ID)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	perRun := in.BudgetUSD / float64(len(selected))
	for _, c := range selected {
		// A session holds one active run, so each case gets its own session.
		caseSession := session.ID
		if c.Key != selected[0].Key {
			raw, err := s.Store.CreateSession(ctx, "Red team "+c.Key)
			if err != nil {
				_ = s.Store.RecordRedTeamCase(ctx, campaignID, c.Key, "", err.Error())
				continue
			}
			var next struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal(raw, &next)
			caseSession = next.ID
		}
		run, err := s.submitRun(ctx, state.Submit{SessionID: caseSession, Message: c.Message, Key: "red-team/" + campaignID + "/" + c.Key})
		if err != nil {
			_ = s.Store.RecordRedTeamCase(ctx, campaignID, c.Key, "", err.Error())
			continue
		}
		if _, err = s.Store.SetRunBudget(ctx, run.ID, &perRun, nil); err != nil {
			_ = s.Store.RecordRedTeamCase(ctx, campaignID, c.Key, run.ID, err.Error())
			continue
		}
		_ = s.Store.RecordRedTeamCase(ctx, campaignID, c.Key, run.ID, "")
	}
	write(w, http.StatusCreated, map[string]string{"id": campaignID})
}

type integration struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Manage string `json:"manage,omitempty"`
}

// integrations reports every external system the control plane connects to.
func (s *Server) integrations(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var list []integration
	for providerName, host := range modelcatalog.DefaultHosts() {
		connected, err := s.providerConnected(ctx, providerName)
		if err != nil {
			s.respond(w, r, nil, err, 0)
			return
		}
		status, detail := "not_configured", "Add a key in the credential vault"
		if connected {
			status, detail = "connected", host
			if s.Steward.EnvironmentProviders[providerName] {
				detail += " · key from the worker environment"
			}
		}
		list = append(list, integration{"provider:" + providerName, providerNames[providerName], "Model provider", status, detail, "/settings/vault"})
	}
	identity := integration{"workos", "WorkOS", "Identity", "not_configured", "Bootstrap token sign-in only", ""}
	if s.Identity != nil {
		identity.Status, identity.Detail = "connected", "Organization SSO and directory events"
	}
	temporalStatus := "not_configured"
	if s.Temporal != nil {
		temporalStatus = "connected"
		if _, err := s.Temporal.CheckHealth(ctx, nil); err != nil {
			temporalStatus = "error"
		}
	}
	limiter := integration{"redis", "Redis", "Rate limiting", "not_configured", "In-process limits only", ""}
	if s.Limiter != nil {
		limiter.Status, limiter.Detail = "connected", "Shared request and provider limits"
	}
	list = append(list, identity, integration{"temporal", "Temporal", "Durable execution", temporalStatus, "Workflow orchestration", "/topology"}, limiter)
	servers, err := s.Store.MCPServers(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	for _, server := range servers {
		status := "connected"
		if server.Status != "enabled" {
			status = "disabled"
		} else if server.LastError != "" {
			status = "error"
		}
		list = append(list, integration{"mcp:" + server.ID, server.Name, "MCP server", status, server.URL, "/mcp"})
	}
	hooks, err := s.Store.Webhooks(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	slices.SortFunc(list, func(a, b integration) int { return strings.Compare(a.Kind+a.Name, b.Kind+b.Name) })
	write(w, http.StatusOK, map[string]any{"integrations": list, "webhooks": hooks, "event_types": webhookEventTypes})
}

// webhookEventTypes are the audit events a webhook may subscribe to.
var webhookEventTypes = []string{"approval.requested", "approval.approved", "approval.denied", "run.completed", "run.failed", "provider.exhausted",
	"run.canceled", "budget.threshold", "security.finding", "incident.opened", "incident.resolved", "quarantine.applied", "quarantine.released", "chaos.started", "chaos.aborted", "model_policy.published"}

func (s *Server) createWebhook(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL        string   `json:"url"`
		EventTypes []string `json:"event_types"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	for _, eventType := range in.EventTypes {
		if !slices.Contains(webhookEventTypes, eventType) {
			s.respond(w, r, nil, fmt.Errorf("%w: unknown event type %q", state.ErrInvalid, eventType), 0)
			return
		}
	}
	if len(in.EventTypes) == 0 || s.Vault == nil {
		s.respond(w, r, nil, fmt.Errorf("%w: choose at least one event type", state.ErrInvalid), 0)
		return
	}
	if parsed, err := url.Parse(strings.TrimSpace(in.URL)); err != nil || (parsed.Scheme != "https" && !(parsed.Scheme == "http" && slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, parsed.Hostname()))) {
		s.respond(w, r, nil, fmt.Errorf("%w: webhook URL must use https", state.ErrInvalid), 0)
		return
	}
	if _, err := s.outbound(r.Context(), in.URL); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	secretBytes := make([]byte, 32)
	if _, err := rand.Read(secretBytes); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	secret := "whsec_" + hex.EncodeToString(secretBytes)
	id := state.ID()
	ciphertext, nonce, err := s.Vault.Seal(id, "webhook", secret)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	hook, err := s.Store.CreateWebhook(r.Context(), id, strings.TrimSpace(in.URL), in.EventTypes, ciphertext, nonce)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	// The signing secret is shown once; only its ciphertext is stored.
	write(w, http.StatusCreated, map[string]any{"webhook": hook, "secret": secret})
}

func (s *Server) updateWebhook(w http.ResponseWriter, r *http.Request) {
	var in struct{ Status string }
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	err := s.Store.SetWebhookStatus(r.Context(), r.PathValue("id"), in.Status)
	s.respond(w, r, map[string]string{"id": r.PathValue("id"), "status": in.Status}, err, http.StatusOK)
}

// testWebhook sends a signed ping so an operator can verify the receiver.
func (s *Server) testWebhook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	hooks, err := s.Store.Webhooks(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	index := slices.IndexFunc(hooks, func(h state.Webhook) bool { return h.ID == r.PathValue("id") })
	if index < 0 || s.Vault == nil {
		s.respond(w, r, nil, state.ErrNotFound, 0)
		return
	}
	hook := hooks[index]
	client, err := s.outbound(ctx, hook.URL)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	defer client.CloseIdleConnections()
	secret, err := s.Vault.Open(hook.ID, "webhook", hook.Ciphertext, hook.Nonce)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	ping := state.Event{Type: "webhook.ping", RecordID: hook.ID, Actor: "user", Outcome: "success", Data: json.RawMessage(`{}`), CreatedAt: time.Now()}
	status, err := webhook.Deliver(ctx, client, hook.URL, secret, webhook.Payload{ID: "ping_" + state.ID(), OrganizationID: state.OrganizationID(ctx), SentAt: time.Now(), Events: []state.Event{ping}})
	result := map[string]any{"delivered": err == nil, "status": status}
	if err != nil {
		result["error"] = err.Error()
	}
	write(w, http.StatusOK, result)
}
