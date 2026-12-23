package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/durable"
	"github.com/OlegGitH/Rori/internal/mcp"
	"github.com/OlegGitH/Rori/internal/modelcatalog"
	"github.com/OlegGitH/Rori/internal/state"
)

type toolView struct {
	durable.ToolDefinition
	Mode       string     `json:"mode"`
	Note       string     `json:"note"`
	UpdatedBy  string     `json:"updated_by,omitempty"`
	Granted    []string   `json:"granted_to"`
	Calls30d   int        `json:"calls_30d"`
	Findings   int        `json:"open_findings"`
	LastCalled *time.Time `json:"last_called"`
}

type toolRegistry struct {
	Tools []toolView        `json:"tools"`
	MCP   []state.MCPServer `json:"mcp_servers"`
}

func (s *Server) tools(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	template, _, policies, err := s.templateConfig(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	usage, err := s.Store.ToolUsage(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	registry := toolRegistry{}
	for _, definition := range durable.ToolCatalog(template) {
		view := toolView{ToolDefinition: definition, Mode: "auto", Granted: []string{}}
		if policy, ok := policies[definition.Name]; ok {
			view.Mode, view.Note, view.UpdatedBy = policy.Mode, policy.Note, policy.UpdatedBy
		}
		for _, tool := range template.Tools {
			if tool.Name == definition.Name {
				view.Granted = append(view.Granted, "jarvis")
			}
		}
		for _, role := range []string{"research", "engineering", "critic"} {
			for _, tool := range template.SpecialistTools[role] {
				if tool.Name == definition.Name {
					view.Granted = append(view.Granted, role)
				}
			}
			if slices.Contains(template.RoleTools[role], definition.Name) {
				view.Granted = append(view.Granted, role)
			}
		}
		if u, ok := usage[definition.Name]; ok {
			view.Calls30d, view.LastCalled, view.Findings = u.Calls, u.LastCalled, u.Findings
		}
		registry.Tools = append(registry.Tools, view)
	}
	registry.MCP, err = s.Store.MCPServers(ctx)
	// A pinned MCP tool is its own policy subject and waits for approval
	// until an administrator sets it to auto.
	for _, definition := range durable.MCPToolDefinitions(registry.MCP) {
		view := toolView{ToolDefinition: definition, Mode: "approval", Granted: definition.Roles}
		if policy, ok := policies[definition.Name]; ok {
			view.Mode, view.Note, view.UpdatedBy = policy.Mode, policy.Note, policy.UpdatedBy
		}
		registry.Tools = append(registry.Tools, view)
	}
	s.respond(w, r, registry, err, http.StatusOK)
}

func (s *Server) setToolPolicy(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mode string `json:"mode"`
		Note string `json:"note"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	name := r.PathValue("name")
	template, _, _, err := s.templateConfig(r.Context())
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	var definition *durable.ToolDefinition
	for _, tool := range durable.ToolCatalog(template) {
		if tool.Name == name {
			definition = &tool
		}
	}
	if definition == nil && strings.HasPrefix(name, "mcp:") {
		servers, err := s.Store.MCPServers(r.Context())
		if err != nil {
			s.respond(w, r, nil, err, 0)
			return
		}
		for _, tool := range durable.MCPToolDefinitions(servers) {
			if tool.Name == name {
				definition = &tool
			}
		}
	}
	if definition == nil || !definition.Lockable {
		s.respond(w, r, nil, state.ErrNotFound, 0)
		return
	}
	policy, err := s.Store.SetToolPolicy(r.Context(), name, in.Mode, in.Note, definition.Approvable)
	s.respond(w, r, policy, err, http.StatusOK)
}

// externalActions lists the journal of effects specialists requested on
// outside systems, newest first. ?status=unknown shows the ones whose
// outcome a person must check.
func (s *Server) externalActions(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	switch status {
	case "", "requested", "dispatching", "completed", "verified", "not_applied", "unknown", "failed", "denied":
	default:
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	actions, err := s.Store.ExternalActions(r.Context(), status, 100)
	s.respond(w, r, map[string]any{"actions": actions}, err, http.StatusOK)
}

func (s *Server) mcpServers(w http.ResponseWriter, r *http.Request) {
	servers, err := s.Store.MCPServers(r.Context())
	s.respond(w, r, servers, err, http.StatusOK)
}

func (s *Server) createMCPServer(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, URL string }
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	server, err := s.Store.CreateMCPServer(r.Context(), in.Name, in.URL)
	if err == nil {
		server, err = s.discoverMCP(r.Context(), server)
	}
	s.respond(w, r, server, err, http.StatusCreated)
}

func (s *Server) updateMCPServer(w http.ResponseWriter, r *http.Request) {
	var in struct{ Status string }
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	server, err := s.Store.SetMCPServerStatus(r.Context(), r.PathValue("id"), in.Status)
	s.respond(w, r, server, err, http.StatusOK)
}

func (s *Server) rediscoverMCP(w http.ResponseWriter, r *http.Request) {
	server, err := s.Store.MCPServer(r.Context(), r.PathValue("id"))
	if err == nil {
		server, err = s.discoverMCP(r.Context(), server)
	}
	s.respond(w, r, server, err, http.StatusOK)
}

// discoverMCP reads a server's tool contract and records drift from the
// pinned schemas as findings. A failed discovery is stored on the server.
func (s *Server) discoverMCP(ctx context.Context, server state.MCPServer) (state.MCPServer, error) {
	client, err := s.outbound(ctx, server.URL)
	if err != nil {
		_, _ = s.Store.RecordMCPDiscovery(ctx, server.ID, nil, nil, err.Error())
		return s.Store.MCPServer(ctx, server.ID)
	}
	defer client.CloseIdleConnections()
	discoveryCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	discovery, err := mcp.Discover(discoveryCtx, client, server.URL)
	if err != nil {
		_, _ = s.Store.RecordMCPDiscovery(ctx, server.ID, nil, nil, err.Error())
		return s.Store.MCPServer(ctx, server.ID)
	}
	tools := make([]state.DiscoveredTool, 0, len(discovery.Tools))
	for _, tool := range discovery.Tools {
		tools = append(tools, state.DiscoveredTool{Name: tool.Name, Description: tool.Description, InputSchema: tool.InputSchema})
	}
	drifted, err := s.Store.RecordMCPDiscovery(ctx, server.ID, discovery.ServerInfo, tools, "")
	if err != nil {
		return state.MCPServer{}, err
	}
	for _, name := range drifted {
		if _, err = s.Store.RecordFinding(ctx, state.FindingInput{Kind: "drift", Rule: "mcp-schema-drift", Severity: "high",
			Title: "MCP tool " + name + " on " + server.Name + " changed since it was pinned", Detail: "Review the new contract before pinning it again; a changed description or schema can carry instructions to agents.",
			SubjectType: "mcp_server", SubjectID: server.ID, Evidence: map[string]string{"tool": name, "server": server.Name},
			Fingerprint: "mcp-drift:" + server.ID + ":" + name + ":" + time.Now().UTC().Format("2006-01-02")}); err != nil {
			return state.MCPServer{}, err
		}
	}
	return s.Store.MCPServer(ctx, server.ID)
}

func (s *Server) pinMCPTools(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Tools []string `json:"tools"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	err := s.Store.PinMCPTools(r.Context(), r.PathValue("id"), in.Tools)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	server, err := s.Store.MCPServer(r.Context(), r.PathValue("id"))
	s.respond(w, r, server, err, http.StatusOK)
}

func (s *Server) dataInventory(w http.ResponseWriter, r *http.Request) {
	inventory, err := s.Store.DataInventory(r.Context())
	s.respond(w, r, inventory, err, http.StatusOK)
}

// dataExport streams one category as JSON lines.
func (s *Server) dataExport(w http.ResponseWriter, r *http.Request) {
	category := r.URL.Query().Get("category")
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Content-Disposition", `attachment; filename="jarvis-`+category+`.ndjson"`)
	started := false
	err := s.Store.ExportCategory(r.Context(), category, func(record json.RawMessage) error {
		started = true
		if _, err := w.Write(record); err != nil {
			return err
		}
		_, err := w.Write([]byte("\n"))
		return err
	})
	if err != nil && !started {
		w.Header().Del("Content-Disposition")
		s.respond(w, r, nil, err, 0)
	}
}

type destination struct {
	Host    string `json:"host"`
	Purpose string `json:"purpose"`
	Allowed bool   `json:"allowed"`
}

type networkView struct {
	Enforced     bool               `json:"enforced"`
	Rules        []state.EgressRule `json:"rules"`
	Destinations []destination      `json:"destinations"`
}

// network reports egress rules and every destination the control plane
// uses: connected providers, MCP servers, webhooks, and OSV.
func (s *Server) network(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	settings, err := s.Store.Settings(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	view := networkView{Enforced: settings.EgressEnforced}
	if view.Rules, err = s.Store.EgressRules(ctx); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	hosts, err := s.destinations(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	for host, purpose := range hosts {
		view.Destinations = append(view.Destinations, destination{Host: host, Purpose: purpose, Allowed: !settings.EgressEnforced || state.HostAllowed(view.Rules, host)})
	}
	slices.SortFunc(view.Destinations, func(a, b destination) int { return strings.Compare(a.Host, b.Host) })
	write(w, http.StatusOK, view)
}

func (s *Server) destinations(ctx context.Context) (map[string]string, error) {
	hosts := map[string]string{"api.osv.dev": "Vulnerability scanning (on demand)"}
	defaults := modelcatalog.DefaultHosts()
	for providerName, host := range defaults {
		connected, err := s.providerConnected(ctx, providerName)
		if err != nil {
			return nil, err
		}
		if connected {
			hosts[host] = "Model provider: " + providerNames[providerName]
		}
	}
	servers, err := s.Store.MCPServers(ctx)
	if err != nil {
		return nil, err
	}
	for _, server := range servers {
		hosts[modelcatalog.Host("", server.URL)] = "MCP server: " + server.Name
	}
	hooks, err := s.Store.Webhooks(ctx)
	if err != nil {
		return nil, err
	}
	for _, hook := range hooks {
		hosts[modelcatalog.Host("", hook.URL)] = "Webhook"
	}
	return hosts, nil
}

func (s *Server) addEgressRule(w http.ResponseWriter, r *http.Request) {
	var in struct{ Host, Note string }
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	rule, err := s.Store.AddEgressRule(r.Context(), in.Host, in.Note)
	s.respond(w, r, rule, err, http.StatusCreated)
}

func (s *Server) removeEgressRule(w http.ResponseWriter, r *http.Request) {
	err := s.Store.RemoveEgressRule(r.Context(), r.PathValue("host"))
	s.respond(w, r, map[string]string{"host": r.PathValue("host"), "status": "removed"}, err, http.StatusOK)
}

type topologyNode struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type topologyEdge struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Label  string `json:"label"`
	Status string `json:"status"`
}

type topology struct {
	Nodes []topologyNode `json:"nodes"`
	Edges []topologyEdge `json:"edges"`
}

// workerPollers reports fresh activity consumers only when workflow consumers
// are also observed. A missing Temporal client is unknown, never healthy.
func (s *Server) workerPollers(ctx context.Context) (int, *time.Time, error) {
	presence, err := s.observeWorkerPresence(ctx)
	if err != nil {
		return 0, nil, err
	}
	if presence.Workflow == 0 {
		return 0, presence.LastPoll, nil
	}
	return presence.Activity, presence.LastPoll, nil
}

func (s *Server) topology(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	view := topology{}
	add := func(n topologyNode) { view.Nodes = append(view.Nodes, n) }
	link := func(from, to, label, status string) {
		view.Edges = append(view.Edges, topologyEdge{From: from, To: to, Label: label, Status: status})
	}
	add(topologyNode{"console", "Console", "interface", "healthy", "Next.js server; holds the session cookie"})
	add(topologyNode{"api", "Rori API", "service", "healthy", "Serving this request"})
	add(topologyNode{"postgres", "PostgreSQL", "datastore", "healthy", "Application truth; organization isolation enforced"})
	link("console", "api", "HTTPS", "healthy")
	link("api", "postgres", "SQL", "healthy")
	temporalStatus, temporalDetail := "unknown", "No Temporal client in this process"
	if s.Temporal != nil {
		if _, err := s.Temporal.CheckHealth(ctx, nil); err != nil {
			temporalStatus, temporalDetail = "down", err.Error()
		} else {
			temporalStatus, temporalDetail = "healthy", "Durable workflows"
		}
	}
	add(topologyNode{"temporal", "Temporal", "orchestrator", temporalStatus, temporalDetail})
	link("api", "temporal", "Outbox dispatch", temporalStatus)
	pollers, lastPoll, err := s.workerPollers(ctx)
	workerStatus, workerDetail := "unknown", "No recent workflow/activity polling observed; workers may be busy, stopped or on another queue"
	if err != nil {
		workerStatus, workerDetail = "unknown", err.Error()
	} else if pollers > 0 {
		workerStatus, workerDetail = "healthy", strconv.Itoa(pollers)+" recent activity poller(s), with workflow polling observed; capacity is not guaranteed"
		if lastPoll != nil {
			workerDetail += ", last poll " + time.Since(*lastPoll).Round(time.Second).String() + " ago"
		}
	}
	add(topologyNode{"worker", "Workers", "worker", workerStatus, workerDetail})
	link("temporal", "worker", "Task queue", workerStatus)
	link("worker", "postgres", "Checkpoints", workerStatus)
	profiles, err := s.Store.ModelProfiles(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	providers := map[string][]string{}
	for _, p := range profiles {
		providers[p.Provider] = append(providers[p.Provider], p.Status)
	}
	for providerName, statuses := range providers {
		status := "down"
		switch {
		case slices.Contains(statuses, "available") || slices.Contains(statuses, "unknown"):
			status = "healthy"
		case slices.Contains(statuses, "degraded") || slices.Contains(statuses, "exhausted"):
			status = "degraded"
		}
		id := "provider:" + providerName
		add(topologyNode{id, providerNames[providerName], "provider", status, strconv.Itoa(len(statuses)) + " model route(s)"})
		link("worker", id, "Model calls", status)
	}
	devices, err := s.Store.List(ctx, "devices", state.Filter{Limit: 100})
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	for _, raw := range devices {
		var d struct {
			ID, Name, Status string
			LastSeenAt       *time.Time `json:"last_seen_at"`
		}
		if decodeJSON(raw, &d) != nil || d.Status == "revoked" {
			continue
		}
		status, detail := "healthy", "Reported recently"
		switch {
		case d.Status != "active":
			status, detail = "down", "Status: "+d.Status
		case d.LastSeenAt == nil || time.Since(*d.LastSeenAt) > 10*time.Minute:
			status, detail = "degraded", "No heartbeat in the last 10 minutes"
		}
		id := "device:" + d.ID
		add(topologyNode{id, d.Name, "computer", status, detail})
		link(id, "api", "Signed HTTPS polling", status)
	}
	servers, err := s.Store.MCPServers(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	for _, server := range servers {
		status := "healthy"
		if server.Status != "enabled" {
			status = "down"
		} else if server.LastError != "" {
			status = "degraded"
		}
		id := "mcp:" + server.ID
		add(topologyNode{id, server.Name, "mcp", status, strconv.Itoa(len(server.Tools)) + " tool(s) discovered"})
		link("api", id, "MCP discovery", status)
	}
	write(w, http.StatusOK, view)
}

func (s *Server) interactionGraph(w http.ResponseWriter, r *http.Request) {
	days, err := number(r, "days", 30)
	if err != nil || days < 1 || days > 365 {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	nodes, edges, err := s.Store.InteractionGraph(r.Context(), time.Now().AddDate(0, 0, -days))
	s.respond(w, r, map[string]any{"nodes": nodes, "edges": edges, "days": days}, err, http.StatusOK)
}

func (s *Server) fabric(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	channels, err := s.Store.FabricStats(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	pollers, lastPoll, pollErr := s.workerPollers(ctx)
	worker := map[string]any{"pollers": pollers, "last_poll": lastPoll}
	if pollErr != nil {
		worker["error"] = pollErr.Error()
	}
	write(w, http.StatusOK, map[string]any{"channels": channels, "worker": worker})
}

func (s *Server) swarm(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	findings, err := s.Store.Findings(ctx, state.FindingFilter{Kinds: []string{"swarm"}})
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	facts, err := s.Store.ReadinessFacts(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	settings, err := s.Store.Settings(ctx)
	s.respond(w, r, map[string]any{"findings": findings, "active_runs": facts.ActiveRuns, "waiting_runs": facts.WaitingRuns, "max_jobs": settings.MaxJobs}, err, http.StatusOK)
}
