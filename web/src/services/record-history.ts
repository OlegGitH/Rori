export const historyResources = ["projects", "objectives", "work_items", "sessions", "runs", "jobs", "results", "evidence", "artifacts", "decisions", "approvals", "devices", "device_jobs", "device_receipts", "events", "alien_tasks"] as const;
export type HistoryResource = typeof historyResources[number];
export type HistoryRecord = { id: string; ref?: string; created_at: string; [key: string]: unknown };
export interface RecordPage { resource: HistoryResource; items: HistoryRecord[]; has_more: boolean; next_cursor?: string; start_cursor: string; as_of: string; limit: number }
export interface HistoryFilter { resource: HistoryResource; query: string; project_id: string; status: string; limit: number }
export function recordHistoryURL(filter: HistoryFilter, cursor = "") {
  const params = new URLSearchParams({ limit: String(filter.limit) });
  for (const [key, value] of Object.entries({ query: filter.query, project_id: filter.project_id, status: filter.status, cursor })) if (value) params.set(key, value);
  return `/api/control-plane/record-history/${encodeURIComponent(filter.resource)}?${params}`;
}
export async function readRecordHistory(filter: HistoryFilter, cursor: string, signal?: AbortSignal): Promise<RecordPage> {
  const response = await fetch(recordHistoryURL(filter, cursor), { cache: "no-store", signal });
  const body = await response.json();
  if (!response.ok) throw new Error(body.error ?? `History request failed (${response.status})`);
  if (typeof body.start_cursor !== "string" || !body.start_cursor || body.resource !== filter.resource || !Array.isArray(body.items) || typeof body.has_more !== "boolean" || !Number.isFinite(Date.parse(body.as_of)) || (body.has_more && (typeof body.next_cursor !== "string" || !body.next_cursor))) throw new Error("The server returned an invalid history page");
  return body as RecordPage;
}
export function historyRecordTitle(record: HistoryRecord) {
  for (const key of ["title", "objective", "message", "recommendation", "name", "type", "action"]) if (typeof record[key] === "string" && record[key]) return String(record[key]);
  return record.ref ?? String(record.id);
}
export function historyRecordLink(resource: HistoryResource, record: HistoryRecord) {
  if (resource === "projects") return `/projects/${encodeURIComponent(record.id)}`;
  if (resource === "runs") return `/activity?run_id=${encodeURIComponent(record.id)}`;
  if (resource === "work_items") return null;
  if (resource === "devices") return "/devices";
  if (resource === "alien_tasks") return `/alien-agents#task=${encodeURIComponent(record.id)}`;
  return typeof record.run_id === "string" ? `/activity?run_id=${encodeURIComponent(record.run_id)}` : null;
}
