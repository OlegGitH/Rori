package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/domain"
	"github.com/OlegGitH/Rori/internal/model"
	"github.com/jackc/pgx/v5"
)

var ErrBusy = errors.New("generation has an active attempt")
var ErrAttempts = errors.New("generation attempt budget exhausted")

func (s *Store) SetProviderWaiting(ctx context.Context, runID, reason string, next time.Time) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE runs SET status='waiting_provider',waiting_reason=$2,next_attempt_at=$3,updated_at=now() WHERE id=$1", runID, reason, next); err != nil {
			return err
		}
		return event(ctx, tx, runID, "worker", "provider.waiting", runID, map[string]any{"reason": reason, "next_attempt_at": next})
	})
}

func (s *Store) Generation(ctx context.Context, runID, step string) (Generation, error) {
	var g Generation
	var b []byte
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT to_jsonb(g) FROM generations g WHERE run_id=$1 AND step=$2", runID, step).Scan(&b)
	})
	if err != nil {
		return g, normalize(err)
	}
	err = json.Unmarshal(b, &g)
	return g, err
}
func (s *Store) PrepareGeneration(ctx context.Context, runID, step, role, jobID string, req model.Request) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "INSERT INTO generations(run_id,step,role,job_id,request,status) VALUES($1,$2,$3,$4,$5,'pending') ON CONFLICT DO NOTHING", runID, step, role, nullable(jobID), jsonBytes(req))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		return event(ctx, tx, runID, "worker", "generation.created", step, map[string]any{"job_id": jobID, "role": role})
	})
}

// BeginAttempt fences overlapping activity deliveries and counts calls before they
// leave the process. A crash may consume an attempt, but cannot reset the budget.
func (s *Store) BeginAttempt(ctx context.Context, runID, step string) (string, error) {
	return s.BeginAttemptOn(ctx, runID, step, AttemptPlan{})
}

// AttemptPlan names the route of an attempt and its estimated cost. A plan
// with a route is admitted only within every applicable budget, and its
// estimate stays reserved until the attempt finishes.
type AttemptPlan struct {
	CredentialRef   string
	ModelRef        string
	EstimatedUSD    float64
	EstimatedTokens int64
}

// BeginAttemptOn is BeginAttempt for a known route: it records the route,
// checks the run, organization, and provider budgets, and reserves the
// estimate in the same transaction that fences the attempt.
func (s *Store) BeginAttemptOn(ctx context.Context, runID, step string, plan AttemptPlan) (string, error) {
	if len(plan.CredentialRef) > 256 {
		return "", ErrInvalid
	}
	token := ID()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		if plan.CredentialRef != "" && !strings.HasPrefix(plan.CredentialRef, "environment:") {
			var exists bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM provider_credentials WHERE organization_id=jarvis_current_organization() AND id=$1 AND status='active')", plan.CredentialRef).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return ErrNotFound
			}
		}
		var status string
		var attempts int
		var busy bool
		var jobID *string
		if err := tx.QueryRow(ctx, "SELECT status,attempts,COALESCE(attempt_deadline>now(),false),job_id FROM generations WHERE run_id=$1 AND step=$2 FOR UPDATE", runID, step).Scan(&status, &attempts, &busy, &jobID); err != nil {
			return err
		}
		if status == "completed" {
			return ErrBusy
		}
		if status == "failed" || attempts >= 3 {
			return ErrAttempts
		}
		if busy {
			return ErrBusy
		}
		if _, err := tx.Exec(ctx, "UPDATE runs SET status='running',waiting_reason='',next_attempt_at=NULL,updated_at=now() WHERE id=$1 AND status='waiting_provider'", runID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE job_attempts SET status='interrupted',error='attempt lease expired',finished_at=now(),reserved_usd=0,reserved_tokens=0 WHERE run_id=$1 AND step=$2 AND status='running'", runID, step); err != nil {
			return err
		}
		if plan.ModelRef != "" {
			if err := admitAttempt(ctx, tx, runID, plan); err != nil {
				return err
			}
		}
		// Keep the fence longer than the four-minute Temporal activity timeout.
		// An overlapping redelivery must wait instead of starting a second
		// provider request while the first worker can still commit its result.
		if _, err := tx.Exec(ctx, "UPDATE generations SET attempts=attempts+1,attempt_token=$3,attempt_deadline=now()+interval '5 minutes',updated_at=now() WHERE run_id=$1 AND step=$2", runID, step, token); err != nil {
			return err
		}
		// generations.attempts is the budget of the current route and restarts
		// after failover or parking; the audit numbering never repeats.
		if _, err := tx.Exec(ctx, "INSERT INTO job_attempts(id,run_id,step,job_id,attempt,status,model_ref,reserved_usd,reserved_tokens,credential_ref) VALUES($1,$2,$3,$4,(SELECT COALESCE(max(attempt),0)+1 FROM job_attempts WHERE run_id=$2 AND step=$3),'running',$5,$6,$7,$8)", token, runID, step, jobID, plan.ModelRef, plan.EstimatedUSD, plan.EstimatedTokens, plan.CredentialRef); err != nil {
			return err
		}
		if jobID != nil {
			tag, err := tx.Exec(ctx, "UPDATE jobs SET status='running',updated_at=now() WHERE id=$1 AND status='queued'", *jobID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() > 0 {
				if err = event(ctx, tx, runID, "worker", "job.started", *jobID, map[string]any{}); err != nil {
					return err
				}
			}
		}
		return event(ctx, tx, runID, "worker", "model.started", step, map[string]any{"attempt": attempts + 1, "attempt_id": token, "job_id": jobID, "model": plan.ModelRef, "reserved_usd": plan.EstimatedUSD, "reserved_tokens": plan.EstimatedTokens, "credential_ref": plan.CredentialRef})
	})
	return token, err
}

