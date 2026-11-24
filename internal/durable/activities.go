package durable

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"paro/internal/device"
	"paro/internal/domain"
	"paro/internal/githubread"
	"paro/internal/model"
	"paro/internal/providercontrol"
	"paro/internal/reconcile"
	"paro/internal/state"
	"paro/internal/steward"
	"paro/internal/webread"
)

// activityRepository is the typed persistence boundary used by Temporal
// activities. Workflow execution cannot select arbitrary tables or issue a
// generic record mutation.
type activityRepository interface {
	generationRepository
	routeRepository
	steward.Repository
	SpecialistJob(context.Context, string) (state.SpecialistJob, error)
	JobTranscript(context.Context, string, string) (state.JobTranscript, error)
	SetJobWaiting(context.Context, string, string, bool, string) error
	FailJob(context.Context, string, string, string) error
	EnsureContinuationJob(context.Context, string, string, string, string) (string, string, error)
	AgentDevices(context.Context) ([]state.AgentDevice, error)
	RequestAgentDeviceAction(context.Context, string, string, string, state.DeviceJobInput, string, bool) (state.AgentAction, error)
	Settings(context.Context) (state.OrganizationSettings, error)
	ToolPolicies(context.Context) (map[string]state.ToolPolicy, error)
	RecordFinding(context.Context, state.FindingInput) (bool, error)
	SecurityEvidence(context.Context) (map[string]any, error)
	ActiveFaults(context.Context) ([]state.Fault, error)
	AgentDeviceAction(context.Context, string) (state.AgentAction, error)
	MCPServers(context.Context) ([]state.MCPServer, error)
	RequestExternalAction(context.Context, string, string, string, state.ExternalActionInput, string, bool) (state.ExternalAction, error)
	ExternalAction(context.Context, string) (state.ExternalAction, error)
	BeginExternalDispatch(context.Context, string, string) (bool, error)
	NoteExternalID(context.Context, string, string) error
	SettleExternalAction(context.Context, string, string, string, string, string, any) error
	CancelDeviceJob(context.Context, string) error
	ExpireAgentApproval(context.Context, string, string) (bool, error)
	StartRun(context.Context, string) error
	Run(context.Context, string) (state.Run, error)
	ManagerInput(context.Context, state.Run, int) ([]json.RawMessage, error)
	Finish(context.Context, string, string, string, string) error
	EnsureJob(context.Context, string, string, string, string, state.Assignment) (string, error)
	CompleteJob(context.Context, string, string, domain.Report) error
	Job(context.Context, string) (json.RawMessage, error)
	JobResult(context.Context, string) (json.RawMessage, error)
	ToolOutput(context.Context, string, string) (string, error)
	SaveToolOutput(context.Context, string, string, string, string) error
	SearchJobs(context.Context, state.Filter) ([]json.RawMessage, error)
	SearchDecisions(context.Context, state.Filter) ([]json.RawMessage, error)
	Propose(context.Context, string, string, string, state.DecisionInput) (json.RawMessage, error)
	PrepareDeviceJob(context.Context, string) (device.JobSpec, error)
	DeviceJob(context.Context, string) (state.DeviceJob, error)
	CompleteDeviceJob(context.Context, device.SignedReceipt) error
	FailDeviceJob(context.Context, string, string, string) error
}

type Activities struct {
	Store activityRepository
	// Model builds a client for a provider::model route. ctx carries the
	// organization whose credentials and egress rules apply.
	Model           func(context.Context, string) (model.Client, error)
	ProviderControl providercontrol.Control
	// Steward configures model steward cycles run by this worker.
	Steward steward.Config
	// Web reads public pages for the web_fetch specialist tool. Nil leaves the
	// tool granted but answering that web reading is not enabled.
	Web *webread.Fetcher
	// GitHub reads repository facts for github_read. Nil answers that it is
	// not enabled.
	GitHub *githubread.Reader
	// MCP sends pinned MCP tool calls through the organization's egress
	// rules. Nil leaves mcp_call answering that it is not enabled.
	MCP *http.Client
	// Reconcile executes and verifies tickets and refunds. Nil leaves those
	// tools answering that verified actions are not enabled.
	Reconcile *reconcile.Client
}

