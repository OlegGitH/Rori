export type Severity = "safe" | "info" | "warning" | "elevated" | "critical" | "restricted" | "inactive";
export type AgentStatus = "active" | "idle" | "suspended" | "quarantined" | "offline" | "failed";
export type AuthorityLevel = "Allowed" | "Limited" | "Restricted" | "Denied" | "Approval Required";

export interface ScoreFactor { label: string; points: number }
export interface TrustScore { id: string; label: string; kind: string; risk: number; risk_factors: ScoreFactor[]; trust: number | null; trust_factors: ScoreFactor[]; samples: number }

export interface Agent {
  id: string; name: string; type: string; status: AgentStatus;
  /** Computed by the backend from grants and recorded behavior; trust is
   *  null until the identity has enough outcomes to judge. */
  riskScored?: boolean; risk: number; trust: number | null; riskFactors?: ScoreFactor[]; trustFactors?: ScoreFactor[]; samples?: number;
  authority: string; mission: string; task: string; model: string; cost: number; owner: string;
  environment: string; lastActive: string; version: string; runtime: string; publicKey: string;
  attestation: "Not attested" | "Verified" | "Pending verification" | "Suspended" | "Expired" | "Revoked" | "Untrusted";
  runId?: string;
}
export interface Mission {
  id: string; name: string; status: string; owner: string; coordinator: string; agents: number;
  completion: number; risk: number; tokens: string; runtime: string;
  /** Saved jobs of this run that ended as failed; a run can still complete without them. */
  failedJobs?: number;
  sessionId?: string; answer?: string; error?: string; createdAt?: string;
  model?: string; roleModels?: Record<string, string>; complexity?: string; complexityScore?: number; reasoningEffort?: string;
}
export interface ActivityEvent {
  id: string; time: string; agent: string; action: string; resource: string; policy: string;
  risk: number; mission: string; severity: Severity;
}
export interface Approval {
  id: string; agent: string; mission: string; action: string; reason: string; target: string;
  risk: number; blastRadius: string; sensitivity: string; impact: string; reversible: boolean;
	confidence: number | null; evidence: number; status: "pending" | "approved" | "denied" | "sandboxed";
	recordId?: string; policy?: string; proposalHash?: string; projectId?: string;
  /** Exact immutable proposal, retained for informed human approval. */
  proposal?: Record<string, unknown>;
}
export interface AuthorityBranch { resource: string; icon: string; permissions: { name: string; level: AuthorityLevel }[] }
export interface ToolRecord {
  id: string; name: string; provider: string; protocol: string; capability: string; risk: number;
  permissions: string; agents: number; calls: string; failures: number; version: string; trust: number;
}
export interface DecisionCertificate {
  id: string; agent: string; mission: string; action: string; confidence: number | null; risk: number;
  blastRadius: string; policy: string; approval: string; result: string; hash: string; timestamp: string;
  recordId?: string; status?: "proposed" | "accepted" | "rejected" | "superseded";
}
export interface ControlPlaneSnapshot {
  backendStatus: "connecting" | "healthy" | "unavailable";
  fetchedAt: string;
  agents: Agent[];
  missions: Mission[];
  activities: ActivityEvent[];
  approvals: Approval[];
  certificates: DecisionCertificate[];
	devices: BackendDevice[];
	deviceJobs: BackendDeviceJob[];
  projectUsage?: ProjectUsageSummary[];
  records: {
    projects: BackendProjectRecord[]; objectives: BackendObjectiveRecord[];
    sessions: BackendSessionRecord[]; runs: BackendRunRecord[]; jobs: BackendJobRecord[];
    results: BackendResultRecord[]; evidence: BackendEvidenceRecord[]; artifacts: BackendArtifactRecord[]; decisions: BackendDecisionRecord[];
    events: BackendEventRecord[]; deviceReceipts: BackendDeviceReceiptRecord[];
  };
  totals: {
    sessions: number; runs: number; jobs: number; decisions: number;
		results: number; evidence: number; artifacts: number; devices: number; deviceJobs: number;
  };
}

export interface ProjectUsageSummary {
  project_id: string; project_ref: string; project_title: string;
  input_tokens: number; output_tokens: number; total_tokens: number; estimated_cost_usd: number;
  orchestrator: string; workflow_engine: string; workflow_types: string[];
}

export interface BackendSessionRecord { id: string; title: string; owner_id: string; created_at: string }
export type ProjectType = "general" | "software_delivery" | "research" | "security_operations" | "operations";
export interface BackendProjectRecord { id: string; ref: string; owner_id: string; title: string; description: string; status: "active" | "completed" | "archived"; project_type: ProjectType; development_status: "planning" | "development" | "testing" | "review" | "ready" | "maintenance" | "paused"; deployment_status: "not_deployed" | "deploying" | "online" | "degraded" | "failed" | "offline"; version: string; repository_url: string; application_url: string; logs_url: string; created_at: string; updated_at: string }
export interface BackendObjectiveRecord { id: string; ref: string; project_id: string | null; title: string; description: string; status: "active" | "completed" | "archived"; created_at: string; updated_at: string }
export interface BackendRunRecord {
  id: string; session_id: string; project_id: string | null; objective_id: string | null; status: string;
  message: string; answer: string; error: string; workflow_id: string; created_at: string; updated_at?: string;
  model?: string; role_models?: Record<string, string>; complexity?: string; complexity_score?: number; reasoning_effort?: string;
}
export interface BackendJobRecord {
  id: string; ref: string; run_id: string; objective: string; assigned_role: string; status: string;
  error: string; project_id?: string | null; result_id?: string | null; created_at: string; updated_at: string;
}
export interface BackendReportRecord { summary: string; findings: string[]; evidence: string[]; uncertainties: string[]; follow_ups: string[] }
export interface BackendResultRecord { id: string; job_id: string; report: BackendReportRecord; created_at: string }
export interface BackendEvidenceRecord { id: string; result_id: string; kind: "supplied" | "unverified_model_knowledge"; content: string; created_at: string }
export interface BackendArtifactRecord { id: string; run_id: string; job_id: string | null; kind: "report" | "answer"; content: string; created_at: string }
export interface BackendDecisionRecord { id: string; ref: string; project_id: string | null; run_id: string | null; title: string; recommendation: string; rationale: string; status: "proposed" | "accepted" | "rejected" | "superseded"; supersedes_id: string | null; accepted_at: string | null; created_at: string; updated_at: string; evidence_ids: string[]; result_ids: string[] }
export interface BackendEventRecord { id: number; run_id: string | null; seq: number | null; actor: string; type: string; record_id: string; outcome: string; data: unknown; created_at: string }
export interface BackendDeviceReceiptRecord { id: string; job_id: string; device_id: string; payload: Record<string, unknown>; payload_hash: string; signature: string; key_fingerprint: string; created_at: string }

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
export interface PlannedModule {
  slug: string; title: string; purpose: string; phase: string; status: string;
  capabilities: string[]; dependencies: string[]; entities: string[]; architecture: string[];
}
