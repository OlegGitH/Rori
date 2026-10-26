import type { ExecutionBatch } from "@/types/execution-batches";
export const terminalRun = (status: string) => ["completed", "failed", "canceled"].includes(status);
export function batchProgress(batch: ExecutionBatch) {
 const finished = batch.items.filter((item) => terminalRun(item.status)).length;
 const active = batch.items.filter((item) => item.run_id && !terminalRun(item.status)).length;
 return {finished, active, pending: batch.items.length - finished - active, percent: batch.items.length ? Math.round(finished / batch.items.length * 100) : 0};
}
export function windowRemaining(deadline: string | null, now: number): string {
 if (!deadline) return "No admission deadline";
 const seconds = Math.max(0, Math.ceil((Date.parse(deadline) - now) / 1000));
 return seconds ? `${Math.floor(seconds / 3600)}h ${Math.floor(seconds % 3600 / 60)}m remaining` : "Admission window ended";
}