func (s *Store) SaveGeneration(ctx context.Context, runID, step, token string, response *model.Response, reason string, terminal bool) error {
	return s.saveGeneration(ctx, runID, step, token, response, reason, terminal, nil)
}

func (s *Store) SaveGenerationRetry(ctx context.Context, runID, step, token, reason string, nextAttemptAt time.Time) error {
	return s.saveGeneration(ctx, runID, step, token, nil, reason, false, &nextAttemptAt)
}

func (s *Store) saveGeneration(ctx context.Context, runID, step, token string, response *model.Response, reason string, terminal bool, nextAttemptAt *time.Time) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		var current *string
		var status string
		if err := tx.QueryRow(ctx, "SELECT status,attempt_token FROM generations WHERE run_id=$1 AND step=$2 FOR UPDATE", runID, step).Scan(&status, &current); err != nil {
			return err
		}
		if status == "completed" {
			return nil
		}
		if current == nil || *current != token {
			return ErrBusy
		}
		genStatus := "pending"
		attemptStatus := "failed"
		var responseJSON any
		var responseID *string
		var input, output *int
		if response != nil {
			genStatus = "completed"
			attemptStatus = "completed"
			responseJSON = jsonBytes(response)
			responseID = &response.ID
			input = &response.Usage.InputTokens
			output = &response.Usage.OutputTokens
		} else if terminal {
			genStatus = "failed"
		}
		if _, err := tx.Exec(ctx, "UPDATE generations SET status=$3,response=$4,error=$5,provider_request_id=COALESCE($6,provider_request_id),next_attempt_at=$7,attempt_token=NULL,attempt_deadline=NULL,updated_at=now() WHERE run_id=$1 AND step=$2", runID, step, genStatus, responseJSON, reason, responseID, nextAttemptAt); err != nil {
			return err
		}
		if nextAttemptAt != nil {
			if _, err := tx.Exec(ctx, "UPDATE runs SET status='waiting_provider',waiting_reason=$2,next_attempt_at=$3,updated_at=now() WHERE id=$1", runID, reason, nextAttemptAt); err != nil {
				return err
			}
		}
		var modelRef, credentialRef string
		var jobID *string
		if err := tx.QueryRow(ctx, "SELECT model_ref,job_id,credential_ref FROM job_attempts WHERE id=$1", token).Scan(&modelRef, &jobID, &credentialRef); err != nil {
			return err
		}
		cost, estimated := 0.0, false
		if response != nil && modelRef != "" {
			price, priced, err := routePrice(ctx, tx, modelRef)
			if err != nil {
				return err
			}
			cost, estimated = price.Cost(int64(response.Usage.InputTokens), int64(response.Usage.OutputTokens)), !priced
		}
		if _, err := tx.Exec(ctx, "UPDATE job_attempts SET status=$2,error=$3,response_id=$4,input_tokens=$5,output_tokens=$6,finished_at=now(),cost_usd=$7,cost_estimated=$8,reserved_usd=0,reserved_tokens=0 WHERE id=$1", token, attemptStatus, reason, responseID, input, output, cost, estimated); err != nil {
			return err
		}
		if response != nil && jobID != nil && modelRef != "" {
			if _, err := tx.Exec(ctx, "UPDATE jobs SET model_ref=$2 WHERE id=$1", *jobID, modelRef); err != nil {
				return err
			}
		}
		return event(ctx, tx, runID, "worker", "model."+attemptStatus, step, map[string]any{"attempt_id": token, "response_id": responseID, "input_tokens": input, "output_tokens": output, "cost_usd": cost, "cost_estimated": estimated, "model": modelRef, "credential_ref": credentialRef, "job_id": jobID, "error": reason})
	})
}

