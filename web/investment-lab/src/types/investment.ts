export type IdeaKind = "pattern" | "logic" | "idea";
export interface IdeaContent {
  kind: IdeaKind; universe: string; horizon: string; hypothesis: string;
  logic: string; evidence: string; risks: string; invalidation: string;
  next_check: string; sources: string[]; origin: "manual" | "example";
}
export interface IdeaInput { title: string; content: IdeaContent }
export interface InvestmentTracking {
  data_state: string; data_provider: string | null; model_state: string; model: string | null;
  last_synced_at: string | null; last_analysis_at: string | null;
  price_outlook: string; upside_probability: number | null; previous_upside_probability: number | null;
  analysis_confidence: number | null; confidence_method: string | null;
  horizon: string; status_checked_at: string; reason: string;
}
export interface InvestmentIdea extends IdeaInput {
  id: string; ref: string; project_id: string; status: "research"; created_at: string; tracking?: InvestmentTracking;
}
export interface ResearchProject {
  id: string; ref: string; title: string; development_status: string;
  deployment_status: string; version: string;
}
export interface IdeaService {
  create(input: IdeaInput, operationKey: string): Promise<InvestmentIdea>;
  status(id: string): Promise<InvestmentTracking>;
}
