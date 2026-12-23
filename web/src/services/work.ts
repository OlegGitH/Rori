import type { CreateWork, WorkRecord, WorkRun } from "@/types/work";

export interface WorkService {
  list(offset?: number): Promise<WorkRecord[]>;
  get(id: string): Promise<WorkRecord>;
  create(input: CreateWork, key: string): Promise<WorkRecord>;
  launch(id: string): Promise<WorkRun>;
}
async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`/api/control-plane/work${path}`, { ...init, cache: "no-store", headers: { "Content-Type": "application/json", ...init?.headers } });
  const data = await response.json();
  if (!response.ok) throw new Error(data.error ?? `Work request failed (${response.status})`);
  return data as T;
}
export const workService: WorkService = {
  list: (offset = 0) => request(`?offset=${offset}`),
  get: (id) => request(`/${encodeURIComponent(id)}`),
  create: (input, key) => request("", { method: "POST", headers: { "Idempotency-Key": key }, body: JSON.stringify(input) }),
  launch: (id) => request(`/${encodeURIComponent(id)}/launch`, { method: "POST" }),
};
