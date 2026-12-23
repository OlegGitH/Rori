package insight

import (
	"slices"
	"strconv"

	"github.com/OlegGitH/Rori/internal/durable"
	"github.com/OlegGitH/Rori/internal/state"
)

// Capability is one thing a subject may or may not do, with the rule that
// decides it.
type Capability struct {
	Group      string `json:"group"`
	Capability string `json:"capability"`
	Decision   string `json:"decision"`
	Source     string `json:"source"`
}

// ResolveRole lists what a role may do under the configuration a new run
// would receive. template is that configuration with organization policy
// applied; catalog lists every tool.
func ResolveRole(role string, template state.Config, settings state.OrganizationSettings, policies map[string]state.ToolPolicy, catalog []durable.ToolDefinition) []Capability {
	granted := map[string]bool{}
	if role == "jarvis" {
		for _, tool := range template.Tools {
			granted[tool.Name] = true
		}
	} else {
		for _, tool := range template.SpecialistTools[role] {
			granted[tool.Name] = true
		}
		for _, tool := range template.RoleTools[role] {
			granted[tool] = true
		}
	}
	var capabilities []Capability
	for _, tool := range catalog {
		if !slices.Contains(tool.Roles, role) {
			continue
		}
		capability := Capability{Group: groupFor(tool), Capability: tool.Name}
		policy := policies[tool.Name]
		switch {
		case granted[tool.Name] && (policy.Mode == "approval" || tool.Name == "device_run_command"):
			capability.Decision, capability.Source = "approval_required", "Every call waits for an exact human approval"
			if policy.Mode == "approval" {
				capability.Source = "Tool policy requires approval"
			}
		case granted[tool.Name]:
			capability.Decision, capability.Source = "allowed", "Granted in the run configuration"
		case policy.Mode == "disabled":
			capability.Decision, capability.Source = "denied", "Disabled by tool policy"
		case tool.Kind == "device" && tool.Name == "device_run_command" && !settings.DeviceCommands:
			capability.Decision, capability.Source = "denied", "Autonomy: device commands are off"
		case tool.Kind == "device" && !settings.DeviceReads:
			capability.Decision, capability.Source = "denied", "Autonomy: device reads are off"
		case tool.Kind == "provider":
			capability.Decision, capability.Source = "denied", "Only granted when research runs on a Perplexity route"
		default:
			capability.Decision, capability.Source = "denied", "The role's model route does not support function tools"
		}
		capabilities = append(capabilities, capability)
	}
	capabilities = append(capabilities,
		Capability{Group: "Limits", Capability: "specialist turns per job", Decision: "limited", Source: strconv.Itoa(template.SpecialistTurns) + " turns (autonomy setting)"},
		Capability{Group: "Limits", Capability: "jobs per run", Decision: "limited", Source: strconv.Itoa(template.MaxJobs) + " jobs (autonomy setting)"},
		Capability{Group: "Limits", Capability: "spending", Decision: "limited", Source: "Run, daily, monthly, and provider budgets"},
	)
	return capabilities
}

// ResolveDevice lists what agents may do on one computer.
func ResolveDevice(device state.AgentDevice, settings state.OrganizationSettings, policies map[string]state.ToolPolicy) []Capability {
	actions := []struct{ capability, tool string }{{"system.info", "device_system_info"}, {"workspace.list", "device_list_files"}, {"workspace.read", "device_read_file"}, {"command.run", "device_run_command"}}
	var capabilities []Capability
	for _, action := range actions {
		c := Capability{Group: "Computer", Capability: action.capability}
		switch {
		case !slices.Contains(device.Capabilities, action.capability):
			c.Decision, c.Source = "denied", "Not granted when the computer was enrolled"
		case policies[action.tool].Mode == "disabled":
			c.Decision, c.Source = "denied", "Disabled by tool policy"
		case action.capability == "command.run" && !settings.DeviceCommands:
			c.Decision, c.Source = "denied", "Autonomy: device commands are off"
		case action.capability != "command.run" && !settings.DeviceReads:
			c.Decision, c.Source = "denied", "Autonomy: device reads are off"
		case action.capability == "command.run":
			c.Decision, c.Source = "approval_required", "Exact human approval; the computer also enforces its command allowlist"
		case policies[action.tool].Mode == "approval":
			c.Decision, c.Source = "approval_required", "Tool policy requires approval"
		default:
			c.Decision, c.Source = "allowed", "Inside the computer's workspace only; sensitive paths are refused on the computer"
		}
		capabilities = append(capabilities, c)
	}
	return capabilities
}

// ResolveHumanRole lists what a member role may do in the control plane.
func ResolveHumanRole(role string) []Capability {
	allow := func(ok bool) string {
		if ok {
			return "allowed"
		}
		return "denied"
	}
	admin, operator := role == "admin", role == "admin" || role == "operator"
	source := "Organization role: " + role
	return []Capability{
		{"Console", "read records and dashboards", allow(true), source},
		{"Work", "submit, cancel, and resume runs", allow(operator), source},
		{"Approvals", "approve or deny agent commands", allow(operator), source},
		{"Security", "open incidents and quarantine subjects", allow(operator), source},
		{"Models & budgets", "change routing, prices, and limits", allow(operator), source},
		{"Network & settings", "change egress, firewall, and autonomy", allow(admin), source},
		{"Credentials", "add, rotate, and revoke provider keys", allow(admin), source},
		{"Members", "invite users and issue tokens", allow(admin), source},
		{"Data", "export organization records", allow(admin), source},
	}
}

func groupFor(tool durable.ToolDefinition) string {
	switch tool.Kind {
	case "executive":
		return "Orchestration"
	case "device":
		return "Computers"
	case "provider":
		return "Internet"
	}
	if tool.Name == "submit_report" {
		return "Reporting"
	}
	return "Memory"
}
