package durable

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/agents"
	"github.com/OlegGitH/Rori/internal/domain"
	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/model"
	"github.com/OlegGitH/Rori/internal/sentinel"
	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/webread"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
)

// A specialist job is a loop of turns. Every turn is one generation saved
// under a deterministic step; every tool call is saved under a step derived
// from its turn. The model input of a turn is rebuilt from those saved
// records, so a job continues from its last checkpoint on any worker after a
// crash, a parked provider, or a long approval wait.
const (
	maxTurnVariants              = 3
	maxCallsPerTurn              = 6
	maxSpecialistTranscriptBytes = 96 << 10
	maxTranscriptToolOutputBytes = 24 << 10
	agentReadDefaultBytes        = 32 << 10
	agentReadMaxBytes            = 64 << 10
	approvalWaitLimit            = 24 * time.Hour
	nudgeMessage                 = "Continue the job. When the objective is complete or cannot progress further, call submit_report with the structured report."
	checkpointInstructions       = `You maintain the working memory of a specialist job whose transcript is
being compacted. Write a checkpoint that lets the job continue without the
omitted transcript: progress against each success criterion, every established
fact with the tool call, device job, or record ID that supports it, failed or
denied actions, open questions, and the next planned steps. Do not invent
results or add new analysis. Plain text, at most 1200 words.`
)

type JobSpec struct {
	OrganizationID string
	RunID          string
	Round, Index   int
	Role           string
	ParentJobID    string
	Resume         bool
}

type JobStart struct {
	JobID, Ref, Role, ToolError string
	MaxTurns                    int
}

type TurnSpec struct {
	OrganizationID string
	RunID, JobID   string
	Turn           int
	Final          bool
}

// TurnResult names the saved generation of a turn and how many of its calls
// the workflow must execute before the next turn.
type TurnResult struct {
	Done  bool
	Step  string
	Calls int
}

type CallSpec struct {
	OrganizationID     string
	RunID, JobID, Step string
	Index              int
}

type CallResult struct{ Pending bool }

type JobFailure struct {
	OrganizationID       string
	RunID, JobID, Reason string
}

type ProviderWait struct {
	OrganizationID string
	RunID, Step    string
}

func turnStep(jobStep string, turn, variant int) string {
	return withVariant(fmt.Sprintf("%s/t%02d", jobStep, turn), variant)
}
func checkpointStep(jobStep string, turn, variant int) string {
	return withVariant(fmt.Sprintf("%s/k%02d", jobStep, turn), variant)
}
func callStep(turnStep string, index int) string { return fmt.Sprintf("%s/call%02d", turnStep, index) }
func withVariant(step string, variant int) string {
	if variant == 0 {
		return step
	}
	return fmt.Sprintf("%sv%d", step, variant)
}

// deviceActionKey is the idempotency key of a specialist's device action. A
// redelivered call observes the device job or approval created before.
func deviceActionKey(runID, step string) string { return "jarvis/" + runID + "/" + step }

func (a *Activities) StartSpecialistJob(ctx context.Context, in JobSpec) (JobStart, error) {
	defer heartbeat(ctx)()
	ctx = tenant(ctx, in.OrganizationID)
	r, err := a.Store.Run(ctx, in.RunID)
	if err != nil {
		return JobStart{}, classify(err)
	}
	step := toolStep(in.Round, in.Index) + "/work"
	var jobID string
	switch {
	case in.ParentJobID != "":
		step = toolStep(in.Round, in.Index) + "/review"
		job, err := a.Store.Job(ctx, in.ParentJobID)
		if err != nil {
			return JobStart{}, classify(err)
		}
		report, err := a.Store.JobResult(ctx, in.ParentJobID)
		if err != nil {
			return JobStart{}, classify(err)
		}
		assignment := state.Assignment{Objective: "Review the original assignment and exact result against its success criteria.", Context: string(encode(map[string]any{"job": job, "result": report})), SuccessCriteria: []string{"Identify unsupported claims and unmet criteria", "Explain risks and concrete corrections"}}
		jobID, err = a.Store.EnsureJob(ctx, in.RunID, step, string(domain.Critic), in.ParentJobID, assignment)
	case in.Resume:
		call, callErr := a.call(ctx, in.RunID, in.Round, in.Index)
		if callErr != nil {
			return JobStart{}, classify(callErr)
		}
		var args struct {
			JobID    string `json:"job_id"`
			Guidance string `json:"guidance"`
		}
		if err = strict(call.Arguments, &args); err != nil {
			return JobStart{ToolError: "invalid resume_job arguments: " + err.Error()}, nil
		}
		jobID, _, err = a.Store.EnsureContinuationJob(ctx, in.RunID, step, args.JobID, args.Guidance)
	default:
		call, callErr := a.call(ctx, in.RunID, in.Round, in.Index)
		if callErr != nil {
			return JobStart{}, classify(callErr)
		}
		var assignment state.Assignment
		if err = strict(call.Arguments, &assignment); err != nil {
			return JobStart{ToolError: "invalid job arguments: " + err.Error()}, nil
		}
		jobID, err = a.Store.EnsureJob(ctx, in.RunID, step, in.Role, "", assignment)
	}
	if errors.Is(err, state.ErrInvalid) || errors.Is(err, state.ErrNotFound) || (in.Resume && errors.Is(err, state.ErrConflict)) {
		// A concurrent resume_job of the same job loses the uniqueness race.
		return JobStart{ToolError: err.Error()}, nil
	}
	if err != nil {
		return JobStart{}, classify(err)
	}
	job, err := a.Store.SpecialistJob(ctx, jobID)
	if err != nil {
		return JobStart{}, classify(err)
	}
	turns := r.Config.SpecialistTurns
	if turns <= 0 {
		turns = defaultSpecialistTurns
	}
	return JobStart{JobID: job.ID, Ref: job.Ref, Role: job.Role, MaxTurns: turns}, nil
}

