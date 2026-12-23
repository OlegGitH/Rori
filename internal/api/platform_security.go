package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/device"
	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/sentinel"
	"github.com/OlegGitH/Rori/internal/state"
)

const osvEndpoint = "https://api.osv.dev"

// outbound returns the HTTP client for control-plane egress after checking
// the organization's network rules for the target. The client re-checks
// every request it sends, so a redirect cannot leave the allowed hosts.
func (s *Server) outbound(ctx context.Context, target string) (*http.Client, error) {
	parsed, err := url.Parse(target)
	if err != nil || parsed.Hostname() == "" {
		return nil, fmt.Errorf("%w: invalid URL", state.ErrInvalid)
	}
	if err = s.Store.CheckEgress(ctx, parsed.Hostname()); err != nil {
		return nil, err
	}
	client := s.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	return egress.Client(client, s.Store, s.EgressOptions), nil
}

type securityOverview struct {
	Findings         map[string]map[string]int `json:"findings"`
	OpenIncidents    int                       `json:"open_incidents"`
	ActiveQuarantine int                       `json:"active_quarantines"`
	FirewallMode     string                    `json:"firewall_mode"`
	EgressEnforced   bool                      `json:"egress_enforced"`
	LastScan         *time.Time                `json:"last_scan"`
	Recent           []state.Finding           `json:"recent"`
}

func (s *Server) securityOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var overview securityOverview
	var err error
	if overview.Findings, err = s.Store.FindingCounts(ctx); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	incidents, err := s.Store.Incidents(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	for _, incident := range incidents {
		if incident.Status != "resolved" {
			overview.OpenIncidents++
		}
	}
	quarantines, err := s.Store.Quarantines(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	for _, q := range quarantines {
		if q.Status == "active" {
			overview.ActiveQuarantine++
		}
	}
	settings, err := s.Store.Settings(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	overview.FirewallMode, overview.EgressEnforced = settings.FirewallMode, settings.EgressEnforced
	if overview.LastScan, err = s.Store.SentinelScannedAt(ctx); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	overview.Recent, err = s.Store.Findings(ctx, state.FindingFilter{Status: "open", Limit: 8})
	s.respond(w, r, overview, err, http.StatusOK)
}

func (s *Server) findings(w http.ResponseWriter, r *http.Request) {
	filter := state.FindingFilter{Status: r.URL.Query().Get("status")}
	if kinds := r.URL.Query().Get("kind"); kinds != "" {
		filter.Kinds = strings.Split(kinds, ",")
	}
	findings, err := s.Store.Findings(r.Context(), filter)
	s.respond(w, r, findings, err, http.StatusOK)
}

func (s *Server) updateFinding(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Status string `json:"status"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	finding, err := s.Store.UpdateFindingStatus(r.Context(), r.PathValue("id"), in.Status)
	s.respond(w, r, finding, err, http.StatusOK)
}

func (s *Server) scanNow(w http.ResponseWriter, r *http.Request) {
	created, err := sentinel.Run(r.Context(), s.Store, time.Now())
	s.respond(w, r, map[string]int{"new_findings": created}, err, http.StatusOK)
}

func (s *Server) incidents(w http.ResponseWriter, r *http.Request) {
	incidents, err := s.Store.Incidents(r.Context())
	s.respond(w, r, incidents, err, http.StatusOK)
}

func (s *Server) incident(w http.ResponseWriter, r *http.Request) {
	incident, err := s.Store.Incident(r.Context(), r.PathValue("id"))
	s.respond(w, r, incident, err, http.StatusOK)
}

func (s *Server) openIncident(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title      string   `json:"title"`
		Severity   string   `json:"severity"`
		Summary    string   `json:"summary"`
		FindingIDs []string `json:"finding_ids"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	incident, err := s.Store.OpenIncident(r.Context(), in.Title, in.Severity, in.Summary, in.FindingIDs)
	s.respond(w, r, incident, err, http.StatusCreated)
}

func (s *Server) updateIncident(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Status  string `json:"status"`
		Summary string `json:"summary"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	incident, err := s.Store.UpdateIncident(r.Context(), r.PathValue("id"), in.Status, in.Summary)
	s.respond(w, r, incident, err, http.StatusOK)
}

func (s *Server) quarantines(w http.ResponseWriter, r *http.Request) {
	quarantines, err := s.Store.Quarantines(r.Context())
	s.respond(w, r, quarantines, err, http.StatusOK)
}

func (s *Server) quarantine(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SubjectType string `json:"subject_type"`
		SubjectID   string `json:"subject_id"`
		Reason      string `json:"reason"`
		IncidentID  string `json:"incident_id"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	// Containing a token revokes it for good, and only administrators manage
	// other people's credentials.
	if p, ok := principalFrom(r.Context()); in.SubjectType == "token" && (!ok || p.Role != "admin" || !hasPermission(p, "admin")) {
		write(w, http.StatusForbidden, map[string]string{"error": "only an administrator can contain a token"})
		return
	}
	q, err := s.Store.Quarantine(r.Context(), in.SubjectType, in.SubjectID, in.Reason, in.IncidentID)
	s.respond(w, r, q, err, http.StatusCreated)
}

func (s *Server) releaseQuarantine(w http.ResponseWriter, r *http.Request) {
	q, err := s.Store.ReleaseQuarantine(r.Context(), r.PathValue("id"))
	s.respond(w, r, q, err, http.StatusOK)
}

// firewallTest shows what the memory firewall would do with text in every
// mode, without recording anything.
func (s *Server) firewallTest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if len(in.Text) > 64<<10 {
		s.respond(w, r, nil, fmt.Errorf("%w: text exceeds 64 KiB", state.ErrInvalid), 0)
		return
	}
	output := string(mustJSON(map[string]string{"content": in.Text}))
	results := map[string]string{}
	for _, mode := range []string{"flag", "redact", "block"} {
		results[mode], _ = sentinel.Apply(mode, output)
	}
	write(w, http.StatusOK, map[string]any{"matches": sentinel.Scan(in.Text), "results": results})
}

type supplyChain struct {
	Components []sentinel.Component `json:"components"`
	Devices    []deviceVersion      `json:"devices"`
	Findings   []state.Finding      `json:"findings"`
	Current    string               `json:"device_agent_version"`
}

type deviceVersion struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Current bool   `json:"current"`
}

