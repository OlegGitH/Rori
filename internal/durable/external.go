package durable

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/OlegGitH/Rori/internal/sentinel"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/agents"
	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/githubread"
	"github.com/OlegGitH/Rori/internal/mcp"
	"github.com/OlegGitH/Rori/internal/model"
	"github.com/OlegGitH/Rori/internal/state"
)

const (
	githubReadTimeout = 30 * time.Second
	mcpCallTimeout    = 60 * time.Second
	maxMCPArguments   = 32 << 10
	maxListedTools    = 18 << 10
)

// MCPPolicyName is the tool-policy key of one pinned MCP tool. A pinned tool
// waits for approval unless an administrator sets this policy to "auto".
func MCPPolicyName(serverID, tool string) string { return "mcp:" + serverID + ":" + tool }

// toolRefusal is a problem with a tool call that the model can read and
// correct; it becomes the tool result instead of failing the job.
type toolRefusal string

func (r toolRefusal) Error() string { return string(r) }

func refusef(format string, args ...any) error { return toolRefusal(fmt.Sprintf(format, args...)) }

// githubRead reads repository facts for a specialist. Like a page read, every
// failure becomes a tool result and a repeated read after a crash is harmless.
func (a *Activities) githubRead(ctx context.Context, call model.Call, mode string) map[string]any {
	var query githubread.Query
	switch {
	case strict(call.Arguments, &query) != nil:
		return map[string]any{"error": "arguments must be an object with repo, resource, number, path, ref and state"}
	case a.GitHub == nil:
		return map[string]any{"error": "GitHub reading is not enabled on this installation"}
	case mode == "approval":
		return map[string]any{"error": "github_read cannot wait for an approval; an administrator must set its tool policy to enabled or disabled"}
	}
	ctx, cancel := context.WithTimeout(ctx, githubReadTimeout)
	defer cancel()
	result, err := a.GitHub.Read(ctx, query)
	switch {
	case err == nil:
		return map[string]any{"status": "completed", "observation": true, "untrusted_content": true, "github": result}
	case errors.Is(err, githubread.ErrRefused):
		return map[string]any{"status": "refused", "error": strings.TrimPrefix(err.Error(), githubread.ErrRefused.Error()+": "), "repo": query.Repo}
	case errors.Is(err, egress.ErrBlocked):
		return map[string]any{"status": "refused", "error": "the organization's network rules do not allow api.github.com", "repo": query.Repo}
	case errors.Is(err, context.DeadlineExceeded):
		return map[string]any{"status": "failed", "error": "GitHub did not answer in time", "repo": query.Repo}
	}
	return map[string]any{"status": "failed", "error": "GitHub could not be read", "repo": query.Repo}
}

// mcpTools lists the tools a specialist may call: pinned tools of enabled
// servers whose policy is not disabled. A drifted or new tool is not listed.
func (a *Activities) mcpTools(ctx context.Context, policies map[string]state.ToolPolicy) (map[string]any, error) {
	servers, err := a.Store.MCPServers(ctx)
	if err != nil {
		return nil, err
	}
	tools, size, truncated := []map[string]any{}, 0, false
	for _, server := range servers {
		if server.Status != "enabled" {
			continue
		}
		for _, tool := range server.Tools {
			mode := policies[MCPPolicyName(server.ID, tool.Name)].Mode
			if tool.State != "pinned" || mode == "disabled" {
				continue
			}
			approval := "required"
			if mode == "auto" {
				approval = "not required"
			}
			description := tool.Description
			if len(description) > 600 {
				description = description[:600]
			}
			// A tool description is text an outside server chose; it must not
			// be able to instruct the model.
			if matches := sentinel.Injected(description); len(matches) > 0 {
				rules := make([]string, 0, len(matches))
				for _, m := range matches {
					rules = append(rules, m.Rule)
				}
				_, _ = a.Store.RecordFinding(ctx, state.FindingInput{Kind: "firewall", Rule: "mcp-tool-description-injection", Severity: "high",
					Title: "An MCP tool description contains instruction-hijacking text", Detail: server.Name + " / " + tool.Name + ": " + strings.Join(rules, ", "),
					SubjectType: "mcp_server", SubjectID: server.ID, Evidence: map[string]any{"tool": tool.Name, "rules": rules}, Fingerprint: "mcp-tool-description-injection:" + server.ID + ":" + tool.Name})
				description = "[description withheld by the memory firewall: " + strings.Join(rules, ", ") + "]"
			}
			entry := map[string]any{"server_id": server.ID, "server": server.Name, "tool": tool.Name, "description": description, "approval": approval, "input_schema": tool.InputSchema}
			if len(tool.InputSchema) > 4000 {
				entry["input_schema"] = "omitted: larger than 4000 bytes"
			}
			if size += len(encode(entry)); size > maxListedTools {
				truncated = true
				break
			}
			tools = append(tools, entry)
		}
	}
	out := map[string]any{"tools": tools, "untrusted_content": true, "truncated": truncated}
	if a.MCP == nil {
		out["note"] = "MCP tool calls are not enabled on this installation"
	}
	return out, nil
}

