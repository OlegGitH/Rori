export interface BackendRun {
  id: string; session_id: string; project_id: string | null; objective_id: string | null;
  status: "queued" | "running" | "waiting_provider" | "cancel_requested" | "completed" | "failed" | "canceled";
  message: string; answer: string; error: string; workflow_id: string; created_at: string; updated_at?: string;
  model?: string; role_models?: Record<string, string>; complexity?: "quick" | "standard" | "hard"; complexity_score?: number; reasoning_effort?: string;
}
export interface BackendJob {
  id: string; ref: string; run_id: string; objective: string; assigned_role: "research" | "engineering" | "critic";
  status: "queued" | "running" | "waiting" | "completed" | "failed" | "canceled"; error: string;
  project_id?: string | null; result_id?: string | null; created_at: string; updated_at: string;
}
export interface BackendEvent {
  id: number; run_id: string | null; seq: number | null; actor: string; type: string;
  record_id: string; outcome: "succeeded" | "failed" | "canceled" | "requested"; data: unknown; created_at: string;
}
export interface BackendDecision {
  id: string; ref: string; project_id: string | null; run_id: string | null; title: string;
  recommendation: string; rationale: string; status: "proposed" | "accepted" | "rejected" | "superseded";
  supersedes_id: string | null; accepted_at: string | null; created_at: string; updated_at: string;
  evidence_ids: string[]; result_ids: string[];
}
export interface BackendApproval {
  id: string; ref: string; requested_by: string; action: string; resource_type: string; resource_id: string;
  proposal: Record<string, unknown>; proposal_hash: string; policy: string; risk_score: number;
  blast_radius: string; justification: string; status: "pending" | "approved" | "denied";
  decided_by: string | null; decided_at: string | null; device_job_id: string | null;
  created_at: string; updated_at: string;
}
export type ProjectType = "general" | "software_delivery" | "research" | "security_operations" | "operations";
export type DevelopmentStatus = "planning" | "development" | "testing" | "review" | "ready" | "maintenance" | "paused";
export type DeploymentStatus = "not_deployed" | "deploying" | "online" | "degraded" | "failed" | "offline";

export interface BackendProject {
  id: string; ref: string; owner_id: string; title: string; description: string;
  status: "active" | "completed" | "archived"; project_type: ProjectType;
  development_status: DevelopmentStatus; deployment_status: DeploymentStatus; version: string;
  repository_url: string; application_url: string; logs_url: string;
  created_at: string; updated_at: string;
}
export interface BackendObjective {
  id: string; ref: string; project_id: string | null; title: string; description: string;
  status: "active" | "completed" | "archived"; created_at: string; updated_at: string;
}

export interface BackendSession {
  id: string; title: string; owner_id: string; created_at: string;
}

export interface BackendReport {
  summary: string; findings: string[]; evidence: string[]; uncertainties: string[]; follow_ups: string[];
}

export interface BackendResult {
  id: string; job_id: string; report: BackendReport; created_at: string;
}

export interface BackendEvidence {
  id: string; result_id: string; kind: "supplied" | "unverified_model_knowledge";
  content: string; created_at: string;
}

export interface BackendArtifact {
  id: string; run_id: string; job_id: string | null; kind: "report" | "answer";
  content: string; created_at: string;
}

export interface BackendDeviceReceipt {
  id: string; job_id: string; device_id: string; payload: Record<string, unknown>;
  payload_hash: string; signature: string; key_fingerprint: string; created_at: string;
}

export interface BackendDevice {
	id: string; ref: string; name: string; hostname: string; platform: string; version: string;
	status: "pending" | "active" | "suspended" | "revoked"; capabilities: string[]; key_fingerprint: string;
	task_queue: string; connection_mode: "temporal_activity" | "https_pull"; last_seen_at: string | null;
	last_transfer_at: string | null; bytes_to_device: number; bytes_from_device: number; created_at: string; updated_at: string;
}

export interface BackendDeviceJob {
	id: string; ref: string; device_id: string; project_id: string | null; objective_id: string | null;
	action: "system.info" | "workspace.list" | "workspace.read" | "command.run"; required_capability: string;
	input: Record<string, unknown>; output: Record<string, unknown> | null;
	status: "queued" | "dispatched" | "running" | "cancel_requested" | "completed" | "failed" | "canceled";
	error: string; timeout_seconds: number; workflow_id: string; receipt_id: string | null;
	started_at: string | null; finished_at: string | null; created_at: string; updated_at: string;
}

export type BackendDeviceJobSubmission = BackendDeviceJob | BackendApproval;

export interface ProjectRunUsage {
	run_id: string; workflow_id: string; workflow_type: string;
	input_tokens: number; output_tokens: number; total_tokens: number;
	estimated_cost_usd: number; models: string[];
}

export interface ProjectModelUsage {
	reference: string; input_tokens: number; output_tokens: number; estimated_cost_usd: number | null;
}

export interface ProjectUsage {
	orchestration: {
		orchestrator: string; workflow_engine: string; workflow_types: string[];
		openclaw: boolean; hermes: boolean;
	};
	totals: {
		input_tokens: number; output_tokens: number; total_tokens: number; estimated_cost_usd: number;
		unpriced_input_tokens: number; unpriced_output_tokens: number;
	};
	runs: ProjectRunUsage[];
	models: ProjectModelUsage[];
	rate_card: string;
	cost_note: string;
}