func (a *Activities) SpecialistTurn(ctx context.Context, in TurnSpec) (TurnResult, error) {
	defer heartbeat(ctx)()
	ctx = tenant(ctx, in.OrganizationID)
	r, err := a.Store.Run(ctx, in.RunID)
	if err != nil {
		return TurnResult{}, classify(err)
	}
	job, err := a.Store.SpecialistJob(ctx, in.JobID)
	if err != nil {
		return TurnResult{}, classify(err)
	}
	switch job.Status {
	case "completed":
		return TurnResult{Done: true}, nil
	case "failed", "canceled":
		return TurnResult{}, terminal(fmt.Errorf("job is %s", job.Status))
	}
	base, err := a.specialistBase(ctx, job)
	if err != nil {
		return TurnResult{}, classify(err)
	}
	tools := r.Config.SpecialistTools[job.Role]
	for variant := 0; variant < maxTurnVariants; variant++ {
		step := turnStep(job.Step, in.Turn, variant)
		transcript, err := a.Store.JobTranscript(ctx, r.ID, job.Step)
		if err != nil {
			return TurnResult{}, classify(err)
		}
		if g, ok := transcript.Generations[step]; ok && g.Status == "failed" && strings.HasPrefix(g.Error, limitReasonPrefix) {
			continue
		}
		input, err := a.specialistInput(ctx, r, job, transcript, base, in.Turn, variant)
		if isLimit(err) {
			continue
		}
		if err != nil {
			return TurnResult{}, err
		}
		req := model.Request{Instructions: r.Config.Specialists[job.Role], Input: input, ProviderTools: append([]string(nil), r.Config.RoleTools[job.Role]...)}
		if len(tools) > 0 {
			req.Tools, req.ParallelToolCalls = tools, true
			if in.Final {
				req.Tools = onlyTool(tools, agents.SubmitReport)
				req.Instructions += "\nThis is the final turn of the job. Call submit_report now and disclose unmet criteria."
			}
		} else if format := r.Config.RoleFormats[job.Role]; format != nil {
			req.Format = format
		} else {
			req.Format = r.Config.ReportFormat
		}
		if variant > 0 {
			req.Instructions += "\nA previous attempt of this turn exceeded a model size limit. Keep the response concise."
		}
		response, err := a.generateResumable(ctx, r, step, job.Role, job.ID, req)
		if isLimit(err) {
			continue
		}
		if err != nil {
			return TurnResult{}, err
		}
		return a.finishTurn(ctx, r, job, step, response, len(tools) > 0, in.Final)
	}
	return TurnResult{}, terminal(errors.New("specialist turn exceeds the model limits after context compaction"))
}

