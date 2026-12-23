export type ModelStatus = "unknown" | "available" | "degraded" | "exhausted" | "unavailable";
export type ModelMode = "auto" | "preferred" | "disabled";

/** A route's standing in one routing slot ("role/tier"), as the steward assessed it. */
export interface ModelAssessment {
  reference: string; quality: number; scored: number; samples: number; success_rate: number;
  cost_per_call_usd: number; priced: boolean; latency_ms: number; status: ModelStatus; eligible: boolean; reason?: string;
}

export interface ModelProfile {
  reference: string; provider: string; model: string;
  input_usd_per_m: number | null; output_usd_per_m: number | null; price_source: "builtin" | "operator" | "unknown";
  function_tools: boolean; mode: ModelMode; status: ModelStatus; status_reason: string;
  status_changed_at: string | null; last_probe_at: string | null; last_probe_ok: boolean | null;
  stats: Record<string, ModelAssessment>; updated_at: string;
}

export interface SlotPolicy { routes: string[]; explore?: string[] }
export interface ModelPolicyRecord { version: number; policy: { slots: Record<string, SlotPolicy> }; created_at: string; digest: string }

export interface BudgetSettings {
  run_usd: number | null; run_tokens: number | null; daily_usd: number | null; monthly_usd: number | null;
  provider_monthly_usd: Record<string, number>; exploration_rate: number;
}

export interface BudgetStatus {
  settings: BudgetSettings; configured: boolean; spent_today_usd: number; spent_month_usd: number;
  provider_month_usd: Record<string, number>; day_resets_at: string; month_resets_at: string; updated_by: string; updated_at: string | null;
}

export interface ModelOverview { profiles: ModelProfile[]; policies: ModelPolicyRecord[]; budget: BudgetStatus }

export interface ModelProfileUpdate { reference: string; mode?: ModelMode; input_usd_per_m?: number; output_usd_per_m?: number; reset_price?: boolean }
