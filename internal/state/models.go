package state

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/OlegGitH/Rori/internal/modelcatalog"
	"github.com/OlegGitH/Rori/internal/provider"
	"github.com/jackc/pgx/v5"
)

// ModelProfile is what an organization knows about one route.
type ModelProfile struct {
	Reference       string          `json:"reference"`
	Provider        string          `json:"provider"`
	Model           string          `json:"model"`
	InputUSDPerM    *float64        `json:"input_usd_per_m"`
	OutputUSDPerM   *float64        `json:"output_usd_per_m"`
	PriceSource     string          `json:"price_source"`
	FunctionTools   bool            `json:"function_tools"`
	Mode            string          `json:"mode"`
	Status          string          `json:"status"`
	StatusReason    string          `json:"status_reason"`
	StatusChangedAt *time.Time      `json:"status_changed_at"`
	LastProbeAt     *time.Time      `json:"last_probe_at"`
	LastProbeOK     *bool           `json:"last_probe_ok"`
	Stats           json.RawMessage `json:"stats"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

const profileColumns = `reference,provider,model,input_usd_per_m::float8,output_usd_per_m::float8,price_source,function_tools,mode,status,status_reason,status_changed_at,last_probe_at,last_probe_ok,stats,updated_at`

func scanProfile(row pgx.Row) (ModelProfile, error) {
	var p ModelProfile
	err := row.Scan(&p.Reference, &p.Provider, &p.Model, &p.InputUSDPerM, &p.OutputUSDPerM, &p.PriceSource, &p.FunctionTools, &p.Mode, &p.Status, &p.StatusReason, &p.StatusChangedAt, &p.LastProbeAt, &p.LastProbeOK, &p.Stats, &p.UpdatedAt)
	return p, err
}

func (s *Store) ModelProfiles(ctx context.Context) ([]ModelProfile, error) {
	profiles := []ModelProfile{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+profileColumns+" FROM model_profiles WHERE organization_id=jarvis_current_organization() ORDER BY reference")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			profile, err := scanProfile(rows)
			if err != nil {
				return err
			}
			profiles = append(profiles, profile)
		}
		return rows.Err()
	})
	return profiles, normalize(err)
}

// ensureProfile creates a route's profile with its built-in knowledge.
func ensureProfile(ctx context.Context, tx pgx.Tx, reference string) (string, error) {
	providerName, modelName, err := provider.ParseReference(reference)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	reference = provider.Reference(providerName, modelName)
	var input, output *float64
	source := "unknown"
	if price, ok := modelcatalog.Lookup(reference); ok {
		input, output, source = &price.InputPerM, &price.OutputPerM, "builtin"
	}
	_, err = tx.Exec(ctx, `INSERT INTO model_profiles(reference,provider,model,input_usd_per_m,output_usd_per_m,price_source,function_tools)
	 VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (organization_id,reference) DO NOTHING`,
		reference, providerName, modelName, input, output, source, modelcatalog.FunctionTools(providerName))
	return reference, err
}

// ModelProfileUpdate is an operator change. Prices are set together; Mode is
// "auto", "preferred" (ranked first wherever eligible), or "disabled".
type ModelProfileUpdate struct {
	Reference     string   `json:"reference"`
	InputUSDPerM  *float64 `json:"input_usd_per_m"`
	OutputUSDPerM *float64 `json:"output_usd_per_m"`
	ResetPrice    bool     `json:"reset_price"`
	Mode          string   `json:"mode"`
}

func (s *Store) UpdateModelProfile(ctx context.Context, update ModelProfileUpdate) (ModelProfile, error) {
	var profile ModelProfile
	if (update.InputUSDPerM == nil) != (update.OutputUSDPerM == nil) {
		return profile, fmt.Errorf("%w: input and output prices are set together", ErrInvalid)
	}
	if update.InputUSDPerM != nil && (*update.InputUSDPerM < 0 || *update.OutputUSDPerM < 0 || *update.InputUSDPerM > 10_000 || *update.OutputUSDPerM > 10_000) {
		return profile, fmt.Errorf("%w: prices must be between 0 and 10000 USD per million tokens", ErrInvalid)
	}
	if update.Mode != "" && update.Mode != "auto" && update.Mode != "preferred" && update.Mode != "disabled" {
		return profile, fmt.Errorf("%w: mode must be auto, preferred, or disabled", ErrInvalid)
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		reference, err := ensureProfile(ctx, tx, update.Reference)
		if err != nil {
			return err
		}
		switch {
		case update.InputUSDPerM != nil:
			_, err = tx.Exec(ctx, "UPDATE model_profiles SET input_usd_per_m=$2,output_usd_per_m=$3,price_source='operator',updated_at=now() WHERE organization_id=jarvis_current_organization() AND reference=$1", reference, update.InputUSDPerM, update.OutputUSDPerM)
		case update.ResetPrice:
			var input, output *float64
			source := "unknown"
			if price, ok := modelcatalog.Lookup(reference); ok {
				input, output, source = &price.InputPerM, &price.OutputPerM, "builtin"
			}
			_, err = tx.Exec(ctx, "UPDATE model_profiles SET input_usd_per_m=$2,output_usd_per_m=$3,price_source=$4,updated_at=now() WHERE organization_id=jarvis_current_organization() AND reference=$1", reference, input, output, source)
		}
		if err != nil {
			return err
		}
		if update.Mode != "" {
			if _, err = tx.Exec(ctx, "UPDATE model_profiles SET mode=$2,updated_at=now() WHERE organization_id=jarvis_current_organization() AND reference=$1", reference, update.Mode); err != nil {
				return err
			}
		}
		if err = event(ctx, tx, "", "user", "model.profile_updated", reference, update); err != nil {
			return err
		}
		profile, err = scanProfile(tx.QueryRow(ctx, "SELECT "+profileColumns+" FROM model_profiles WHERE organization_id=jarvis_current_organization() AND reference=$1", reference))
		return err
	})
	return profile, normalize(err)
}

// ModelObservation is the steward's latest view of a route.
type ModelObservation struct {
	Reference    string
	Status       string
	StatusReason string
	Stats        any
	ProbeAt      *time.Time
	ProbeOK      *bool
}

// SaveModelObservations records the steward's view. Operator prices and
// modes are never overwritten; a status change is an audited event.
func (s *Store) SaveModelObservations(ctx context.Context, observations []ModelObservation) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		for _, observation := range observations {
			reference, err := ensureProfile(ctx, tx, observation.Reference)
			if err != nil {
				return err
			}
			var previous string
			if err = tx.QueryRow(ctx, "SELECT status FROM model_profiles WHERE organization_id=jarvis_current_organization() AND reference=$1 FOR UPDATE", reference).Scan(&previous); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `UPDATE model_profiles SET status=$2,status_reason=$3,stats=$4,
			 status_changed_at=CASE WHEN status<>$2 THEN now() ELSE status_changed_at END,
			 last_probe_at=COALESCE($5,last_probe_at),last_probe_ok=COALESCE($6,last_probe_ok),observed_at=now(),updated_at=now()
			 WHERE organization_id=jarvis_current_organization() AND reference=$1`, reference, observation.Status, observation.StatusReason, jsonBytes(observation.Stats), observation.ProbeAt, observation.ProbeOK); err != nil {
				return err
			}
			if previous != observation.Status {
				if err = event(ctx, tx, "", "worker", "model.status_changed", reference, map[string]any{"from": previous, "to": observation.Status, "reason": observation.StatusReason}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// RouteOutcome aggregates what a route did for one role and complexity tier.
type RouteOutcome struct {
	Reference string `json:"reference"`
	Role      string `json:"role"`
	Tier      string `json:"tier"`
	// Attempt-level evidence.
	Attempts       int        `json:"attempts"`
	Completed      int        `json:"completed"`
	RecentAttempts int        `json:"recent_attempts"`
	RecentFailures int        `json:"recent_failures"`
	LastQuotaAt    *time.Time `json:"last_quota_at"`
	LastSuccessAt  *time.Time `json:"last_success_at"`
	LatencyMS      float64    `json:"latency_ms"`
	InputTokens    int64      `json:"input_tokens"`
	OutputTokens   int64      `json:"output_tokens"`
	// Job-level evidence: completion, critic scores, and cost per job.
	Jobs          int     `json:"jobs"`
	JobsCompleted int     `json:"jobs_completed"`
	Scored        int     `json:"scored"`
	ScoreSum      float64 `json:"score_sum"`
	JobCostUSD    float64 `json:"job_cost_usd"`
	CostedJobs    int     `json:"costed_jobs"`
}

// ModelOutcomes aggregates attempts and jobs since a time, per route, role,
// and complexity tier. A job's critic score is the latest score of a critic
// job reviewing it.
func (s *Store) ModelOutcomes(ctx context.Context, since time.Time) ([]RouteOutcome, error) {
	type key struct{ reference, role, tier string }
	outcomes := map[key]*RouteOutcome{}
	order := []key{}
	get := func(k key) *RouteOutcome {
		if outcome, ok := outcomes[k]; ok {
			return outcome
		}
		outcome := &RouteOutcome{Reference: k.reference, Role: k.role, Tier: k.tier}
		outcomes[k] = outcome
		order = append(order, k)
		return outcome
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.model_ref,g.role,COALESCE(NULLIF(r.config->>'complexity',''),'standard'),
		 count(*),count(*) FILTER (WHERE a.status='completed'),
		 count(*) FILTER (WHERE a.created_at>now()-interval '1 hour'),
		 count(*) FILTER (WHERE a.created_at>now()-interval '1 hour' AND a.status IN ('failed','interrupted') AND NOT starts_with(a.error,'budget')),
		 max(a.created_at) FILTER (WHERE starts_with(a.error,'quota:') OR starts_with(a.error,'provider_exhausted:')),
		 max(a.finished_at) FILTER (WHERE a.status='completed'),
		 COALESCE(avg(EXTRACT(EPOCH FROM a.finished_at-a.created_at)*1000) FILTER (WHERE a.status='completed'),0)::float8,
		 COALESCE(sum(a.input_tokens) FILTER (WHERE a.status='completed'),0)::bigint,
		 COALESCE(sum(a.output_tokens) FILTER (WHERE a.status='completed'),0)::bigint
		 FROM job_attempts a JOIN generations g ON g.run_id=a.run_id AND g.step=a.step JOIN runs r ON r.id=a.run_id
		 WHERE a.organization_id=jarvis_current_organization() AND a.model_ref<>'' AND a.created_at>=$1 GROUP BY 1,2,3`, since)
		if err != nil {
			return err
		}
		for rows.Next() {
			var k key
			var o RouteOutcome
			if err = rows.Scan(&k.reference, &k.role, &k.tier, &o.Attempts, &o.Completed, &o.RecentAttempts, &o.RecentFailures, &o.LastQuotaAt, &o.LastSuccessAt, &o.LatencyMS, &o.InputTokens, &o.OutputTokens); err != nil {
				rows.Close()
				return err
			}
			target := get(k)
			o.Reference, o.Role, o.Tier = target.Reference, target.Role, target.Tier
			*target = o
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `SELECT j.model_ref,j.assigned_role,COALESCE(NULLIF(r.config->>'complexity',''),'standard'),
		 count(*),count(*) FILTER (WHERE j.status='completed'),
		 count(CASE WHEN cr.ruling='overturned' THEN cr.score::float8 ELSE sc.score END),
		 COALESCE(sum(CASE WHEN cr.ruling='overturned' THEN cr.score::float8 ELSE sc.score END),0)::float8,
		 COALESCE(sum(jc.cost) FILTER (WHERE j.status='completed'),0)::float8,count(*) FILTER (WHERE j.status='completed' AND jc.cost>0)
		 FROM jobs j JOIN runs r ON r.id=j.run_id
		 LEFT JOIN LATERAL (SELECT (res.report->>'score')::float8 score FROM jobs c JOIN results res ON res.job_id=c.id
		  WHERE c.parent_job_id=j.id AND c.assigned_role='critic' AND jsonb_typeof(res.report->'score')='number' ORDER BY c.created_at DESC LIMIT 1) sc ON true
		 LEFT JOIN LATERAL (SELECT sum(cost_usd)::float8 cost FROM job_attempts WHERE job_id=j.id) jc ON true
		 LEFT JOIN court_rulings cr ON cr.organization_id=j.organization_id AND cr.job_id=j.id
		 WHERE j.organization_id=jarvis_current_organization() AND j.model_ref<>'' AND j.created_at>=$1 AND j.status IN ('completed','failed') GROUP BY 1,2,3`, since)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k key
			var jobs, completed, scored, costed int
			var scoreSum, cost float64
			if err = rows.Scan(&k.reference, &k.role, &k.tier, &jobs, &completed, &scored, &scoreSum, &cost, &costed); err != nil {
				return err
			}
			target := get(k)
			target.Jobs, target.JobsCompleted, target.Scored, target.ScoreSum, target.JobCostUSD, target.CostedJobs = jobs, completed, scored, scoreSum, cost, costed
		}
		return rows.Err()
	})
	result := make([]RouteOutcome, 0, len(order))
	for _, k := range order {
		result = append(result, *outcomes[k])
	}
	return result, normalize(err)
}