// finishTurn completes the job when the turn carries a valid report and
// otherwise returns the calls the workflow must execute.
func (a *Activities) finishTurn(ctx context.Context, r state.Run, job state.SpecialistJob, step string, response model.Response, toolMode, final bool) (TurnResult, error) {
	text, calls, err := response.Parse()
	if err != nil {
		return TurnResult{}, terminal(err)
	}
	if !toolMode {
		report, err := parseSpecialistResponse(response)
		if err != nil {
			return TurnResult{}, terminal(err)
		}
		return TurnResult{Done: true}, classify(a.Store.CompleteJob(ctx, r.ID, job.ID, report))
	}
	var report *domain.Report
	for _, call := range calls {
		if call.Name == agents.SubmitReport {
			if parsed, err := parseReport(call.Arguments); err == nil {
				report = &parsed
			}
			break
		}
	}
	if report == nil && len(calls) == 0 && text != "" {
		if parsed, err := parseReport(text); err == nil {
			report = &parsed
		}
	}
	if report != nil {
		return TurnResult{Done: true}, classify(a.Store.CompleteJob(ctx, r.ID, job.ID, *report))
	}
	if final {
		return TurnResult{}, terminal(errors.New("specialist did not submit a valid report within its turn budget"))
	}
	return TurnResult{Step: step, Calls: len(calls)}, nil
}

func parseReport(arguments string) (domain.Report, error) {
	var report domain.Report
	if err := strict(arguments, &report); err != nil {
		return report, fmt.Errorf("invalid specialist report: %w", err)
	}
	if err := report.Validate(); err != nil {
		return report, fmt.Errorf("invalid specialist report: %w", err)
	}
	return report, nil
}

func onlyTool(tools []model.Tool, name string) []model.Tool {
	for _, tool := range tools {
		if tool.Name == name {
			return []model.Tool{tool}
		}
	}
	return nil
}

func isLimit(err error) bool {
	var applicationErr *temporal.ApplicationError
	return errors.As(err, &applicationErr) && applicationErr.Type() == LimitErrorType
}

// specialistBase is the stable opening of every turn: the assignment record
// and, for a continuation, the saved progress of the job it resumes.
func (a *Activities) specialistBase(ctx context.Context, job state.SpecialistJob) ([]json.RawMessage, error) {
	var record map[string]any
	if err := json.Unmarshal(job.Record, &record); err != nil {
		return nil, err
	}
	// Volatile lifecycle fields would make otherwise identical prefixes differ.
	for _, key := range []string{"status", "error", "updated_at", "organization_id", "number"} {
		delete(record, key)
	}
	base := []json.RawMessage{model.Message("user", string(encode(record)))}
	if job.ResumesJobID != nil {
		digest, ref, err := a.progressDigest(ctx, *job.ResumesJobID, 0)
		if err != nil {
			return nil, err
		}
		base = append(base, model.Message("user", "This job continues failed job "+ref+". Its saved progress follows. Build on it and do not repeat completed tool calls unless their results may be stale.\n"+digest))
	}
	return base, nil
}

// progressDigest summarizes a failed job from its saved records without a
// model call: its latest checkpoint, its tool calls with bounded results, and
// the digest of the job it continued.
func (a *Activities) progressDigest(ctx context.Context, jobID string, depth int) (string, string, error) {
	job, err := a.Store.SpecialistJob(ctx, jobID)
	if err != nil {
		return "", "", err
	}
	transcript, err := a.Store.JobTranscript(ctx, job.RunID, job.Step)
	if err != nil {
		return "", "", err
	}
	digest := map[string]any{"job": job.Ref, "error": job.Error}
	if _, summary, ok := latestCheckpoint(transcript, job.Step, 1<<10); ok {
		digest["checkpoint"] = summary
	}
	results := []map[string]any{}
	for turn := 0; ; turn++ {
		step, g, ok := effectiveTurn(transcript, job.Step, turn)
		if !ok {
			break
		}
		_, calls, err := g.Response.Parse()
		if err != nil {
			return "", "", err
		}
		for i, call := range calls {
			if output, saved := transcript.ToolOutputs[callStep(step, i)]; saved && call.Name != agents.SubmitReport {
				results = append(results, map[string]any{"tool": call.Name, "arguments": call.Arguments, "result": truncate(output, 2048)})
			}
		}
	}
	if len(results) > 24 {
		results = results[len(results)-24:]
	}
	digest["tool_results"] = results
	if job.ResumesJobID != nil && depth < 2 {
		earlier, _, err := a.progressDigest(ctx, *job.ResumesJobID, depth+1)
		if err != nil {
			return "", "", err
		}
		digest["earlier_progress"] = truncate(earlier, 12<<10)
	}
	return string(encode(digest)), job.Ref, nil
}

// effectiveTurn returns the completed generation of a turn, preferring the
// newest variant created after a limit failure.
func effectiveTurn(transcript state.JobTranscript, jobStep string, turn int) (string, state.Generation, bool) {
	for variant := maxTurnVariants - 1; variant >= 0; variant-- {
		step := turnStep(jobStep, turn, variant)
		if g, ok := transcript.Generations[step]; ok && g.Response != nil {
			return step, g, true
		}
	}
	return "", state.Generation{}, false
}