func (s *Store) EnsureJob(ctx context.Context, runID, step, role, parent string, a Assignment) (string, error) {
	maxContext := 64 << 10
	if role == "critic" && parent != "" {
		maxContext = 256 << 10
	}
	if strings.TrimSpace(a.Objective) == "" || len(a.Objective) > 8192 || len(a.Context) > maxContext || len(a.SuccessCriteria) == 0 || len(a.SuccessCriteria) > 16 {
		return "", ErrInvalid
	}
	for _, v := range a.SuccessCriteria {
		if strings.TrimSpace(v) == "" || len(v) > 2048 {
			return "", ErrInvalid
		}
	}
	if role != "research" && role != "engineering" && role != "critic" {
		return "", ErrInvalid
	}
	id := ID()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, "SELECT id FROM jobs WHERE run_id=$1 AND step=$2", runID, step).Scan(&id)
		if err == nil {
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var config Config
		var b []byte
		var project, objective *string
		if err = tx.QueryRow(ctx, "SELECT config,project_id,objective_id FROM runs WHERE id=$1", runID).Scan(&b, &project, &objective); err != nil {
			return err
		}
		if err = json.Unmarshal(b, &config); err != nil {
			return err
		}
		var count int
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM jobs WHERE run_id=$1", runID).Scan(&count); err != nil {
			return err
		}
		if count >= config.MaxJobs {
			return fmt.Errorf("%w: job budget exhausted", ErrInvalid)
		}
		if a.ProjectID != "" {
			var requested string
			if err = tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1 OR ref=$1", a.ProjectID).Scan(&requested); err != nil {
				return err
			}
			if project != nil && *project != requested {
				return fmt.Errorf("%w: job project differs from run project", ErrInvalid)
			}
			project = &requested
		}
		if _, err = tx.Exec(ctx, `INSERT INTO jobs(id,run_id,step,parent_job_id,project_id,objective_id,objective,context,assigned_role,status,success_criteria,allowed_tools)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'queued',$10,$11)`, id, runID, step, nullable(parent), project, objective, a.Objective, a.Context, role, jsonBytes(a.SuccessCriteria), jsonBytes(roleAllowedTools(config, role))); err != nil {
			return err
		}
		return event(ctx, tx, runID, "worker", "job.created", id, map[string]any{"role": role, "parent_job_id": parent})
	})
	return id, err
}

// roleAllowedTools lists provider-owned tools and runtime function tools that
// the frozen run configuration grants to role.
func roleAllowedTools(config Config, role string) []string {
	allowed := append([]string{}, config.RoleTools[role]...)
	for _, tool := range config.SpecialistTools[role] {
		allowed = append(allowed, tool.Name)
	}
	return allowed
}

func (s *Store) CompleteJob(ctx context.Context, runID, jobID string, report domain.Report) error {
	if err := report.Validate(); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalid, err)
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		var status, contextText, step string
		var allowedTools []byte
		if err := tx.QueryRow(ctx, "SELECT status,context,allowed_tools,step FROM jobs WHERE id=$1 AND run_id=$2 FOR UPDATE", jobID, runID).Scan(&status, &contextText, &allowedTools, &step); err != nil {
			return err
		}
		if status == "completed" {
			return nil
		}
		resultID := ID()
		if _, err := tx.Exec(ctx, "INSERT INTO results(id,job_id,report) VALUES($1,$2,$3)", resultID, jobID, jsonBytes(report)); err != nil {
			return err
		}
		// Model-authored evidence remains unverified. The actual supplied context
		// is recorded separately; the model cannot promote its own claims.
		for _, content := range report.Evidence {
			if _, err := tx.Exec(ctx, "INSERT INTO evidence(id,result_id,kind,content) VALUES($1,$2,$3,$4)", ID(), resultID, evidenceKind(content, allowedTools), content); err != nil {
				return err
			}
		}
		if contextText != "" {
			if _, err := tx.Exec(ctx, "INSERT INTO evidence(id,result_id,kind,content) VALUES($1,$2,'supplied',$3)", ID(), resultID, contextText); err != nil {
				return err
			}
		}
		if err := recordToolObservations(ctx, tx, runID, step, resultID); err != nil {
			return err
		}
		artifact := ID()
		if _, err := tx.Exec(ctx, "INSERT INTO artifacts(id,run_id,job_id,kind,content) VALUES($1,$2,$3,'report',$4)", artifact, runID, jobID, string(jsonBytes(report))); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE jobs SET status='completed',updated_at=now() WHERE id=$1", jobID); err != nil {
			return err
		}
		if err := event(ctx, tx, runID, "worker", "artifact.created", artifact, map[string]any{"job_id": jobID, "result_id": resultID}); err != nil {
			return err
		}
		return event(ctx, tx, runID, "worker", "job.completed", jobID, map[string]any{"result_id": resultID})
	})
}