// ModelPolicyRecord is one published routing policy.
type ModelPolicyRecord struct {
	Version   int64           `json:"version"`
	Policy    json.RawMessage `json:"policy"`
	Rationale json.RawMessage `json:"rationale"`
	Digest    string          `json:"digest"`
	CreatedAt time.Time       `json:"created_at"`
}

// ModelPolicies returns the newest published policies, newest first.
func (s *Store) ModelPolicies(ctx context.Context, limit int) ([]ModelPolicyRecord, error) {
	policies := []ModelPolicyRecord{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT version,policy,rationale,digest,created_at FROM model_policies WHERE organization_id=jarvis_current_organization() ORDER BY version DESC LIMIT $1", limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p ModelPolicyRecord
			if err = rows.Scan(&p.Version, &p.Policy, &p.Rationale, &p.Digest, &p.CreatedAt); err != nil {
				return err
			}
			policies = append(policies, p)
		}
		return rows.Err()
	})
	return policies, normalize(err)
}

// ActiveModelPolicy returns the newest policy, or nil before the first.
func (s *Store) ActiveModelPolicy(ctx context.Context) (*ModelPolicyRecord, error) {
	policies, err := s.ModelPolicies(ctx, 1)
	if err != nil || len(policies) == 0 {
		return nil, err
	}
	return &policies[0], nil
}