// latestCheckpoint returns the newest completed context checkpoint at or
// before turn. A checkpoint at turn c summarizes turns before c.
func latestCheckpoint(transcript state.JobTranscript, jobStep string, turn int) (int, string, bool) {
	for covered := turn; covered >= 1; covered-- {
		for variant := maxTurnVariants - 1; variant >= 0; variant-- {
			g, ok := transcript.Generations[checkpointStep(jobStep, covered, variant)]
			if !ok || g.Response == nil {
				continue
			}
			if text, _, err := g.Response.Parse(); err == nil && text != "" {
				return covered, text, true
			}
		}
	}
	return 0, "", false
}

// turnItems replays one saved turn: its output without reasoning, followed by
// the saved result of each call, or a nudge when the turn made no call.
func turnItems(transcript state.JobTranscript, step string, g state.Generation) ([]json.RawMessage, error) {
	items := model.WithoutReasoning(g.Response.Output)
	_, calls, err := g.Response.Parse()
	if err != nil {
		return nil, err
	}
	for i, call := range calls {
		output, ok := transcript.ToolOutputs[callStep(step, i)]
		if !ok {
			output = `{"error":"no result was recorded for this call"}`
		}
		items = append(items, model.ToolOutput(call.ID, truncate(output, maxTranscriptToolOutputBytes)))
	}
	if len(calls) == 0 {
		items = append(items, model.Message("user", nudgeMessage))
	}
	return items, nil
}

func transcriptBytes(items []json.RawMessage) int {
	total := 0
	for _, item := range items {
		total += len(item)
	}
	return total
}

// specialistInput rebuilds the model input of a turn from saved records. When
// the replayed transcript exceeds its budget, or a previous variant of the
// turn exceeded a model limit, it first saves a context checkpoint and
// continues from that checkpoint instead of the full transcript.
func (a *Activities) specialistInput(ctx context.Context, r state.Run, job state.SpecialistJob, transcript state.JobTranscript, base []json.RawMessage, turn, variant int) ([]json.RawMessage, error) {
	start := 0
	prefix := append([]json.RawMessage(nil), base...)
	if covered, summary, ok := latestCheckpoint(transcript, job.Step, turn); ok {
		start = covered
		prefix = append(prefix, checkpointMessage(covered, summary))
	}
	var turns []json.RawMessage
	for t := start; t < turn; t++ {
		step, g, ok := effectiveTurn(transcript, job.Step, t)
		if !ok {
			return nil, terminal(fmt.Errorf("saved turn %d of job %s is missing", t, job.Ref))
		}
		items, err := turnItems(transcript, step, g)
		if err != nil {
			return nil, terminal(err)
		}
		turns = append(turns, items...)
	}
	if turn == start || (transcriptBytes(turns) <= maxSpecialistTranscriptBytes && variant == 0) {
		return append(prefix, turns...), nil
	}
	request := model.Request{Instructions: checkpointInstructions, Input: append(append(prefix, shrinkItems(turns, 4<<10)...), model.Message("user", "Write the checkpoint now."))}
	response, err := a.generateResumable(ctx, r, checkpointStep(job.Step, turn, variant), job.Role, job.ID, request)
	if err != nil {
		return nil, err
	}
	summary, _, err := response.Parse()
	if err != nil || summary == "" {
		return nil, terminal(errors.New("context checkpoint is empty"))
	}
	return append(append([]json.RawMessage(nil), base...), checkpointMessage(turn, summary)), nil
}

func checkpointMessage(covered int, summary string) json.RawMessage {
	return model.Message("user", fmt.Sprintf("Checkpoint of this job's progress through turn %d. The full transcript is saved; continue from this checkpoint.\n%s", covered, summary))
}

// shrinkItems bounds the text of each transcript item for a checkpoint
// request; the complete records stay in PostgreSQL.
func shrinkItems(items []json.RawMessage, limit int) []json.RawMessage {
	result := make([]json.RawMessage, 0, len(items))
	for _, raw := range items {
		if len(raw) <= limit {
			result = append(result, raw)
			continue
		}
		var item map[string]any
		if json.Unmarshal(raw, &item) != nil {
			continue
		}
		for _, key := range []string{"output", "content", "arguments"} {
			if text, ok := item[key].(string); ok {
				item[key] = truncate(text, limit)
			}
		}
		if parts, ok := item["content"].([]any); ok {
			for _, part := range parts {
				if block, ok := part.(map[string]any); ok {
					if text, ok := block["text"].(string); ok {
						block["text"] = truncate(text, limit)
					}
				}
			}
		}
		result = append(result, encode(item))
	}
	return result
}

