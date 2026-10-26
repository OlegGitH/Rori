export type ProjectScanKind = "tasks" | "spend" | "security";
export interface ProjectScanConfig {
  name: string; kind: ProjectScanKind; enabled: boolean; project_ids: string[];
  interval_minutes: number; lookback_hours: number; stale_hours: number; cost_threshold_usd: number;
}
export interface ProjectScanAgent extends ProjectScanConfig {
  id: string; next_scan_at: string; requested_at: string | null; lease_until: string | null;
  last_scanned_at: string | null; last_error: string;
  status: "running" | "recovering" | "queued" | "scheduled" | "paused";
}
export interface ProjectScanObservation {
  project_id: string; ref: string; title: string; status: "healthy" | "attention";
  summary: string; record_ids: string[]; active_runs: number; failed_runs: number;
  stale_runs: number; planned_tasks: number; pending_approvals: number; open_findings: number;
  severe_findings: number; tokens: number; estimated_cost_usd: number; unpriced_tokens: number;
}
export interface ProjectScanReport {
  id: string; agent_id: string; agent_name: string; kind: ProjectScanKind;
  status: "healthy" | "attention" | "failed"; projects: ProjectScanObservation[];
  error: string; started_at: string; completed_at: string;
}
export interface ProjectScanService {
  agents(): Promise<ProjectScanAgent[]>;
  reports(agentID?: string): Promise<ProjectScanReport[]>;
  save(config: ProjectScanConfig, id?: string): Promise<{ id: string }>;
  remove(id: string): Promise<void>;
  scan(id: string): Promise<{ agent_id: string; status: string }>;
}
