export interface SessionWorker {
 project_id?:string;
 observed_tokens_total?:number;observed_token_chunks?:number;
 id:string;agent_id:string;name:string;runtime:"codex"|"claude"|"gemini";version:string;account_ref:string;workspace_ref:string;
 model?:string;host_ref?:string;
 requested_mode:"read-only"|"workspace-write";allowed_mode:"read-only"|"workspace-write";
 hours:number;max_tasks:number;max_chunks:number;chunk_minutes:number;tasks_started:number;
 desired_state:"running"|"paused"|"stopped";observed_state:string;waiting_reason:string;policy_version:number;retry_version:number;
 last_seen:string;started_at:string|null;deadline_at:string|null;current_task_id:string|null;current_attempt_id:string|null;quota_until:string|null;quota_blocked:boolean;
}
export type SessionWorkerAction="resume"|"pause"|"stop"|"retry"|"allow-edits"|"read-only";

export interface RuntimeFallbackInput {
 target_worker_id:string;enabled:boolean;on_worker_loss:boolean;hours:number;max_transfers:number;base_version:number;operation_key:string;
}
export interface RuntimeFallback {
 source_worker_id:string;target_worker_id:string;enabled:boolean;on_worker_loss:boolean;hours:number;expires_at:string;max_transfers:number;transfers:number;version:number;outcome:string;checked_at:string|null;
}