func truncate(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return text[:limit] + " [truncated; the full record is saved]"
}

func (a *Activities) generateResumable(ctx context.Context, run state.Run, step, role, jobID string, request model.Request) (model.Response, error) {
	runtime := generationRuntime{
		repository: a.Store,
		model:      a.Model,
		control:    a.ProviderControl,
		now:        func() time.Time { return time.Now().UTC() },
		timeout:    generationTimeout,
		routes:     a.Store,
		faults:     a.Store.ActiveFaults,
	}
	return runtime.execute(ctx, run, step, role, jobID, request)
}

// turnCall reads call index of a saved turn generation.
func (a *Activities) turnCall(ctx context.Context, runID, step string, index int) (model.Call, error) {
	g, err := a.Store.Generation(ctx, runID, step)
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

// SpecialistTool executes one call of a saved turn exactly once. Memory reads
// complete immediately; device actions are submitted under a deterministic
// key and return Pending until AwaitSpecialistTool observes their outcome.
func (a *Activities) SpecialistTool(ctx context.Context, in CallSpec) (CallResult, error) {
	defer heartbeat(ctx)()
	ctx = tenant(ctx, in.OrganizationID)
	step := callStep(in.Step, in.Index)
	if _, err := a.Store.ToolOutput(ctx, in.RunID, step); err == nil {
		return CallResult{}, nil
	} else if !errors.Is(err, state.ErrNotFound) {
		return CallResult{}, classify(err)
	}
	r, err := a.Store.Run(ctx, in.RunID)
	if err != nil {
		return CallResult{}, classify(err)
	}
	job, err := a.Store.SpecialistJob(ctx, in.JobID)
	if err != nil {
		return CallResult{}, classify(err)
	}
	call, err := a.turnCall(ctx, in.RunID, in.Step, in.Index)
	if err != nil {
		return CallResult{}, classify(err)
	}
	save := func(output any) (CallResult, error) {
		guarded, err := a.guard(ctx, in.RunID, job, step, call.Name, string(encode(output)))
		if err != nil {
			return CallResult{}, classify(err)
		}
		return CallResult{}, classify(a.Store.SaveToolOutput(ctx, in.RunID, step, call.ID, guarded))
	}
	granted := slices.ContainsFunc(r.Config.SpecialistTools[job.Role], func(tool model.Tool) bool { return tool.Name == call.Name })
	policies, err := a.Store.ToolPolicies(ctx)
	if err != nil {
		return CallResult{}, classify(err)
	}
	policy := policies[call.Name]
	switch {
	case policy.Mode == "disabled":
		return save(map[string]string{"error": "this tool is disabled by the organization's tool policy"})
	case in.Index >= maxCallsPerTurn:
		return save(map[string]string{"error": fmt.Sprintf("only %d calls are executed per turn; repeat this call in the next turn", maxCallsPerTurn)})
	case !granted:
		return save(map[string]string{"error": "tool is not granted to this job"})
	case call.Name == agents.SubmitReport:
		_, reportErr := parseReport(call.Arguments)
		if reportErr == nil {
			reportErr = errors.New("submit_report must be the only call of its turn")
		}
		return save(map[string]string{"error": reportErr.Error()})
	case call.Name == agents.ToolWebFetch:
		return save(a.webFetch(ctx, call, policy.Mode))
	case call.Name == agents.ToolGitHubRead:
		return save(a.githubRead(ctx, call, policy.Mode))
	case call.Name == agents.ToolSecurityEvidence:
		evidence, err := a.Store.SecurityEvidence(ctx)
		if err != nil {
			return CallResult{}, classify(err)
		}
		return save(evidence)
	case call.Name == agents.ToolMCPList:
		tools, err := a.mcpTools(ctx, policies)
		if err != nil {
			return CallResult{}, classify(err)
		}
		return save(tools)
	case agents.ExternalActions[call.Name]:
		key := deviceActionKey(in.RunID, step)
		action, err := a.requestExternal(ctx, in.RunID, job.Ref, key, call, policies)
		var refusal toolRefusal
		if errors.As(err, &refusal) || errors.Is(err, state.ErrInvalid) || errors.Is(err, state.ErrConflict) {
			return save(map[string]string{"error": err.Error()})
		}
		if err != nil {
			return CallResult{}, classify(err)
		}
		output, done, err := a.advanceExternal(ctx, in.RunID, key, call.Name, action)
		if err != nil {
			return CallResult{}, classify(err)
		}
		if done {
			return save(output)
		}
		detail := "waiting for " + action.Target
		if action.ApprovalStatus == "pending" {
			detail = "waiting for approval " + action.ApprovalRef
		}
		return CallResult{Pending: true}, classify(a.Store.SetJobWaiting(ctx, in.RunID, in.JobID, true, detail))
	case call.Name == agents.ToolListDevices:
		devices, err := a.Store.AgentDevices(ctx)
		if err != nil {
			return CallResult{}, classify(err)
		}
		return save(map[string]any{"devices": devices})
	case agents.DeviceActions[call.Name] != "":
		input, justification, err := deviceInput(call)
		if err != nil {
			return save(map[string]string{"error": err.Error()})
		}
		action, err := a.Store.RequestAgentDeviceAction(ctx, in.RunID, job.Ref, deviceActionKey(in.RunID, step), input, justification, policy.Mode == "approval")
		if errors.Is(err, state.ErrInvalid) || errors.Is(err, state.ErrNotFound) || errors.Is(err, state.ErrConflict) {
			return save(map[string]string{"error": err.Error()})
		}
		if err != nil {
			return CallResult{}, classify(err)
		}
		if output, done, err := a.settleAction(ctx, in.RunID, deviceActionKey(in.RunID, step), call.Name, action); err != nil || done {
			if err != nil {
				return CallResult{}, classify(err)
			}
			return save(output)
		}
		detail := "waiting for device job"
		if action.ApprovalID != "" && action.DeviceJob == nil {
			detail = "waiting for approval " + action.ApprovalRef
		}
		return CallResult{Pending: true}, classify(a.Store.SetJobWaiting(ctx, in.RunID, in.JobID, true, detail))
	default:
		output, err := a.memory(ctx, in.RunID, step, call)
		if errors.Is(err, state.ErrInvalid) || errors.Is(err, state.ErrNotFound) || errors.Is(err, state.ErrConflict) {
			output = map[string]string{"error": err.Error()}
		} else if err != nil {
			return CallResult{}, classify(err)
		}
		return save(output)
	}
}

const webFetchTimeout = 20 * time.Second

// webFetch reads one page for a specialist. Every failure becomes a tool
// result, because a page that cannot be read is an observation for the model,
// not a reason to fail the job. A repeated read after a crash is harmless.
func (a *Activities) webFetch(ctx context.Context, call model.Call, mode string) map[string]any {
	var input struct {
		URL string `json:"url"`
	}
	switch {
	case json.Unmarshal([]byte(call.Arguments), &input) != nil:
		return map[string]any{"error": "arguments must be an object with a url string"}
	case a.Web == nil:
		return map[string]any{"error": "web reading is not enabled on this installation"}
	case mode == "approval":
		return map[string]any{"error": "web_fetch cannot wait for an approval; an administrator must set its tool policy to enabled or disabled"}
	}
	ctx, cancel := context.WithTimeout(ctx, webFetchTimeout)
	defer cancel()
	page, err := a.Web.Fetch(ctx, input.URL)
	switch {
	case err == nil:
		return map[string]any{"status": "completed", "observation": true, "untrusted_content": true, "page": page}
	case errors.Is(err, webread.ErrRefused):
		return map[string]any{"status": "refused", "error": strings.TrimPrefix(err.Error(), webread.ErrRefused.Error()+": "), "url": input.URL}
	case errors.Is(err, egress.ErrBlocked):
		return map[string]any{"status": "refused", "error": "the organization's network rules do not allow this host", "url": input.URL}
	case errors.Is(err, context.DeadlineExceeded):
		return map[string]any{"status": "failed", "error": "the page did not answer in time", "url": input.URL}
	}
	return map[string]any{"status": "failed", "error": "the page could not be retrieved", "url": input.URL}
}

// AwaitSpecialistTool observes a pending device or external action until it
// completes, fails, is denied, or its approval expires. It holds no state of its own, so
// a redelivery on another worker continues the same wait.
func (a *Activities) AwaitSpecialistTool(ctx context.Context, in CallSpec) error {
	ctx = tenant(ctx, in.OrganizationID)
	step := callStep(in.Step, in.Index)
	call, err := a.turnCall(ctx, in.RunID, in.Step, in.Index)
	if err != nil {
		return classify(err)
	}
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		activity.RecordHeartbeat(ctx, step)
		if _, err := a.Store.ToolOutput(ctx, in.RunID, step); err == nil {
			return classify(a.Store.SetJobWaiting(ctx, in.RunID, in.JobID, false, step))
		} else if !errors.Is(err, state.ErrNotFound) {
			return classify(err)
		}
		var action state.AgentAction
		var output map[string]any
		var done bool
		if agents.ExternalActions[call.Name] {
			external, err := a.Store.ExternalAction(ctx, deviceActionKey(in.RunID, step))
			if err != nil {
				return classify(err)
			}
			if output, done, err = a.advanceExternal(ctx, in.RunID, deviceActionKey(in.RunID, step), call.Name, external); err != nil {
				return classify(err)
			}
		} else {
			if action, err = a.Store.AgentDeviceAction(ctx, deviceActionKey(in.RunID, step)); err != nil {
				return classify(err)
			}
			if output, done, err = a.settleAction(ctx, in.RunID, deviceActionKey(in.RunID, step), call.Name, action); err != nil {
				return classify(err)
			}
		}
		if done {
			job, err := a.Store.SpecialistJob(ctx, in.JobID)
			if err != nil {
				return classify(err)
			}
			guarded, err := a.guard(ctx, in.RunID, job, step, call.Name, string(encode(output)))
			if err != nil {
				return classify(err)
			}
			if err = a.Store.SaveToolOutput(ctx, in.RunID, step, call.ID, guarded); err != nil {
				return classify(err)
			}
			return classify(a.Store.SetJobWaiting(ctx, in.RunID, in.JobID, false, step))
		}
		r, err := a.Store.Run(ctx, in.RunID)
		if err != nil {
			return classify(err)
		}
		if r.Status == "cancel_requested" || r.Status == "canceled" {
			if action.DeviceJob != nil {
				_ = a.Store.CancelDeviceJob(context.WithoutCancel(ctx), action.DeviceJob.ID)
			}
			return temporal.NewCanceledError("run canceled")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// settleAction decides whether a device action has a final tool result. An
// expired approval is withdrawn first; if a decision won that race, the call
// keeps waiting for the decided outcome instead.
func (a *Activities) settleAction(ctx context.Context, runID, key, tool string, action state.AgentAction) (map[string]any, bool, error) {
	output, done := agentActionOutput(tool, action, time.Now())
	if !done || output["status"] != "expired" {
		return output, done, nil
	}
	withdrawn, err := a.Store.ExpireAgentApproval(ctx, runID, key)
	return output, withdrawn, err
}

// agentActionOutput converts the observable state of a device action into
// the tool result the specialist sees, or reports that it is still pending.
// Only a completed device job is marked as an observation.
func agentActionOutput(tool string, action state.AgentAction, now time.Time) (map[string]any, bool) {
	if job := action.DeviceJob; job != nil {
		switch job.Status {
		case "completed":
			return map[string]any{"tool": tool, "observation": true, "status": "completed", "device_id": job.DeviceID, "device_job_id": job.ID, "approval_ref": action.ApprovalRef, "output": job.Output}, true
		case "failed", "canceled":
			return map[string]any{"tool": tool, "status": job.Status, "device_job_id": job.ID, "error": job.Error}, true
		}
		return nil, false
	}
	switch {
	case action.ApprovalStatus == "denied":
		return map[string]any{"tool": tool, "status": "denied", "approval_ref": action.ApprovalRef, "error": "the human operator denied this command"}, true
	case action.ApprovalStatus == "pending" && action.ApprovalCreatedAt != nil && now.Sub(*action.ApprovalCreatedAt) > approvalWaitLimit:
		return map[string]any{"tool": tool, "status": "expired", "approval_ref": action.ApprovalRef, "error": "the approval was not decided within 24 hours"}, true
	}
	return nil, false
}

// deviceInput validates a device tool call and converts it into the exact
// device protocol input. Unknown fields are rejected.
func deviceInput(call model.Call) (state.DeviceJobInput, string, error) {
	input := state.DeviceJobInput{Action: agents.DeviceActions[call.Name], TimeoutSeconds: 300}
	switch call.Name {
	case agents.ToolDeviceInfo:
		var args struct {
			DeviceID string `json:"device_id"`
		}
		if err := strict(call.Arguments, &args); err != nil {
			return input, "", fmt.Errorf("invalid arguments: %w", err)
		}
		input.DeviceID, input.Input = args.DeviceID, json.RawMessage(`{}`)
	case agents.ToolDeviceListFiles:
		var args struct {
			DeviceID string `json:"device_id"`
			Path     string `json:"path"`
		}
		if err := strict(call.Arguments, &args); err != nil {
			return input, "", fmt.Errorf("invalid arguments: %w", err)
		}
		input.DeviceID, input.Input = args.DeviceID, encode(map[string]string{"path": args.Path})
	case agents.ToolDeviceReadFile:
		var args struct {
			DeviceID string `json:"device_id"`
			Path     string `json:"path"`
			MaxBytes int    `json:"max_bytes"`
		}
		if err := strict(call.Arguments, &args); err != nil {
			return input, "", fmt.Errorf("invalid arguments: %w", err)
		}
		if args.MaxBytes == 0 {
			args.MaxBytes = agentReadDefaultBytes
		}
		if args.MaxBytes < 1 || args.MaxBytes > agentReadMaxBytes {
			return input, "", fmt.Errorf("max_bytes must be between 1 and %d", agentReadMaxBytes)
		}
		input.DeviceID, input.Input = args.DeviceID, encode(map[string]any{"path": args.Path, "max_bytes": args.MaxBytes})
	case agents.ToolDeviceRun:
		var args struct {
			DeviceID      string   `json:"device_id"`
			Argv          []string `json:"argv"`
			CWD           string   `json:"cwd"`
			Justification string   `json:"justification"`
		}
		if err := strict(call.Arguments, &args); err != nil {
			return input, "", fmt.Errorf("invalid arguments: %w", err)
		}
		if len(args.Argv) == 0 || len(args.Argv) > 64 || strings.TrimSpace(args.Justification) == "" {
			return input, "", errors.New("argv must contain 1-64 arguments and justification is required")
		}
		input.DeviceID, input.Input = args.DeviceID, encode(map[string]any{"argv": args.Argv, "cwd": args.CWD})
		return input, args.Justification, nil
	}
	if strings.TrimSpace(input.DeviceID) == "" {
		return input, "", errors.New("device_id is required; call list_devices first")
	}
	return input, "", nil
}

// guard passes a tool result through the memory firewall before it can
// reach a model, and records each detection as a finding.
func (a *Activities) guard(ctx context.Context, runID string, job state.SpecialistJob, step, tool, output string) (string, error) {
	settings, err := a.Store.Settings(ctx)
	if err != nil {
		return "", err
	}
	guarded, matches := sentinel.Apply(settings.FirewallMode, output)
	if len(matches) == 0 {
		return output, nil
	}
	severity, rules := "medium", make([]string, 0, len(matches))
	for _, m := range matches {
		rules = append(rules, m.Rule)
		if m.Severity == "critical" || (m.Severity == "high" && severity != "critical") {
			severity = m.Severity
		}
	}
	_, err = a.Store.RecordFinding(ctx, state.FindingInput{Kind: "firewall", Rule: strings.Join(rules, "+"), Severity: severity,
		Title:  fmt.Sprintf("The memory firewall %s untrusted content in a %s result", map[string]string{"flag": "flagged", "redact": "redacted", "block": "blocked"}[settings.FirewallMode], tool),
		Detail: matches[0].Excerpt, SubjectType: "role", SubjectID: job.Role, RunID: runID,
		Evidence: map[string]any{"job": job.Ref, "step": step, "tool": tool, "matches": matches, "mode": settings.FirewallMode}, Fingerprint: "firewall:" + runID + ":" + step})
	return guarded, err
}

func (a *Activities) FailSpecialistJob(ctx context.Context, in JobFailure) error {
	defer heartbeat(ctx)()
	ctx = tenant(ctx, in.OrganizationID)
	return classify(a.Store.FailJob(ctx, in.RunID, in.JobID, in.Reason))
}

// AwaitProvider waits until a parked step may retry: its park expired or an
// operator resumed the run. Cancellation ends the wait.
func (a *Activities) AwaitProvider(ctx context.Context, in ProviderWait) error {
	ctx = tenant(ctx, in.OrganizationID)
	for {
		activity.RecordHeartbeat(ctx, in.Step)
		r, err := a.Store.Run(ctx, in.RunID)
		if err != nil {
			return classify(err)
		}
		if r.Status == "cancel_requested" || r.Status == "canceled" {
			return temporal.NewCanceledError("run canceled")
		}
		g, err := a.Store.Generation(ctx, in.RunID, in.Step)
		if err != nil {
			return classify(err)
		}
		if g.Status != "pending" || g.NextAttemptAt == nil || !g.NextAttemptAt.After(time.Now()) {
			return nil
		}
		wait := time.Until(*g.NextAttemptAt)
		if wait > 5*time.Second {
			wait = 5 * time.Second
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}