func terminal(err error) error {
	return temporal.NewNonRetryableApplicationError(err.Error(), "terminal", err)
}
func classify(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, state.ErrCanceled) {
		return temporal.NewCanceledError("run canceled")
	}
	if errors.Is(err, state.ErrAttempts) || errors.Is(err, state.ErrInvalid) || errors.Is(err, state.ErrNotFound) || errors.Is(err, state.ErrConflict) {
		return terminal(err)
	}
	return err
}
func heartbeat(ctx context.Context) func() {
	done := make(chan struct{})
	go func() {
		tick := time.NewTicker(5 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-tick.C:
				activity.RecordHeartbeat(ctx)
			case <-ctx.Done():
				return
			case <-done:
				return
			}
		}
	}()
	return func() { close(done) }
}

// tenant binds the organization a workflow step belongs to. Steps of
// workflows started before tenancy (JarvisRunV1, DeviceJobV1) carry none, and
// every one of those belongs to the bootstrap organization; that is said
// explicitly so they keep working when the store refuses unbound calls. V2+
// workflows always carry one: their prepare step refuses an empty one.
func tenant(ctx context.Context, organizationID string) context.Context {
	if organizationID == "" {
		organizationID = state.BootstrapOrganizationID
	}
	return state.WithOrganization(ctx, organizationID)
}

// legacyTenant binds the bootstrap organization for a V1 activity that
// Temporal called directly, and keeps the organization a V2 wrapper bound.
func legacyTenant(ctx context.Context) context.Context {
	if state.OrganizationBound(ctx) {
		return ctx
	}
	return tenant(ctx, "")
}

func (a *Activities) PrepareRun(ctx context.Context, id string) (Limits, error) {
	ctx = legacyTenant(ctx)
	defer heartbeat(ctx)()
	if err := a.Store.StartRun(ctx, id); err != nil {
		return Limits{}, classify(err)
	}
	r, err := a.Store.Run(ctx, id)
	if err != nil {
		return Limits{}, classify(err)
	}
	return Limits{ManagerRounds: r.Config.ManagerRounds, MaxJobs: r.Config.MaxJobs, MaxTools: r.Config.MaxTools}, nil
}

func (a *Activities) PrepareRunV2(ctx context.Context, input RunInput) (Limits, error) {
	if input.OrganizationID == "" || input.RunID == "" {
		return Limits{}, terminal(state.ErrInvalid)
	}
	return a.PrepareRun(state.WithOrganization(ctx, input.OrganizationID), input.RunID)
}

func (a *Activities) PrepareDeviceJob(ctx context.Context, id string) (device.JobSpec, error) {
	ctx = legacyTenant(ctx)
	defer heartbeat(ctx)()
	spec, err := a.Store.PrepareDeviceJob(ctx, id)
	return spec, classify(err)
}

func (a *Activities) PrepareDeviceJobV2(ctx context.Context, input DeviceInput) (device.JobSpec, error) {
	if input.OrganizationID == "" || input.JobID == "" {
		return device.JobSpec{}, terminal(state.ErrInvalid)
	}
	return a.PrepareDeviceJob(state.WithOrganization(ctx, input.OrganizationID), input.JobID)
}

func (a *Activities) FinalizeDeviceJob(ctx context.Context, in DeviceFinishSpec) error {
	defer heartbeat(ctx)()
	ctx = tenant(ctx, in.OrganizationID)
	if in.Receipt != nil {
		return classify(a.Store.CompleteDeviceJob(ctx, *in.Receipt))
	}
	return classify(a.Store.FailDeviceJob(ctx, in.JobID, in.Status, in.Reason))
}

