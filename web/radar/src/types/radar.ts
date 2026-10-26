export type RadarDirection = "strongly_strengthening" | "strengthening" | "stable" | "weakening" | "strongly_weakening" | "newly_emerging" | "invalidated" | "resolved";
export type RadarClassification = "FACT" | "REPORTED_CLAIM" | "ANALYSIS" | "FORECAST" | "UNCERTAIN";

export interface RadarCounts {
  active_events: number;
  active_forecasts: number;
  new_signals: number;
  strengthened_forecasts: number;
  weakened_forecasts: number;
  invalidated_forecasts: number;
}

export interface RadarDomain {
  slug: string; name: string; direction: RadarDirection; confidence: number; impact: number; velocity: number;
  active_signals?: number; active_forecasts?: number; most_important_change: string; updated_at: string;
}

export interface RadarForecastSummary {
  id: string; ref: string; slug: string; title: string; statement: string; domain: string; time_horizon: "near" | "medium" | "long";
  target_date: string; confidence: number; previous_confidence: number | null; status: string; impact: number;
  assumptions: string[]; falsification_conditions: string[]; confirmation_conditions: string[]; final_outcome: string;
  evidence_for_count?: number; evidence_against_count?: number; created_at: string; updated_at: string;
}

export interface RadarDevelopment {
  id: string; ref: string; slug: string; title: string; summary: string; fact_summary: string; analysis: string; domain: string;
  start_date: string; status: string; classification: RadarClassification; importance_score: number; confidence: number; source_count: number;
  forecast: Pick<RadarForecastSummary, "id" | "ref" | "title" | "status" | "confidence" | "previous_confidence"> | null;
  image_url: string; image_alt: string; image_attribution: string; image_source_url: string; image_license: string; image_kind: "editorial" | "illustration" | "none";
}

export interface RadarForecastChange {
  id?: string; forecast_id?: string; ref: string; slug?: string; title: string; domain: string; status: string;
  previous_confidence: number | null; confidence: number; delta: number; reason: string; opposing_evidence?: string[]; changed_at: string;
}

export interface RadarReportSummary { id: string; ref: string; title: string; week_ending: string; executive_summary: string; published_at: string }

export interface RadarOverview {
  generated_at: string; dataset: "seeded_milestone_1"; period: string; last_analysis: string; next_analysis: string | null;
  counts: RadarCounts; domains: RadarDomain[]; developments: RadarDevelopment[]; forecast_changes: RadarForecastChange[]; latest_report: RadarReportSummary;
}

export interface RadarEventSummary {
  id: string; ref: string; slug: string; title: string; summary: string; fact_summary: string; analysis: string; domain: string; subdomain: string;
  event_type: string; start_date: string; end_date: string | null; status: string; classification: RadarClassification;
  countries: string[]; companies: string[]; organizations: string[]; technologies: string[]; importance_score: number; novelty_score: number;
  systemic_impact_score: number; confidence: number; unknowns: string[]; watch_next: string[]; source_count: number;
  forecast?: (Pick<RadarForecastSummary, "id" | "ref" | "slug" | "title" | "status" | "confidence" | "previous_confidence">) | null;
  image_url: string; image_alt: string; image_attribution: string; image_source_url: string; image_license: string; image_kind: "editorial" | "illustration" | "none";
  created_at: string; updated_at: string;
}

export interface RadarLiveNewsItem {
  id: string; url: string; title: string; summary: string; publisher: string; domain: string; language: string;
  published_at: string; retrieved_at: string; image_url: string; image_alt: string; image_attribution: string;
  image_source_url: string; image_license: string; image_validated: boolean;
}

export interface RadarRefreshRun {
  id: string; ref: string; status: "running" | "completed" | "failed"; provider: string; jarvis_run_id: string | null;
  jarvis_run_status: string | null; jarvis_review: string | null; item_count: number; summary: string; error: string; started_at: string; completed_at: string | null;
}

export interface RadarRefreshState {
  generated_at: string; last_successful_check: string | null; latest_refresh: RadarRefreshRun | null; news: RadarLiveNewsItem[];
}

export interface RadarSource {
  id: string; publisher: string; url: string; headline: string; author: string; publication_date: string; retrieved_at: string;
  source_type: string; credibility_class: string; primary_or_secondary: string; independence_group: string; archive_hash: string; quoted_fact: string;
}

export interface RadarSignal {
  id: string; ref: string; slug: string; title: string; description: string; strength: number; direction: string; novelty: number; confidence: number; last_updated: string;
}

export interface RadarEventDetail extends RadarEventSummary {
  domain_name: string; sources: RadarSource[]; signals: RadarSignal[];
  forecasts: Array<Pick<RadarForecastSummary, "id" | "ref" | "slug" | "title" | "statement" | "status" | "confidence" | "time_horizon" | "target_date">>;
  related_events: Array<Pick<RadarEventSummary, "id" | "ref" | "slug" | "title" | "start_date" | "classification">>;
}

export interface RadarForecastUpdate {
  id: string; previous_confidence: number | null; confidence: number; status: string; reason: string; opposing_evidence: string[]; created_at: string;
}

export interface RadarForecastEvidence {
  id: string; stance: "supports" | "contradicts"; claim: string; quality_score: number; independence_group: string;
  source_id: string | null; event_id: string | null; publisher: string | null; source_url: string | null; created_at: string;
}

export interface RadarForecastDetail extends RadarForecastSummary {
  domain_name: string; history: RadarForecastUpdate[]; evidence: RadarForecastEvidence[];
  events: Array<Pick<RadarEventSummary, "id" | "ref" | "slug" | "title" | "start_date" | "classification" | "importance_score">>;
  signals: Array<Pick<RadarSignal, "id" | "ref" | "slug" | "title" | "direction" | "strength" | "confidence">>;
  trends: Array<{ id: string; ref: string; slug: string; title: string; status: string; velocity: number; confidence: number }>;
  outcome: { outcome: string; resolution: string; resolved_at: string; score: number | null } | null;
}

export interface RadarChanges {
  period: string; since: string; generated_at: string; new: RadarForecastChange[]; strengthened: RadarForecastChange[];
  weakened: RadarForecastChange[]; invalidated: RadarForecastChange[]; confirmed: RadarForecastChange[];
  surprises: Array<{ id: string; ref: string; slug: string; title: string; domain: string; start_date: string; novelty_score: number; importance_score: number; classification: RadarClassification }>;
}

export interface RadarWeeklyReport extends RadarReportSummary {
  sections: {
    important_developments: string[]; new_predictions: string[]; strengthened_predictions: string[]; weakened_predictions: string[];
    invalidated_predictions: string[]; unexpected_signals: string[]; near_term_outlook: string; medium_term_outlook: string;
    long_term_outlook: string; watch_next: string[];
  };
  created_at: string;
}

export interface RadarTopic {
  domain: RadarDomain; events: RadarEventSummary[]; signals: RadarSignal[];
  trends: Array<{ id: string; ref: string; slug: string; title: string; description: string; status: string; velocity: number; evidence_strength: number; confidence: number; time_horizon: string }>;
  forecasts: RadarForecastSummary[];
}
