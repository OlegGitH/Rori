package durable

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"paro/internal/sentinel"
	"regexp"
	"strings"
	"time"

	"paro/internal/agents"
	"paro/internal/egress"
	"paro/internal/githubread"
	"paro/internal/mcp"
	"paro/internal/model"
	"paro/internal/reconcile"
	"paro/internal/state"
)

const (
	githubReadTimeout = 30 * time.Second
	mcpCallTimeout    = 60 * time.Second
	// reconcileWaitLimit bounds how long a job waits for AgentReconcile to
	// settle an operation. The operation continues there; Rori records the
	// outcome as unknown instead of guessing.
	reconcileWaitLimit = 45 * time.Minute
	maxMCPArguments    = 32 << 10
	maxListedTools     = 18 << 10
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

var paymentIntentPattern = regexp.MustCompile(`^pi_[A-Za-z0-9]{1,120}$`)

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
	case agents.ToolCreateTicket:
		var in struct {
			Title         string `json:"title"`
			Body          string `json:"body"`
			Reference     string `json:"reference"`
			Justification string `json:"justification"`
		}
		if strict(call.Arguments, &in) != nil {
			return none, "", false, refusef("arguments must be an object with title, body, reference and justification")
		}
		if a.Reconcile == nil {
			return none, "", false, refusef("verified actions are not enabled on this installation; an operator must connect AgentReconcile")
		}
		in.Title, in.Reference = strings.TrimSpace(in.Title), strings.TrimSpace(in.Reference)
		if in.Title == "" || len(in.Title) > 512 || len(in.Body) > 16000 || in.Reference == "" || len(in.Reference) > 128 {
			return none, "", false, refusef("title needs 1-512 bytes, body at most 16000 bytes and reference 1-128 bytes")
		}
		request := reconcile.Request{Provider: a.Reconcile.TicketProvider, OperationType: reconcile.TicketCreate, Payload: reconcile.Payload{CustomerReference: in.Reference, Title: in.Title, Body: in.Body}}
		return state.ExternalActionInput{Kind: state.ExternalReconcile, Target: request.Provider + "/" + request.OperationType, Summary: "Create ticket: " + in.Title, Request: encode(request)}, in.Justification, true, nil
	case agents.ToolRefundPayment:
		var in struct {
			PaymentIntent string `json:"payment_intent"`
			Amount        int64  `json:"amount"`
			Reason        string `json:"reason"`
			Justification string `json:"justification"`
		}
		if strict(call.Arguments, &in) != nil {
			return none, "", false, refusef("arguments must be an object with payment_intent, amount, reason and justification")
		}
		if a.Reconcile == nil {
			return none, "", false, refusef("verified actions are not enabled on this installation; an operator must connect AgentReconcile")
		}
		if !paymentIntentPattern.MatchString(in.PaymentIntent) || in.Amount < 1 || in.Amount > 99999999 ||
			(in.Reason != "" && in.Reason != "duplicate" && in.Reason != "fraudulent" && in.Reason != "requested_by_customer") {
			return none, "", false, refusef("payment_intent must be a pi_ id, amount 1-99999999 in the smallest currency unit, and reason empty, duplicate, fraudulent or requested_by_customer")
		}
		if strings.TrimSpace(in.Justification) == "" {
			return none, "", false, refusef("a refund needs a justification for the human who approves it")
		}
		request := reconcile.Request{Provider: "stripe", OperationType: reconcile.RefundCreate, Payload: reconcile.Payload{PaymentIntent: in.PaymentIntent, Amount: in.Amount, Reason: in.Reason}}
		return state.ExternalActionInput{Kind: state.ExternalReconcile, Target: "stripe/" + reconcile.RefundCreate, Summary: fmt.Sprintf("Refund %d (smallest unit) of %s", in.Amount, in.PaymentIntent), Request: encode(request)}, in.Justification, true, nil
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
	settle := func(status, externalID, detail string, evidence any) (map[string]any, bool, error) {
		// Losing this write after the provider answered leaves the action
		// dispatching, which the next delivery records as unknown.
		if err := a.Store.SettleExternalAction(context.WithoutCancel(ctx), runID, key, status, externalID, detail, evidence); err != nil {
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
			return settle("denied", "", "the human operator denied this action", nil)
		case "pending":
			if action.ApprovalCreatedAt == nil || time.Since(*action.ApprovalCreatedAt) <= approvalWaitLimit {
				return nil, false, nil
			}
			withdrawn, err := a.Store.ExpireAgentApproval(ctx, runID, key)
			if err != nil || !withdrawn {
				return nil, false, err
			}
			return settle("denied", "", "the approval was not decided within 24 hours", nil)
		}
	}
	first, err := a.Store.BeginExternalDispatch(ctx, runID, key)
	if errors.Is(err, state.ErrConflict) {
		return nil, false, nil // a decision or settlement won the race; the next look sees it
	}
	if err != nil {
		return nil, false, err
	}
	if action.Kind == state.ExternalReconcile {
		return a.advanceReconcile(ctx, runID, key, action, settle)
	}
	if !first {
		return settle("unknown", "", "an earlier attempt started this call and its answer was lost, so the tool may have run", nil)
	}
	var request struct {
		URL        string          `json:"url"`
		Tool       string          `json:"tool"`
		PinnedHash string          `json:"pinned_hash"`
		Arguments  json.RawMessage `json:"arguments"`
	}
	if json.Unmarshal(action.Request, &request) != nil || a.MCP == nil {
		return settle("failed", "", "the call could not be prepared, so nothing was sent", nil)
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
		return settle("failed", "", "the tool reported an error: "+truncate(result.Text, 1500), result)
	case err == nil:
		return settle("completed", "", "", result)
	case errors.Is(err, egress.ErrBlocked):
		return settle("failed", "", "the organization's network rules do not allow this server, so nothing was sent", nil)
	case errors.Is(err, mcp.ErrNotSent):
		return settle("failed", "", "nothing was sent: "+truncate(strings.TrimPrefix(err.Error(), mcp.ErrNotSent.Error()+": "), 500), nil)
	case errors.Is(err, mcp.ErrRejected):
		return settle("failed", "", "the server rejected the call without running the tool", nil)
	}
	return settle("unknown", "", "the call was sent but no answer arrived, so the tool may have run", nil)
}