func directModules() map[string]bool {
	direct := map[string]bool{}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if !strings.Contains(dep.Path, "/internal/") {
				direct[dep.Path] = true
			}
		}
	}
	return direct
}

func (s *Server) supplyChain(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	view := supplyChain{Components: sentinel.Inventory(nil), Current: device.Version}
	records, err := s.Store.List(ctx, "devices", state.Filter{Limit: 100})
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	for _, raw := range records {
		var d struct{ ID, Name, Version, Status string }
		if decodeJSON(raw, &d) == nil && d.Status != "revoked" {
			view.Devices = append(view.Devices, deviceVersion{d.ID, d.Name, d.Version, d.Version == device.Version})
		}
	}
	view.Findings, err = s.Store.Findings(ctx, state.FindingFilter{Kinds: []string{"supply_chain"}})
	s.respond(w, r, view, err, http.StatusOK)
}

// scanSupplyChain checks every compiled module against OSV.dev and records
// each advisory as a finding.
func (s *Server) scanSupplyChain(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	client, err := s.outbound(ctx, osvEndpoint)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	defer client.CloseIdleConnections()
	components := sentinel.Inventory(nil)
	vulnerabilities, err := sentinel.QueryOSV(ctx, client, osvEndpoint, components)
	if err != nil {
		write(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	created := 0
	for _, v := range vulnerabilities {
		summary, severity := sentinel.Advisory(ctx, client, osvEndpoint, v.ID)
		isNew, err := s.Store.RecordFinding(ctx, state.FindingInput{Kind: "supply_chain", Rule: "osv-advisory", Severity: severity,
			Title: v.ID + " affects " + v.Component + " " + v.Version, Detail: summary, SubjectType: "component", SubjectID: v.Component,
			Evidence:    map[string]string{"advisory": v.ID, "component": v.Component, "version": v.Version, "source": "https://osv.dev/vulnerability/" + v.ID},
			Fingerprint: "osv:" + v.ID + ":" + v.Component + "@" + v.Version})
		if err != nil {
			s.respond(w, r, nil, err, 0)
			return
		}
		if isNew {
			created++
		}
	}
	write(w, http.StatusOK, map[string]int{"components": len(components), "advisories": len(vulnerabilities), "new_findings": created})
}

func mustJSON(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}

func decodeJSON(raw json.RawMessage, target any) error { return json.Unmarshal(raw, target) }