// recordToolObservations promotes completed device results of a job's tool
// calls to tool_observed evidence. Only outputs the runtime marked as an
// observation qualify; the model cannot author this evidence kind.
func recordToolObservations(ctx context.Context, tx pgx.Tx, runID, jobStep, resultID string) error {
	rows, err := tx.Query(ctx, "SELECT output FROM tool_outputs WHERE run_id=$1 AND starts_with(step,$2) ORDER BY step", runID, jobStep+"/")
	if err != nil {
		return err
	}
	var observations []string
	for rows.Next() {
		var output string
		if err = rows.Scan(&output); err != nil {
			rows.Close()
			return err
		}
		var marker struct {
			Observation bool `json:"observation"`
		}
		if json.Unmarshal([]byte(output), &marker) == nil && marker.Observation {
			if len(output) > 16<<10 {
				output = output[:16<<10] + " [truncated; inspect the device job for full output]"
			}
			observations = append(observations, output)
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, content := range observations {
		if _, err = tx.Exec(ctx, "INSERT INTO evidence(id,result_id,kind,content) VALUES($1,$2,'tool_observed',$3)", ID(), resultID, content); err != nil {
			return err
		}
	}
	return nil
}

func evidenceKind(content string, allowedTools []byte) string {
	var tools []string
	if json.Unmarshal(allowedTools, &tools) == nil && slices.Contains(tools, "perplexity.web_search") && (strings.Contains(content, "https://") || strings.Contains(content, "http://")) {
		return "provider_retrieved_unverified"
	}
	return "unverified_model_knowledge"
}

func (s *Store) JobResult(ctx context.Context, jobID string) (json.RawMessage, error) {
	var b []byte
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT jsonb_build_object('job_id',j.id,'job_ref',j.ref,'result_id',r.id,'report',r.report,
	 'evidence_ids',COALESCE((SELECT jsonb_agg(id ORDER BY id) FROM evidence WHERE result_id=r.id),'[]'))
	 FROM jobs j JOIN results r ON r.job_id=j.id WHERE j.id=$1`, jobID).Scan(&b)
	})
	return b, normalize(err)
}

func (s *Store) SaveToolOutput(ctx context.Context, runID, step, callID, output string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "INSERT INTO tool_outputs(run_id,step,call_id,output) VALUES($1,$2,$3,$4) ON CONFLICT(run_id,step) DO NOTHING", runID, step, callID, output)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		return event(ctx, tx, runID, "worker", "tool.completed", step, map[string]any{"call_id": callID})
	})
}
func (s *Store) ToolOutput(ctx context.Context, runID, step string) (string, error) {
	var output string
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT output FROM tool_outputs WHERE run_id=$1 AND step=$2", runID, step).Scan(&output)
	})
	return output, normalize(err)
}

const maxManagerInputBytes = 96 << 10

type savedManagerOutput struct {
	CallID string `json:"call_id"`
	Output string `json:"-"`
}

func inputBytes(input []json.RawMessage) int {
	total := 0
	for _, item := range input {
		total += len(item)
	}
	return total
}

func compactJSONValue(value any) any {
	switch item := value.(type) {
	case string:
		if len(item) > 800 {
			return item[:800] + " [truncated; inspect the persisted record for full text]"
		}
		return item
	case []any:
		limit := len(item)
		if limit > 8 {
			limit = 8
		}
		out := make([]any, 0, limit+1)
		for _, child := range item[:limit] {
			out = append(out, compactJSONValue(child))
		}
		if len(item) > limit {
			out = append(out, fmt.Sprintf("[%d more items omitted]", len(item)-limit))
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(item))
		for key, child := range item {
			out[key] = compactJSONValue(child)
		}
		return out
	default:
		return value
	}
}

func persistedReferences(value any, refs map[string]string) {
	switch item := value.(type) {
	case []any:
		for _, child := range item {
			persistedReferences(child, refs)
		}
	case map[string]any:
		for key, child := range item {
			lower := strings.ToLower(key)
			if text, ok := child.(string); ok && (strings.HasSuffix(lower, "_id") || strings.HasSuffix(lower, "_ref") || lower == "id" || lower == "ref") {
				if len(text) <= 512 && len(refs) < 64 {
					refs[key+"="+text] = text
				}
			}
			persistedReferences(child, refs)
		}
	}
}

func compactSavedOutput(saved savedManagerOutput) map[string]any {
	entry := map[string]any{"call_id": saved.CallID}
	var value any
	if json.Unmarshal([]byte(saved.Output), &value) != nil {
		entry["record"] = map[string]any{"detail": "non-JSON tool output omitted"}
		return entry
	}
	compact := compactJSONValue(value)
	encoded, _ := json.Marshal(compact)
	if len(encoded) <= 6<<10 {
		entry["record"] = compact
		return entry
	}
	refs := map[string]string{}
	persistedReferences(value, refs)
	referenceList := make([]string, 0, len(refs))
	for ref := range refs {
		referenceList = append(referenceList, ref)
	}
	slices.Sort(referenceList)
	entry["record"] = map[string]any{
		"detail":     "large saved result omitted from synthesis input",
		"references": referenceList,
	}
	return entry
}

// boundedManagerInput builds a fresh synthesis package when replaying every
// opaque provider item would exceed the provider-safe request budget. Full
// generations and tool outputs stay in PostgreSQL; the package retains stable
// record references so Rori can disclose and retrieve omitted detail.
func boundedManagerInput(initial []json.RawMessage, saved []savedManagerOutput) []json.RawMessage {
	result := make([]json.RawMessage, 0, 2)
	if len(initial) > 0 {
		latest := initial[len(initial)-1]
		if len(latest) > 36<<10 {
			var message map[string]any
			if json.Unmarshal(latest, &message) == nil {
				message = compactJSONValue(message).(map[string]any)
				latest, _ = json.Marshal(message)
			}
		}
		if len(latest) <= 40<<10 {
			result = append(result, latest)
		} else {
			result = append(result, model.Message("user", "The current request is stored on the run record and exceeded the synthesis package limit. Use the persisted run and job references below."))
		}
	}
	steps := make([]map[string]any, 0, len(saved))
	for _, output := range saved {
		steps = append(steps, compactSavedOutput(output))
	}
	envelope := map[string]any{
		"notice":      "Bounded synthesis package. Full saved generations, reports, and evidence remain available through their job_id, job_ref, result_id, and evidence_ids. Cite these references and disclose omitted detail.",
		"saved_steps": steps,
	}
	packageJSON, _ := json.Marshal(envelope)
	content := "Synthesize the final answer from this durable execution package:\n" + string(packageJSON)
	packageMessage := model.Message("user", content)
	remaining := maxManagerInputBytes - inputBytes(result)
	if len(packageMessage) > remaining {
		refs := map[string]string{}
		for _, output := range saved {
			var value any
			if json.Unmarshal([]byte(output.Output), &value) == nil {
				persistedReferences(value, refs)
			}
		}
		referenceList := make([]string, 0, len(refs))
		for ref := range refs {
			referenceList = append(referenceList, ref)
		}
		slices.Sort(referenceList)
		packageMessage = model.Message("user", string(jsonBytes(map[string]any{
			"notice":     "Saved execution detail omitted to remain below 96 KiB. Retrieve persisted records using these stable references and disclose the omission.",
			"references": referenceList,
		})))
	}
	result = append(result, packageMessage)
	return result
}

// ManagerInput replays only committed generations, in their original order.
func (s *Store) ManagerInput(ctx context.Context, r Run, round int) ([]json.RawMessage, error) {
	input := append([]json.RawMessage(nil), r.InitialInput...)
	saved := make([]savedManagerOutput, 0, round*2)
	for i := 0; i < round; i++ {
		g, err := s.Generation(ctx, r.ID, fmt.Sprintf("manager/%02d", i))
		if err != nil {
			return nil, err
		}
		if g.Response == nil {
			return nil, fmt.Errorf("missing prior generation")
		}
		input = append(input, g.Response.Output...)
		_, calls, err := g.Response.Parse()
		if err != nil {
			return nil, err
		}
		for n, call := range calls {
			out, err := s.ToolOutput(ctx, r.ID, fmt.Sprintf("tool/%02d/%02d", i, n))
			if err != nil {
				return nil, err
			}
			saved = append(saved, savedManagerOutput{CallID: call.ID, Output: out})
			input = append(input, model.ToolOutput(call.ID, out))
		}
	}
	if inputBytes(input) > maxManagerInputBytes {
		return boundedManagerInput(r.InitialInput, saved), nil
	}
	return input, nil
}
