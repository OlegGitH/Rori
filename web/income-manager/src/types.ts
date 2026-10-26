export interface IncomeContent {
  category: "content" | "services" | "products" | "software";
  description: string; audience: string; monetization: string;
  units_low: number; units_high: number; price_pln: number;
  monthly_cost_pln: number; startup_cost_pln: number; weekly_hours: number;
  first_income: string; assumptions: string; risks: string;
  agents: string[]; steps: string[]; requirements: string[]; sources: string[];
  origin: "starter" | "manual";
}
export interface Opportunity { id: string; ref: string; project_id: string; title: string; created_at: string; content: IncomeContent }
export interface IncomeWork { id: string; ref: string; title: string; kind: "research" | "implementation"; opportunity_id: string; run_id: string; status: string; answer: string; error: string; created_at: string }
export interface Board {
  search_status?: "configured" | "not_connected" | "unknown";
  opportunities: Opportunity[]; work: IncomeWork[]; actual_revenue_pln: null;
  execution_mode: string;
  usage: { totals: { total_tokens: number; estimated_cost_usd: number; unpriced_input_tokens: number; unpriced_output_tokens: number }; orchestration: { orchestrator: string; workflow_engine: string } };
}
