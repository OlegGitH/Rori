export type BatchStatus = "paused" | "running" | "stopped" | "completed" | "expired";
export interface BatchCandidate { id: string; ref: string; title: string; project_id: string | null; project_title: string }
export interface BatchItem { work_id: string; ref: string; title: string; run_id: string | null; status: string }
export interface ExecutionBatch {
 id: string; title: string; mode: "chunk" | "window"; hours: number; concurrency: number;
 pause_on_failure: boolean; status: BatchStatus; created_by: string; started_at: string | null;
 deadline_at: string | null; last_error: string; created_at: string; items: BatchItem[];
 recorded_tokens: number; recorded_cost_usd: number; unpriced_attempts: number;
}
export interface CreateBatch { title: string; mode: "chunk" | "window"; hours: number; concurrency: number; pause_on_failure: boolean; work_ids: string[] }
export type BatchAction = "start" | "resume" | "pause" | "stop" | "cancel-active";
