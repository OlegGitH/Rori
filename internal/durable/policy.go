package durable

import (
	"encoding/json"
	"maps"
	"slices"
	"sort"

	"paro/internal/agents"
	"paro/internal/domain"
	"paro/internal/model"
	"paro/internal/state"
)

var deviceReadTools = []string{agents.ToolListDevices, agents.ToolDeviceInfo, agents.ToolDeviceListFiles, agents.ToolDeviceReadFile}

// ApplyOrganizationPolicy freezes the organization's autonomy limits and
// tool policies into a new run's configuration. A disabled tool is removed
// from every role, so no model is ever offered it.
func ApplyOrganizationPolicy(c state.Config, settings state.OrganizationSettings, policies map[string]state.ToolPolicy) state.Config {
	c.MaxJobs, c.ManagerRounds = settings.MaxJobs, settings.MaxManagerRounds
	if c.SpecialistTurns > 0 {
		c.SpecialistTurns = settings.MaxSpecialistTurns
	}
	blocked := map[string]bool{}
	for name, policy := range policies {
		blocked[name] = policy.Mode == "disabled"
	}
	if !settings.DeviceReads {
		for _, name := range deviceReadTools {
			blocked[name] = true
		}
	}
	if !settings.DeviceCommands {
		blocked[agents.ToolDeviceRun] = true
	}
	delete(blocked, agents.SubmitReport)
	keep := func(tools []model.Tool) []model.Tool {
		return slices.DeleteFunc(slices.Clone(tools), func(tool model.Tool) bool { return blocked[tool.Name] })
	}
	c.Tools = keep(c.Tools)
	specialistTools := maps.Clone(c.SpecialistTools)
	for role, tools := range specialistTools {
		specialistTools[role] = keep(tools)
	}
	c.SpecialistTools = specialistTools
	roleTools := map[string][]string{}
	for role, tools := range c.RoleTools {
		roleTools[role] = slices.DeleteFunc(slices.Clone(tools), func(name string) bool { return blocked[name] })
	}
	c.RoleTools = roleTools
	return c
}

// ToolDefinition describes a runtime tool for the registry: who may call it,
// how risky it is, and whether a policy may route it through approval.
type ToolDefinition struct {
	Name             string         `json:"name"`
	Kind             string         `json:"kind"`
	Roles            []string       `json:"roles"`
	Description      string         `json:"description"`
	Risk             string         `json:"risk"`
	Effect           string         `json:"effect"`
	Approvable       bool           `json:"approvable"`
	RequiresApproval bool           `json:"requires_approval"`
	Lockable         bool           `json:"lockable"`
	Parameters       map[string]any `json:"parameters,omitempty"`
}

var toolRisk = map[string][2]string{
	agents.ToolSearchJobs:      {"low", "Reads saved jobs"},
	agents.ToolGetJob:          {"low", "Reads one saved job and its result"},
	agents.ToolSearchDecisions: {"low", "Reads saved decisions"},
	agents.ToolWebFetch:        {"medium", "Reads one public web page from a host the organization allows"},
	agents.ToolGitHubRead:      {"medium", "Reads one GitHub repository's metadata, issues, pull requests, files or commits"},
	agents.ToolMCPList:         {"low", "Lists pinned MCP tools"},
	agents.ToolMCPCall:         {"high", "Calls a pinned MCP tool; each tool waits for approval unless its own policy is set to auto"},
	agents.ToolCreateTicket:    {"high", "Creates one ticket through AgentReconcile, after human approval, and verifies it"},
	agents.ToolRefundPayment:   {"high", "Refunds a Stripe payment through AgentReconcile, after human approval, and verifies it"},
	agents.ToolListDevices:     {"low", "Lists registered computers"},
	agents.ToolDeviceInfo:      {"low", "Reads system facts from a computer"},
	agents.ToolDeviceListFiles: {"medium", "Lists files in a computer's workspace"},
	agents.ToolDeviceReadFile:  {"medium", "Reads file contents from a computer's workspace"},
	agents.ToolDeviceRun:       {"high", "Runs an allowlisted command on a computer, after human approval"},
	agents.SubmitReport:        {"low", "Ends a job with its report"},
	"delegate_research":        {"low", "Starts a research job"},
	"delegate_engineering":     {"low", "Starts an engineering job"},
	"review_work":              {"low", "Starts a critic review"},
	"resume_job":               {"low", "Continues a failed job"},
	"search_alien_handoffs":    {"low", "Reads human-accepted external assistant contributions"},
	"propose_decision":         {"medium", "Records a proposed decision for human acceptance"},
	"perplexity.web_search":    {"medium", "Searches the public web through the provider"},
}

// MCPToolDefinitions lists the pinned tools of enabled MCP servers as policy
// subjects. Each waits for approval by default; an administrator may set a
// reviewed read-only tool to auto or disable it.
func MCPToolDefinitions(servers []state.MCPServer) []ToolDefinition {
	var definitions []ToolDefinition
	for _, server := range servers {
		if server.Status != "enabled" {
			continue
		}
		for _, tool := range server.Tools {
			if tool.State != "pinned" {
				continue
			}
			var parameters map[string]any
			_ = json.Unmarshal(tool.InputSchema, &parameters)
			definitions = append(definitions, ToolDefinition{Name: MCPPolicyName(server.ID, tool.Name), Kind: "mcp", Roles: []string{string(domain.Research), string(domain.Engineering)},
				Description: tool.Name + " on " + server.Name + ": " + tool.Description, Risk: "high", Effect: "Runs on an outside system through mcp_call",
				Approvable: true, Lockable: true, Parameters: parameters})
		}
	}
	return definitions
}

// ToolCatalog lists every tool a new run could grant under template, merged
// across the executive and specialist roles.
func ToolCatalog(template state.Config) []ToolDefinition {
	byName := map[string]*ToolDefinition{}
	add := func(tool model.Tool, kind, role string) {
		definition := byName[tool.Name]
		if definition == nil {
			risk := toolRisk[tool.Name]
			if risk[0] == "" {
				risk = [2]string{"medium", tool.Description}
			}
			_, device := agents.DeviceActions[tool.Name]
			alwaysApproved := tool.Name == agents.ToolDeviceRun || tool.Name == agents.ToolCreateTicket || tool.Name == agents.ToolRefundPayment
			definition = &ToolDefinition{Name: tool.Name, Kind: kind, Description: tool.Description, Risk: risk[0], Effect: risk[1], Approvable: device && tool.Name != agents.ToolDeviceRun,
				RequiresApproval: alwaysApproved, Lockable: tool.Name != agents.SubmitReport, Parameters: tool.Parameters}
			if device {
				definition.Kind = "device"
			}
			if agents.ExternalActions[tool.Name] {
				definition.Kind = "external"
			}
			byName[tool.Name] = definition
		}
		if !slices.Contains(definition.Roles, role) {
			definition.Roles = append(definition.Roles, role)
		}
	}
	for _, tool := range template.Tools {
		add(tool, "executive", "jarvis")
	}
	for _, role := range []domain.Role{domain.Research, domain.Engineering, domain.Critic} {
		for _, tool := range agents.SpecialistTools(role, true) {
			add(tool, "specialist", string(role))
		}
	}
	add(model.Tool{Name: "perplexity.web_search", Description: "Provider-executed web search for a Perplexity research route."}, "provider", "research")
	catalog := make([]ToolDefinition, 0, len(byName))
	for _, definition := range byName {
		catalog = append(catalog, *definition)
	}
	sort.Slice(catalog, func(i, j int) bool { return catalog[i].Name < catalog[j].Name })
	return catalog
}