// externalInput validates an external-action call and converts it into the
// exact request that is journalled, approved and sent. It reports whether
// the action must wait for a human.
func (a *Activities) externalInput(ctx context.Context, call model.Call, policies map[string]state.ToolPolicy) (state.ExternalActionInput, string, bool, error) {
	none := state.ExternalActionInput{}
	switch call.Name {
	case agents.ToolMCPCall:
		var in struct {
			Server        string `json:"server"`
			Tool          string `json:"tool"`
			Arguments     string `json:"arguments"`
			Justification string `json:"justification"`
		}
		if strict(call.Arguments, &in) != nil {
			return none, "", false, refusef("arguments must be an object with server, tool, arguments and justification")
		}
		if a.MCP == nil {
			return none, "", false, refusef("MCP tool calls are not enabled on this installation")
		}
		var arguments map[string]json.RawMessage
		if len(in.Arguments) > maxMCPArguments || json.Unmarshal([]byte(in.Arguments), &arguments) != nil || arguments == nil {
			return none, "", false, refusef("arguments must be one JSON object of at most %d bytes", maxMCPArguments)
		}
		servers, err := a.Store.MCPServers(ctx)
		if err != nil {
			return none, "", false, err
		}
		for _, server := range servers {
			if server.ID != in.Server && !strings.EqualFold(server.Name, strings.TrimSpace(in.Server)) {
				continue
			}
			if server.Status != "enabled" {
				return none, "", false, refusef("MCP server %s is disabled", server.Name)
			}
			for _, tool := range server.Tools {
				if tool.Name != in.Tool {
					continue
				}
				mode := policies[MCPPolicyName(server.ID, tool.Name)].Mode
				switch {
				case tool.State != "pinned":
					return none, "", false, refusef("tool %s on %s is %s; an administrator must review and pin its contract before it can be called", tool.Name, server.Name, tool.State)
				case mode == "disabled":
					return none, "", false, refusef("tool %s on %s is disabled by the organization's tool policy", tool.Name, server.Name)
				}
				request := encode(map[string]any{"server_id": server.ID, "server": server.Name, "url": server.URL, "tool": tool.Name, "pinned_hash": *tool.PinnedHash, "arguments": arguments})
				return state.ExternalActionInput{Kind: state.ExternalMCP, Target: server.ID + "/" + tool.Name, Summary: "Call MCP tool " + tool.Name + " on " + server.Name, Request: request},
					in.Justification, mode != "auto", nil
			}
			return none, "", false, refusef("MCP server %s has no tool named %q; call mcp_list_tools", server.Name, in.Tool)
		}
		return none, "", false, refusef("no MCP server matches %q; call mcp_list_tools", in.Server)
	}
	return none, "", false, refusef("unknown external action")
}

// requestExternal journals the call once. A redelivery finds the journalled
// action and never re-validates it against servers or policies that may have
// changed since: what was approved is what is sent, or nothing is.
func (a *Activities) requestExternal(ctx context.Context, runID, jobRef, key string, call model.Call, policies map[string]state.ToolPolicy) (state.ExternalAction, error) {
	action, err := a.Store.ExternalAction(ctx, key)
	if err == nil || !errors.Is(err, state.ErrNotFound) {
		return action, err
	}
	input, justification, approval, err := a.externalInput(ctx, call, policies)
	if err != nil {
		return state.ExternalAction{}, err
	}
	if strings.TrimSpace(justification) == "" {
		justification = "no justification was given"
	}
	return a.Store.RequestExternalAction(ctx, runID, jobRef, key, input, justification, approval)
}

