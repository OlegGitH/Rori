export interface AlienAgentInput {
  name: string; provider: string; runtime: string; model: string; project_ids: string[]; max_concurrency: number;
}
export interface AlienAgent extends AlienAgentInput { id: string; ref: string; status: "active" | "suspended" | "revoked"; created_at: string }
export interface AlienTaskInput { agent_id: string; project_id: string; work_id: string; title: string; instructions: string; criteria: string[]; collaborators: string[]; operation_key: string }
export interface AlienTask extends AlienTaskInput { id: string; ref: string; status: "queued" | "running" | "awaiting_review" | "accepted" | "canceled"; context: Record<string, unknown>; lease_until: string | null; lease_active?: boolean; created_at: string; updated_at: string }
export interface AlienToken { id: string; token?: string; expires_at: string; revoked_at: string | null }
export interface AlienProgress { runtime_manifest?: {runtime:string;worker_id:string;attempt_id:string;phase:string;session_id?:string;tokens_observed?:number;workspace_ref:string;mode:string;policy_version:number;changed_files?:string[]}; summary: string; next_steps?: string; artifacts?: string[]; tests?: string[]; tokens?: number; cost_usd?: number; usage_reported?: boolean }
export interface AlienEntry { id: string; kind: "checkpoint" | "report" | "review" | "handover"; payload: AlienProgress & { decision?: string; note?: string; agent_id?: string; expected_agent_id?: string }; actor: string; created_at: string }
export interface AlienProjectContent { goal: string; rules: string; architecture: string; setup: string; current_state: string; next_steps: string; references: string[] }
export interface AlienProjectRevision { id: string; project_id: string; version: number; content: AlienProjectContent; actor: string; created_at: string }
export interface AlienProjectBundle { current: AlienProjectRevision | null; recent: { task_id: string; ref: string; title: string; status: string; agent_id: string; entry_id: string; kind: string; actor: string; payload: AlienProgress; created_at: string }[]; trust: string }
export interface AlienContext { task: AlienTask; entries: AlienEntry[]; project_context?: AlienProjectBundle }
export interface AlienService {
  agents(): Promise<AlienAgent[]>; createAgent(input: AlienAgentInput): Promise<{ id: string }>;
  status(id: string, status: AlienAgent["status"]): Promise<void>;
  tokens(id: string): Promise<AlienToken[]>; issueToken(id: string, hours: number): Promise<AlienToken>;
  revokeToken(agentID: string, tokenID: string): Promise<void>;
  tasks(): Promise<AlienTask[]>; assign(input: AlienTaskInput): Promise<{ id: string }>;
  context(id: string): Promise<AlienContext>;
  review(id: string, reportID: string, decision: "accept" | "request_changes", note: string, key: string): Promise<void>;
  cancel(id: string): Promise<void>;
  projectContext(project: string): Promise<AlienProjectBundle>;
  saveProjectContext(project: string, content: AlienProjectContent, version: number, key: string): Promise<AlienProjectRevision>;
  handover(id: string, agent: string, expectedAgent: string, note: string, key: string): Promise<void>;
}
