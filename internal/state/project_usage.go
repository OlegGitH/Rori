package state

import (
	"context"
	"sort"

	"github.com/jackc/pgx/v5"
	"paro/internal/modelcatalog"
)

// ProjectUsage summarizes durable provider usage for one project. Token counts
// come from completed model attempts. Cost is an estimate based on the model
// rate card named in RateCard; it is not a provider invoice.
type ProjectUsage struct {
	Orchestration ProjectOrchestration `json:"orchestration"`
	Totals        UsageTotals          `json:"totals"`
	Runs          []RunUsage           `json:"runs"`
	Models        []ModelUsage         `json:"models"`
	RateCard      string               `json:"rate_card"`
	CostNote      string               `json:"cost_note"`
}

type ProjectOrchestration struct {
	Orchestrator   string   `json:"orchestrator"`
	WorkflowEngine string   `json:"workflow_engine"`
	WorkflowTypes  []string `json:"workflow_types"`
	OpenClaw       bool     `json:"openclaw"`
	Hermes         bool     `json:"hermes"`
}

type UsageTotals struct {
	InputTokens          int64   `json:"input_tokens"`
	OutputTokens         int64   `json:"output_tokens"`
	TotalTokens          int64   `json:"total_tokens"`
	EstimatedCostUSD     float64 `json:"estimated_cost_usd"`
	UnpricedInputTokens  int64   `json:"unpriced_input_tokens"`
	UnpricedOutputTokens int64   `json:"unpriced_output_tokens"`
}

type RunUsage struct {
	RunID            string   `json:"run_id"`
	WorkflowID       string   `json:"workflow_id"`
	WorkflowType     string   `json:"workflow_type"`
	InputTokens      int64    `json:"input_tokens"`
	OutputTokens     int64    `json:"output_tokens"`
	TotalTokens      int64    `json:"total_tokens"`
	EstimatedCostUSD float64  `json:"estimated_cost_usd"`
	Models           []string `json:"models"`
}

type ModelUsage struct {
	Reference        string   `json:"reference"`
	InputTokens      int64    `json:"input_tokens"`
	OutputTokens     int64    `json:"output_tokens"`
	EstimatedCostUSD *float64 `json:"estimated_cost_usd"`
}

func estimatedUsageCost(reference string, input, output int64) (float64, bool) {
	price, ok := modelcatalog.Lookup(reference)
	if !ok {
		return 0, false
	}
	return price.Cost(input, output), true
}

// UsageForProject reports only rows visible through the active organization
// transaction, preserving the same RLS boundary as the rest of the store.
func (s *Store) UsageForProject(ctx context.Context, projectID string) (ProjectUsage, error) {
	result := ProjectUsage{
		Orchestration: ProjectOrchestration{Orchestrator: "Rori", WorkflowEngine: "Temporal", WorkflowTypes: []string{}, OpenClaw: false, Hermes: false},
		Runs:          []RunUsage{}, Models: []ModelUsage{}, RateCard: modelcatalog.RateCard,
		CostNote: "Estimate from saved input/output tokens; excludes cached-token adjustments, tool fees, taxes, credits, and provider rounding.",
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1 OR ref=$1", projectID).Scan(&projectID); err != nil {
			return err
		}
		runRows, err := tx.Query(ctx, "SELECT id,workflow_id,COALESCE(NULLIF(config->>'workflow_type',''),workflow_name) FROM runs WHERE project_id=$1 ORDER BY created_at", projectID)
		if err != nil {
			return err
		}
		runIndex := map[string]int{}
		workflowSeen := map[string]bool{}
		for runRows.Next() {
			var usage RunUsage
			if err = runRows.Scan(&usage.RunID, &usage.WorkflowID, &usage.WorkflowType); err != nil {
				runRows.Close()
				return err
			}
			usage.Models = []string{}
			runIndex[usage.RunID] = len(result.Runs)
			result.Runs = append(result.Runs, usage)
			if !workflowSeen[usage.WorkflowType] {
				workflowSeen[usage.WorkflowType] = true
				result.Orchestration.WorkflowTypes = append(result.Orchestration.WorkflowTypes, usage.WorkflowType)
			}
		}
		if err = runRows.Err(); err != nil {
			return err
		}
		runRows.Close()

		rows, err := tx.Query(ctx, `SELECT r.id,
		 COALESCE(CASE WHEN g.fallback_index>0 THEN r.config->'fallback_models'->g.role->>(g.fallback_index-1) END,
		  NULLIF(r.config->'role_models'->>g.role,''),r.config->>'model','unknown') model_reference,
		 COALESCE(sum(a.input_tokens),0)::bigint,COALESCE(sum(a.output_tokens),0)::bigint
		 FROM runs r JOIN generations g ON g.run_id=r.id
		 JOIN job_attempts a ON a.run_id=g.run_id AND a.step=g.step AND a.status='completed'
		 WHERE r.project_id=$1 GROUP BY r.id,model_reference ORDER BY r.id,model_reference`, projectID)
		if err != nil {
			return err
		}
		defer rows.Close()
		models := map[string]*ModelUsage{}
		for rows.Next() {
			var runID, reference string
			var input, output int64
			if err = rows.Scan(&runID, &reference, &input, &output); err != nil {
				return err
			}
			index, ok := runIndex[runID]
			if !ok {
				continue
			}
			cost, priced := estimatedUsageCost(reference, input, output)
			run := &result.Runs[index]
			run.InputTokens += input
			run.OutputTokens += output
			run.EstimatedCostUSD += cost
			run.Models = append(run.Models, reference)
			model := models[reference]
			if model == nil {
				model = &ModelUsage{Reference: reference}
				models[reference] = model
			}
			model.InputTokens += input
			model.OutputTokens += output
			if priced {
				if model.EstimatedCostUSD == nil {
					model.EstimatedCostUSD = new(float64)
				}
				*model.EstimatedCostUSD += cost
			} else {
				result.Totals.UnpricedInputTokens += input
				result.Totals.UnpricedOutputTokens += output
			}
		}
		if err = rows.Err(); err != nil {
			return err
		}
		for i := range result.Runs {
			result.Runs[i].TotalTokens = result.Runs[i].InputTokens + result.Runs[i].OutputTokens
			result.Totals.InputTokens += result.Runs[i].InputTokens
			result.Totals.OutputTokens += result.Runs[i].OutputTokens
			result.Totals.EstimatedCostUSD += result.Runs[i].EstimatedCostUSD
		}
		result.Totals.TotalTokens = result.Totals.InputTokens + result.Totals.OutputTokens
		modelNames := make([]string, 0, len(models))
		for name := range models {
			modelNames = append(modelNames, name)
		}
		sort.Strings(modelNames)
		for _, name := range modelNames {
			result.Models = append(result.Models, *models[name])
		}
		return nil
	})
	return result, normalize(err)
}