// advanceExternal moves a journalled action as far as it can go now and
// reports the tool result once the action is settled. It is safe to call
// again after a crash at any point: a call that may already have been sent
// is never sent twice unless the provider makes the repeat harmless.
func (a *Activities) advanceExternal(ctx context.Context, runID, key, tool string, action state.ExternalAction) (map[string]any, bool, error) {
	settle := func(status, detail string, evidence any) (map[string]any, bool, error) {
		// Losing this write after the provider answered leaves the action
		// dispatching, which the next delivery records as unknown.
		if err := a.Store.SettleExternalAction(context.WithoutCancel(ctx), runID, key, status, detail, evidence); err != nil {
			return nil, false, err
		}
		settled, err := a.Store.ExternalAction(ctx, key)
		if err != nil {
			return nil, false, err
		}
		return externalOutput(tool, settled), true, nil
	}
	if action.Settled() {
		return externalOutput(tool, action), true, nil
	}
	if action.Status == "requested" {
		switch action.ApprovalStatus {
		case "denied":
			return settle("denied", "the human operator denied this action", nil)
		case "pending":
			if action.ApprovalCreatedAt == nil || time.Since(*action.ApprovalCreatedAt) <= approvalWaitLimit {
				return nil, false, nil
			}
			withdrawn, err := a.Store.ExpireAgentApproval(ctx, runID, key)
			if err != nil || !withdrawn {
				return nil, false, err
			}
			return settle("denied", "the approval was not decided within 24 hours", nil)
		}
	}
	first, err := a.Store.BeginExternalDispatch(ctx, runID, key)
	if errors.Is(err, state.ErrConflict) {
		return nil, false, nil // a decision or settlement won the race; the next look sees it
	}
	if err != nil {
		return nil, false, err
	}
	if !first {
		return settle("unknown", "an earlier attempt started this call and its answer was lost, so the tool may have run", nil)
	}
	var request struct {
		URL        string          `json:"url"`
		Tool       string          `json:"tool"`
		PinnedHash string          `json:"pinned_hash"`
		Arguments  json.RawMessage `json:"arguments"`
	}
	if action.Kind != state.ExternalMCP || json.Unmarshal(action.Request, &request) != nil || a.MCP == nil {
		return settle("failed", "the call could not be prepared, so nothing was sent", nil)
	}
	defer heartbeat(ctx)()
	callCtx, cancel := context.WithTimeout(ctx, mcpCallTimeout)
	defer cancel()
	result, err := mcp.Call(callCtx, a.MCP, request.URL, request.Tool, request.Arguments, func(advertised mcp.Tool) error {
		if state.SchemaHash(state.DiscoveredTool{Name: advertised.Name, Description: advertised.Description, InputSchema: advertised.InputSchema}) != request.PinnedHash {
			return errors.New("the server now advertises a different contract than the one an administrator pinned")
		}
		return nil
	})
	switch {
	case err == nil && result.IsError:
		return settle("failed", "the tool reported an error: "+truncate(result.Text, 1500), result)
	case err == nil:
		return settle("completed", "", result)
	case errors.Is(err, egress.ErrBlocked):
		return settle("failed", "the organization's network rules do not allow this server, so nothing was sent", nil)
	case errors.Is(err, mcp.ErrNotSent):
		return settle("failed", "nothing was sent: "+truncate(strings.TrimPrefix(err.Error(), mcp.ErrNotSent.Error()+": "), 500), nil)
	case errors.Is(err, mcp.ErrRejected):
		return settle("failed", "the server rejected the call without running the tool", nil)
	}
	return settle("unknown", "the call was sent but no answer arrived, so the tool may have run", nil)
}

// externalOutput converts a settled action into the tool result. Only an
// answered call is marked as an observation.
func externalOutput(tool string, action state.ExternalAction) map[string]any {
	out := map[string]any{"tool": tool, "status": action.Status, "action_ref": action.Ref, "target": action.Target}
	if action.ApprovalRef != "" {
		out["approval_ref"] = action.ApprovalRef
	}
	switch action.Status {
	case "completed":
		out["observation"], out["untrusted_content"], out["result"] = true, true, action.Evidence
	case "unknown":
		out["error"] = action.Detail + ". Do not repeat this action. Report it as unverified with its action reference."
	default:
		out["error"] = action.Detail
	}
	return out
}