// WaitForHTTPDeviceJob keeps the remote agent protocol outside Temporal. The
// activity observes PostgreSQL while recording heartbeats; the workflow remains
// durable without exposing the Temporal frontend to a computer agent.
func (a *Activities) WaitForHTTPDeviceJob(ctx context.Context, id string) (string, error) {
	ctx = legacyTenant(ctx)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		activity.RecordHeartbeat(ctx, id)
		job, err := a.Store.DeviceJob(ctx, id)
		if err != nil {
			return "", classify(err)
		}
		switch job.Status {
		case "completed", "failed", "canceled":
			return job.Status, nil
		case "cancel_requested":
			return "", temporal.NewCanceledError("device job canceled")
		case "running":
			if job.StartedAt != nil && time.Since(*job.StartedAt) > time.Duration(job.TimeoutSeconds)*time.Second {
				if err = a.Store.FailDeviceJob(ctx, id, "failed", "device execution timed out"); err != nil {
					return "", classify(err)
				}
				return "failed", nil
			}
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-ticker.C:
		}
	}
}

func (a *Activities) WaitForHTTPDeviceJobV2(ctx context.Context, input DeviceInput) (string, error) {
	if input.OrganizationID == "" || input.JobID == "" {
		return "", terminal(state.ErrInvalid)
	}
	return a.WaitForHTTPDeviceJob(state.WithOrganization(ctx, input.OrganizationID), input.JobID)
}
func managerStep(round int) string     { return fmt.Sprintf("manager/%02d", round) }
func toolStep(round, index int) string { return fmt.Sprintf("tool/%02d/%02d", round, index) }

func managerEffort(configured string, round int) string {
	if configured == "max" && round >= 1 {
		return "medium"
	}
	return configured
}

func (a *Activities) Manager(ctx context.Context, in ManagerSpec) (ManagerResult, error) {
	return a.manager(ctx, in, a.generate, false)
}

// ManagerV3 is the executive turn of a resumable run: its generation may fail
// over to a fallback route, park on exhausted quota, and resume.
func (a *Activities) ManagerV3(ctx context.Context, in ManagerSpec) (ManagerResult, error) {
	return a.manager(ctx, in, a.generateResumable, true)
}

type generateFunc func(context.Context, state.Run, string, string, string, model.Request) (model.Response, error)

