import { Bot, CheckCircle2, ClipboardCheck, ClipboardList, FileText, Gavel, GitBranch, Hourglass, Laptop, ListTodo, Rocket, ShieldCheck, Target, type LucideIcon } from "lucide-react";
import type { ProjectBoardSnapshot } from "@/services/project-board";
import type { Severity } from "@/types/control-plane";

export type ColumnID = "planned" | "active" | "approval" | "done" | "blocked";

export interface BoardItem {
  id: string; ref: string; title: string; detail: string; kind: string; status: string;
  column: ColumnID; href: string; secondaryHref?: string; updatedAt: string; runID?: string; orchestration: string;
}

export const boardColumns: Array<{ id: ColumnID; label: string; description: string; icon: LucideIcon }> = [
  { id: "planned", label: "Planned", description: "Defined work ready to be scheduled", icon: ListTodo },
  { id: "active", label: "In progress", description: "Queued, running, or provider-waiting", icon: Rocket },
  { id: "approval", label: "Waiting approval", description: "No authority until the owner decides", icon: ClipboardCheck },
  { id: "done", label: "Done", description: "Completed or explicitly accepted", icon: CheckCircle2 },
  { id: "blocked", label: "Blocked / failed", description: "Needs intervention or replanning", icon: Hourglass },
];

const running = new Set(["queued", "dispatched", "running", "waiting_provider", "cancel_requested"]);
const blocked = new Set(["failed", "canceled", "rejected", "denied"]);
const completed = new Set(["completed", "accepted", "approved", "superseded"]);

function statusColumn(status: string): ColumnID {
  if (status === "proposed" || status === "pending" || status === "approval_required") return "approval";
  if (running.has(status)) return "active";
  if (blocked.has(status)) return "blocked";
  if (completed.has(status)) return "done";
  return "planned";
}

export function boardSeverity(status: string): Severity {
  if (blocked.has(status)) return "critical";
  if (status === "waiting_provider" || status === "cancel_requested") return "elevated";
  if (running.has(status)) return "warning";
  if (status === "proposed" || status === "pending" || status === "approval_required") return "restricted";
  if (completed.has(status)) return "safe";
  return "inactive";
}

export const boardIcons: Record<string, LucideIcon> = {
  objective: Target, decision: Gavel, approval: ShieldCheck, mission: Rocket, specialist: Bot,
  "device job": Laptop, input: FileText, task: ClipboardList, subtask: GitBranch, project: Target,
};

export const formatBoardTokens = (value: number) => value >= 1_000_000 ? `${(value / 1_000_000).toFixed(2)}M` : value >= 1_000 ? `${(value / 1_000).toFixed(1)}K` : value.toLocaleString();
export const formatBoardMoney = (value: number) => value < .01 && value > 0 ? `$${value.toFixed(4)}` : `$${value.toFixed(2)}`;
export const boardWords = (value: string) => value.replaceAll("_", " ");

export function projectBoardItems(board: ProjectBoardSnapshot): BoardItem[] {
  const linkedRuns = new Set(board.work.flatMap((record) => record.run_id ? [record.run_id] : []));
  const items: BoardItem[] = [];
  for (const objective of board.objectives) items.push({ id: objective.id, ref: objective.ref, title: objective.title, detail: objective.description || "Project objective", kind: "objective", status: objective.status, column: objective.status === "active" ? "planned" : statusColumn(objective.status), href: `/projects?selected=${board.project.id}`, updatedAt: objective.updated_at, orchestration: "Project plan" });
  for (const record of board.work) items.push({ id: record.id, ref: record.ref, title: record.title, detail: record.kind === "input" ? record.brief.source : record.brief.outcome, kind: record.kind, status: record.status, column: statusColumn(record.status), href: `/work?selected=${record.id}`, secondaryHref: record.run_id ? `/missions?run=${record.run_id}` : undefined, updatedAt: record.created_at, runID: record.run_id ?? undefined, orchestration: record.run_id ? "Rori · Temporal" : "Not launched" });
  for (const run of board.runs.filter((record) => !linkedRuns.has(record.id))) items.push({ id: run.id, ref: run.id.slice(0, 12), title: run.message, detail: run.error || "Direct project mission", kind: "mission", status: run.status, column: statusColumn(run.status), href: `/missions?run=${run.id}`, secondaryHref: `/traces?run=${run.id}`, updatedAt: run.updated_at ?? run.created_at, runID: run.id, orchestration: "Rori · Temporal" });
  for (const job of board.jobs) items.push({ id: job.id, ref: job.ref, title: job.objective, detail: `${job.assigned_role} specialist assigned by Rori`, kind: "specialist", status: job.status, column: statusColumn(job.status), href: `/missions?run=${job.run_id}`, secondaryHref: `/traces?run=${job.run_id}`, updatedAt: job.updated_at, runID: job.run_id, orchestration: "Rori delegation" });
  for (const decision of board.decisions) items.push({ id: decision.id, ref: decision.ref, title: decision.title, detail: decision.recommendation, kind: "decision", status: decision.status, column: statusColumn(decision.status), href: "/decisions", secondaryHref: decision.run_id ? `/replay?run=${decision.run_id}` : undefined, updatedAt: decision.updated_at, runID: decision.run_id ?? undefined, orchestration: decision.run_id ? "Rori proposal" : "Owner record" });
  for (const approval of board.approvals) items.push({ id: approval.id, ref: approval.ref, title: approval.action, detail: approval.justification || `${approval.resource_type}:${approval.resource_id}`, kind: "approval", status: approval.status, column: "approval", href: "/approvals", updatedAt: approval.updated_at, orchestration: "Policy gate" });
  for (const job of board.deviceJobs) items.push({ id: job.id, ref: job.ref, title: job.action, detail: `Computer ${job.device_id.slice(0, 10)} · ${job.required_capability}`, kind: "device job", status: job.status, column: statusColumn(job.status), href: "/devices", updatedAt: job.updated_at, orchestration: "Rori device workflow" });
  return items.sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt));
}
