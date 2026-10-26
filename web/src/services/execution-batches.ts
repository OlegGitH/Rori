import type { BatchAction, BatchCandidate, CreateBatch, ExecutionBatch } from "@/types/execution-batches";
export interface ExecutionBatchService {
 list(): Promise<ExecutionBatch[]>;
 eligible(): Promise<BatchCandidate[]>;
 create(input: CreateBatch, key: string): Promise<ExecutionBatch>;
 control(id: string, action: BatchAction): Promise<ExecutionBatch>;
}
async function request<T>(path: string, init?: RequestInit): Promise<T> {
 const response = await fetch(`/api/control-plane/execution-batches${path}`, { cache: "no-store", ...init, headers: { "Content-Type": "application/json", ...init?.headers } });
 const data = await response.json(); if (!response.ok) throw new Error(data.error ?? "Queue request failed"); return data as T;
}
export const executionBatchService: ExecutionBatchService = {
 list: () => request(""), eligible: () => request("/eligible"),
 create: (input, key) => request("", {method:"POST",headers:{"Idempotency-Key":key},body:JSON.stringify(input)}),
 control: (id, action) => request(`/${encodeURIComponent(id)}/${action}`, {method:"POST"}),
};