func (a *Activities) advanceReconcile(ctx context.Context, runID, key string, action state.ExternalAction, settle func(string, string, string, any) (map[string]any, bool, error)) (map[string]any, bool, error) {
	var request reconcile.Request
	if json.Unmarshal(action.Request, &request) != nil || a.Reconcile == nil {
		return settle("failed", "", "the operation could not be prepared, so nothing was sent", nil)
	}
	expired := action.DispatchedAt != nil && time.Since(*action.DispatchedAt) > reconcileWaitLimit
	callCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var operation reconcile.Operation
	var err error
	if action.ExternalID != "" {
		operation, err = a.Reconcile.Get(callCtx, action.ExternalID)
	} else {
		// Registering is not executing, and repeating it under the same key
		// returns the same operation, so a redelivery cannot dispatch twice.
		request.IdempotencyKey = reconcile.Key(state.OrganizationID(ctx), key)
		request.WorkflowID, request.CorrelationID = "rori-run-"+safeIdentifier(runID), safeIdentifier(action.Ref)
		operation, err = a.Reconcile.Register(callCtx, request)
		if err == nil {
			err = a.Store.NoteExternalID(ctx, key, operation.ID)
		}
	}
	switch {
	case err != nil && action.ExternalID == "" && reconcile.Refused(err):
		return settle("failed", "", "the reconciliation service refused the operation, so nothing was sent: "+truncate(err.Error(), 300), nil)
	case err != nil && expired:
		return settle("unknown", action.ExternalID, "the reconciliation service could not be reached before the wait limit; inspect the operation there", nil)
	case err != nil:
		return nil, false, nil // unreachable for now; the operation, if registered, continues there
	}
	evidence := map[string]any{"operation_id": operation.ID, "state": operation.State, "attempts": operation.Attempts, "provider": request.Provider, "operation_type": request.OperationType}
	switch reconcile.Outcome(operation.State) {
	case "verified":
		observations, err := a.Reconcile.Observations(callCtx, operation.ID)
		if err != nil || len(observations) == 0 {
			return nil, false, nil // verified there; wait until the evidence can be read
		}
		latest := observations[len(observations)-1]
		entities := []string{}
		for _, entity := range latest.Evidence.Entities {
			entities = append(entities, entity.ID)
		}
		evidence["entities"], evidence["evidence_digest"], evidence["evidence_source"], evidence["verification_result"] = entities, latest.Digest, latest.Evidence.Source, latest.Verification
		return settle("verified", operation.ID, "", evidence)
	case "not_applied":
		return settle("not_applied", operation.ID, "the reconciliation service confirmed that the action was not applied", evidence)
	case "unknown":
		return settle("unknown", operation.ID, "the reconciliation service could not verify the outcome ("+operation.State+"); an operator must decide it there", evidence)
	}
	if expired {
		return settle("unknown", operation.ID, "the operation was still in progress at the wait limit; inspect it in the reconciliation service", evidence)
	}
	return nil, false, nil
}

var unsafeIdentifier = regexp.MustCompile(`[^A-Za-z0-9_.:-]`)

// safeIdentifier fits a Rori identifier into AgentReconcile's identifier rule.
func safeIdentifier(value string) string {
	value = unsafeIdentifier.ReplaceAllString(value, "-")
	if len(value) > 100 {
		value = value[:100]
	}
	return value
}

// externalOutput converts a settled action into the tool result. Only an
// answered MCP call and a verified operation are marked as observations.
func externalOutput(tool string, action state.ExternalAction) map[string]any {
	out := map[string]any{"tool": tool, "status": action.Status, "action_ref": action.Ref, "target": action.Target}
	if action.ApprovalRef != "" {
		out["approval_ref"] = action.ApprovalRef
	}
	if action.ExternalID != "" {
		out["operation_id"] = action.ExternalID
	}
	switch action.Status {
	case "completed":
		out["observation"], out["untrusted_content"], out["result"] = true, true, action.Evidence
	case "verified":
		out["observation"], out["evidence"] = true, action.Evidence
	case "unknown":
		out["error"] = action.Detail + ". Do not repeat this action. Report it as unverified with its action reference."
	default:
		out["error"] = action.Detail
	}
	return out
}