// PublishModelPolicy publishes a policy as a new version unless it equals the
// active one. The rationale is stored with it but does not affect identity.
func (s *Store) PublishModelPolicy(ctx context.Context, policy, rationale any) (ModelPolicyRecord, bool, error) {
	encoded := jsonBytes(policy)
	digest := sha256.Sum256(encoded)
	record := ModelPolicyRecord{Policy: encoded, Rationale: jsonBytes(rationale), Digest: hex.EncodeToString(digest[:])}
	published := false
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('jarvis-model-policy:'||jarvis_current_organization(),6))"); err != nil {
			return err
		}
		var latest ModelPolicyRecord
		err := tx.QueryRow(ctx, "SELECT version,policy,rationale,digest,created_at FROM model_policies WHERE organization_id=jarvis_current_organization() ORDER BY version DESC LIMIT 1").Scan(&latest.Version, &latest.Policy, &latest.Rationale, &latest.Digest, &latest.CreatedAt)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil && latest.Digest == record.Digest {
			record = latest
			return nil
		}
		record.Version = latest.Version + 1
		if err = tx.QueryRow(ctx, "INSERT INTO model_policies(version,policy,rationale,digest) VALUES($1,$2,$3,$4) RETURNING created_at", record.Version, record.Policy, record.Rationale, record.Digest).Scan(&record.CreatedAt); err != nil {
			return err
		}
		published = true
		return event(ctx, tx, "", "worker", "model_policy.published", fmt.Sprint(record.Version), map[string]any{"version": record.Version, "digest": record.Digest})
	})
	return record, published, normalize(err)
}