func (a *Activities) manager(ctx context.Context, in ManagerSpec, generate generateFunc, parallel bool) (ManagerResult, error) {
	defer heartbeat(ctx)()
	ctx = tenant(ctx, in.OrganizationID)
	var result ManagerResult
	r, err := a.Store.Run(ctx, in.RunID)
	if err != nil {
		return result, classify(err)
	}
	input, err := a.Store.ManagerInput(ctx, r, in.Round)
	if err != nil {
		return result, classify(err)
	}
	instructions := r.Config.Executive
	if r.ProjectID != nil {
		instructions += "\nCurrent project ID: " + *r.ProjectID
	}
	if r.ObjectiveID != nil {
		instructions += "\nCurrent objective ID: " + *r.ObjectiveID
	}
	req := model.Request{Instructions: instructions, Input: input, Tools: r.Config.Tools, ParallelToolCalls: parallel}
	if effort := managerEffort(r.Config.ReasoningEffort, in.Round); effort != r.Config.ReasoningEffort {
		// Synthesis rounds absorb multiple structured specialist reports.
		// Keep the hard-run model, but reserve the fixed provider window for
		// emitting the decision package rather than additional hidden work.
		req.ReasoningEffort = effort
	}
	if in.Final {
		req.Tools = nil
		req.Instructions += "\nTool budget exhausted. Synthesize saved results now and disclose incomplete work."
	}
	response, err := generate(ctx, r, managerStep(in.Round), "jarvis", "", req)
	if err != nil {
		return result, err
	}
	text, calls, err := response.Parse()
	if err != nil {
		return result, terminal(err)
	}
	if len(calls) == 0 {
		if text == "" {
			return result, terminal(errors.New("empty executive answer"))
		}
		result.Final = true
		return result, nil
	}
	for i, c := range calls {
		result.Calls = append(result.Calls, CallRef{ID: c.ID, Name: c.Name, Index: i})
	}
	return result, nil
}
func (a *Activities) call(ctx context.Context, runID string, round, index int) (model.Call, error) {
	g, err := a.Store.Generation(ctx, runID, managerStep(round))
	if err != nil {
		return model.Call{}, err
	}
	if g.Response == nil {
		return model.Call{}, state.ErrNotFound
	}
	_, calls, err := g.Response.Parse()
	if err != nil {
		return model.Call{}, err
	}
	if index < 0 || index >= len(calls) {
		return model.Call{}, state.ErrInvalid
	}
	return calls[index], nil
}
func strict(text string, v any) error {
	d := json.NewDecoder(strings.NewReader(text))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("expected one JSON value")
	}
	return nil
}
func (a *Activities) Work(ctx context.Context, in WorkSpec) (WorkResult, error) {
	defer heartbeat(ctx)()
	ctx = tenant(ctx, in.OrganizationID)
	var result WorkResult
	r, err := a.Store.Run(ctx, in.RunID)
	if err != nil {
		return result, classify(err)
	}
	step := toolStep(in.Round, in.Index) + "/work"
	var assignment state.Assignment
	if in.ParentJobID != "" {
		step = toolStep(in.Round, in.Index) + "/review"
		job, err := a.Store.Job(ctx, in.ParentJobID)
		if err != nil {
			return result, classify(err)
		}
		report, err := a.Store.JobResult(ctx, in.ParentJobID)
		if err != nil {
			return result, classify(err)
		}
		assignment = state.Assignment{Objective: "Review the original assignment and exact result against its success criteria.", Context: string(encode(map[string]any{"job": job, "result": report})), SuccessCriteria: []string{"Identify unsupported claims and unmet criteria", "Explain risks and concrete corrections"}}
	} else {
		call, err := a.call(ctx, in.RunID, in.Round, in.Index)
		if err != nil {
			return result, classify(err)
		}
		if err = strict(call.Arguments, &assignment); err != nil {
			return WorkResult{ToolError: "invalid job arguments: " + err.Error()}, nil
		}
	}
	jobID, err := a.Store.EnsureJob(ctx, in.RunID, step, in.Role, in.ParentJobID, assignment)
	if errors.Is(err, state.ErrInvalid) || errors.Is(err, state.ErrNotFound) {
		return WorkResult{ToolError: err.Error()}, nil
	}
	if err != nil {
		return result, classify(err)
	}
	result.JobID = jobID
	job, err := a.Store.Job(ctx, jobID)
	if err != nil {
		return result, classify(err)
	}
	req := model.Request{Instructions: r.Config.Specialists[in.Role], Input: []json.RawMessage{model.Message("user", string(job))}, ProviderTools: append([]string(nil), r.Config.RoleTools[in.Role]...), Format: r.Config.ReportFormat}
	response, err := a.generate(ctx, r, step, in.Role, jobID, req)
	if err != nil {
		return result, err
	}
	report, err := parseSpecialistResponse(response)
	if err != nil {
		return result, terminal(err)
	}
	if err = a.Store.CompleteJob(ctx, in.RunID, jobID, report); err != nil {
		return result, classify(err)
	}
	return result, nil
}
func encode(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func (a *Activities) Tool(ctx context.Context, in ToolSpec) error {
	defer heartbeat(ctx)()
	ctx = tenant(ctx, in.OrganizationID)
	step := toolStep(in.Round, in.Index)
	if _, err := a.Store.ToolOutput(ctx, in.RunID, step); err == nil {
		return nil
	} else if !errors.Is(err, state.ErrNotFound) {
		return classify(err)
	}
	var output any
	if in.Error != "" {
		output = map[string]string{"error": in.Error}
	} else if in.JobID != "" {
		report, err := a.Store.JobResult(ctx, in.JobID)
		if err != nil {
			return classify(err)
		}
		v := map[string]any{"work": report}
		if in.ReviewError != "" {
			v["review_error"] = in.ReviewError
		}
		if in.ReviewID != "" {
			review, err := a.Store.JobResult(ctx, in.ReviewID)
			if err != nil {
				return classify(err)
			}
			v["review"] = review
		}
		output = v
	} else {
		call, err := a.call(ctx, in.RunID, in.Round, in.Index)
		if err != nil {
			return classify(err)
		}
		output, err = a.memory(ctx, in.RunID, step, call)
		if err != nil {
			if errors.Is(err, state.ErrInvalid) || errors.Is(err, state.ErrNotFound) || errors.Is(err, state.ErrConflict) {
				output = map[string]string{"error": err.Error()}
			} else {
				return classify(err)
			}
		}
	}
	return classify(a.Store.SaveToolOutput(ctx, in.RunID, step, in.CallID, string(encode(output))))
}
func (a *Activities) memory(ctx context.Context, runID, step string, call model.Call) (any, error) {
	switch call.Name {
	case "get_job":
		var in struct {
			ID string `json:"id"`
		}
		if err := strict(call.Arguments, &in); err != nil {
			return nil, state.ErrInvalid
		}
		job, err := a.Store.Job(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		var ref struct {
			ID string `json:"id"`
		}
		if err = json.Unmarshal(job, &ref); err != nil {
			return nil, err
		}
		result, err := a.Store.JobResult(ctx, ref.ID)
		if errors.Is(err, state.ErrNotFound) {
			return map[string]any{"job": job}, nil
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"job": job, "result": result}, nil
	case "search_jobs", "search_decisions":
		var in struct {
			ProjectID string `json:"project_id"`
			Status    string `json:"status"`
			Query     string `json:"query"`
		}
		if err := strict(call.Arguments, &in); err != nil {
			return nil, state.ErrInvalid
		}
		filter := state.Filter{ProjectID: in.ProjectID, Status: in.Status, Query: in.Query, Limit: 20}
		if call.Name == "search_decisions" {
			return a.Store.SearchDecisions(ctx, filter)
		}
		return a.Store.SearchJobs(ctx, filter)
	case "search_alien_handoffs":
		var in struct {
			ProjectID string `json:"project_id"`
		}
		if err := strict(call.Arguments, &in); err != nil {
			return nil, state.ErrInvalid
		}
		if in.ProjectID == "" {
			r, err := a.Store.Run(ctx, runID)
			if err != nil {
				return nil, err
			}
			if r.ProjectID != nil {
				in.ProjectID = *r.ProjectID
			}
		}
		repository, ok := a.Store.(interface {
			AlienHandoffs(context.Context, string) ([]json.RawMessage, error)
		})
		if !ok {
			return nil, fmt.Errorf("%w: Alien handoff repository unavailable", state.ErrInvalid)
		}
		return repository.AlienHandoffs(ctx, in.ProjectID)
	case "propose_decision":
		var in state.DecisionInput
		if err := strict(call.Arguments, &in); err != nil {
			return nil, state.ErrInvalid
		}
		r, err := a.Store.Run(ctx, runID)
		if err != nil {
			return nil, err
		}
		if in.ProjectID == "" && r.ProjectID != nil {
			in.ProjectID = *r.ProjectID
		}
		return a.Store.Propose(ctx, runID, runID+"/"+step, "jarvis", in)
	default:
		return nil, fmt.Errorf("%w: tool is not available", state.ErrInvalid)
	}
}
func (a *Activities) Finalize(ctx context.Context, in FinishSpec) error {
	defer heartbeat(ctx)()
	ctx = tenant(ctx, in.OrganizationID)
	answer := ""
	if in.Status == "completed" {
		g, err := a.Store.Generation(ctx, in.RunID, managerStep(in.FinalRound))
		if err != nil {
			return classify(err)
		}
		if g.Response == nil {
			return terminal(errors.New("final response missing"))
		}
		var errParse error
		answer, _, errParse = g.Response.Parse()
		if errParse != nil {
			return terminal(errParse)
		}
	}
	return classify(a.Store.Finish(ctx, in.RunID, in.Status, answer, in.Reason))
}
