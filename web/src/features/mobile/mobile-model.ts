import type { AuthUser } from "@/lib/auth";
import type { BackendDevice, ControlPlaneSnapshot } from "@/types/control-plane";
import type { WorkRecord } from "@/types/work";

export const mobileSections = ["overview", "projects", "work", "approvals", "devices"] as const;
export type MobileSection = typeof mobileSections[number];
export const activeMobileRun = (status: string) => ["queued", "running", "waiting_provider"].includes(status);
export const canMobileOperate = (user: AuthUser | null) => !!user && user.status === "active" && ["admin", "operator"].includes(user.role) && Boolean(user.permissions?.includes("write") || user.permissions?.includes("admin"));
export const canMobileAdminister = (user: AuthUser | null) => !!user && user.status === "active" && user.role === "admin" && Boolean(user.permissions?.includes("admin"));

export function mobileSnapshotFresh(snapshot: ControlPlaneSnapshot, online: boolean | null, now: number | null) {
  const saved = Date.parse(snapshot.fetchedAt);
  // Allow the response to arrive just after the browser's five-second clock tick.
  return online === true && now !== null && snapshot.source === "live" && snapshot.backendStatus === "healthy" && Number.isFinite(saved) && saved <= now + 5_000 && now - saved <= 15_000;
}

export function deviceHeartbeat(device: BackendDevice, now: number | null) {
  if (device.status !== "active") return device.status;
  const seen = device.last_seen_at ? Date.parse(device.last_seen_at) : NaN;
  if (now === null || !Number.isFinite(seen)) return "Not confirmed";
  return now >= seen && now - seen <= 120_000 ? "Recent heartbeat" : "Stale heartbeat";
}

export function mobileViewModel(snapshot: ControlPlaneSnapshot, work: WorkRecord[], projectID: string) {
  const scope = (id: string | null | undefined) => !projectID || id === projectID;
  const runs = snapshot.records.runs.filter((run) => scope(run.project_id)).toSorted((a, b) => (b.updated_at ?? b.created_at).localeCompare(a.updated_at ?? a.created_at));
  const workItems = work.filter((item) => ["task", "subtask"].includes(item.kind) && scope(item.project_id));
  const runStatuses = new Map(snapshot.records.runs.map((run) => [run.id, run.status]));
  const statusOf = (item: WorkRecord) => (item.run_id && runStatuses.get(item.run_id)) || item.status;
  const approvals = snapshot.approvals.filter((approval) => approval.status === "pending" && scope(approval.projectId));
  const usage = (snapshot.projectUsage ?? []).filter((item) => scope(item.project_id));
  const runIDs = new Set(runs.map((run) => run.id));
  return {
    projects: snapshot.records.projects.filter((project) => project.status !== "archived" && scope(project.id)),
    runs, approvals, workItems, statusOf,
    activeRuns: runs.filter((run) => activeMobileRun(run.status)),
    completed: workItems.filter((item) => statusOf(item) === "completed"),
    planned: workItems.filter((item) => !item.run_id),
    tokens: usage.reduce((total, item) => total + item.total_tokens, 0),
    cost: usage.reduce((total, item) => total + item.estimated_cost_usd, 0),
    usage,
    events: snapshot.records.events.filter((event) => !projectID || (!!event.run_id && runIDs.has(event.run_id))).toSorted((a, b) => b.created_at.localeCompare(a.created_at)).slice(0, 5),
  };
}
