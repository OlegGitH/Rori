import { alienTaskStatus } from "@/features/alien-agents/alien-view-model";
import type { AlienAgent, AlienTask } from "@/types/alien-agents";
import type { Agent, ControlPlaneSnapshot } from "@/types/control-plane";
import type { Finding } from "@/types/platform";

export type FleetKind = "orchestrator" | "specialist" | "verifier" | "device" | "alien";
export type FleetStatus = "active" | "idle" | "awaiting_resume" | "offline" | "failed" | "suspended" | "quarantined" | "revoked";
export type IssueLevel = "critical" | "warning" | "info";
export type FleetFilter = "all" | "attention" | "active" | "idle" | "stopped" | "guests";

export interface FleetIssue { id: string; agentId: string; agentName: string; level: IssueLevel; title: string; detail: string; href: string }
export interface FleetRow {
  id: string; name: string; kind: FleetKind; typeLabel: string; status: FleetStatus;
  /** Null when the backend has not scored this identity; never invented. */
  risk: number | null; trust: number | null; samples: number;
  mission: string; task: string; lastActive: string; href: string; issues: FleetIssue[];
}
export interface FleetView {
  rows: FleetRow[]; issues: FleetIssue[];
  counts: Record<FleetFilter, number> & Record<IssueLevel, number>;
}
export interface GuestInventory { agents: AlienAgent[] | null; tasks: AlienTask[] | null }

const levelRank: Record<IssueLevel, number> = { critical: 0, warning: 1, info: 2 };
const statusRank: Record<FleetStatus, number> = { failed: 0, suspended: 1, quarantined: 2, awaiting_resume: 3, offline: 4, active: 5, idle: 6, revoked: 7 };
const stopped: FleetStatus[] = ["offline", "failed", "suspended", "quarantined"];
const findingLevel: Record<Finding["severity"], IssueLevel> = { critical: "critical", high: "critical", medium: "warning", low: "info" };
/** Risk at or above this band is surfaced as an issue; lower bands stay in the risk column. */
export const highRisk = 80;

export function ago(iso: string | null | undefined, now: number) {
  if (!iso) return "Never";
  const seconds = Math.max(0, Math.floor((now - Date.parse(iso)) / 1000));
  if (seconds < 60) return "just now";
  if (seconds < 3600) return `${Math.floor(seconds / 60)} min ago`;
  if (seconds < 86_400) return `${Math.floor(seconds / 3600)} h ago`;
  return `${Math.floor(seconds / 86_400)} d ago`;
}
/** Temporal wraps causes as "activity error (type: …, identity: …): cause (type: terminal, retryable: false): cause".
 *  Show the cause once; the mission page keeps the full message. */
export function readableError(message: string) {
  let text = message.trim();
  while (/^activity error \(type:[^)]*\):\s*/.test(text)) text = text.replace(/^activity error \(type:[^)]*\):\s*/, "");
  const annotation = text.indexOf(" (type: ");
  return (annotation > 0 ? text.slice(0, annotation) : text) || message;
}
const clip = (value: string, size = 160) => value.length > size ? `${value.slice(0, size - 1)}…` : value;
const label = (status: string) => status.replaceAll("_", " ");
const sentence = (value: string) => value ? value[0].toUpperCase() + value.slice(1) : value;

function kindOf(agent: Agent): FleetKind {
  if (agent.id === "agent-jarvis") return "orchestrator";
  if (agent.type === "Device Worker") return "device";
  return agent.type === "Verifier" ? "verifier" : "specialist";
}

/** Native identities: Rori, registered computers and specialist jobs. Issues
 *  come only from saved records: run and job errors, device heartbeats,
 *  backend risk scores. */
function nativeRow(agent: Agent, snapshot: ControlPlaneSnapshot, now: number): FleetRow {
  const kind = kindOf(agent);
  const issues: FleetIssue[] = [];
  const issue = (id: string, level: IssueLevel, title: string, detail: string, href = `/agents/${agent.id}`) => issues.push({ id: `${agent.id}:${id}`, agentId: agent.id, agentName: agent.name, level, title, detail: clip(detail), href });
  let status: FleetStatus = agent.status;
  let task = agent.task;
  if (kind === "orchestrator") {
    const run = snapshot.records.runs.find((item) => item.id === agent.runId);
    if (run?.status === "failed") issue("run-failed", "critical", "Latest run failed", run.error ? readableError(run.error) : "No error message was recorded.", `/missions?run=${run.id}`);
    if (run?.status === "waiting_provider") issue("run-provider", "warning", "Waiting for a model provider", "The latest run is paused until a configured provider is available.", `/missions?run=${run.id}`);
  } else if (kind === "device") {
    const device = snapshot.devices.find((item) => item.id === agent.id);
    if (device?.status === "revoked") { status = "revoked"; task = "Credentials revoked"; }
    else if (status === "offline") issue("offline", "warning", "Computer offline", `No heartbeat; last seen ${ago(device?.last_seen_at, now)}.`);
    else if (status === "suspended") issue("suspended", "critical", "Computer suspended", "It cannot run work until it is released on the Quarantine page.", "/security/quarantine");
    if (device?.status === "pending") { task = "Waiting for enrollment approval"; issue("pending", "info", "Enrollment pending", "Approve the enrollment before this computer can run work.", "/devices"); }
  } else {
    const job = snapshot.records.jobs.find((item) => item.id === agent.id);
    if (job?.status === "failed") {
      status = "failed";
      issue("failed", "critical", "Job failed", job.error ? readableError(job.error) : "No error message was recorded.", `/missions?run=${job.run_id}`);
    }
  }
  if (agent.risk >= highRisk) {
    const top = agent.riskFactors?.[0];
    issue("risk", "critical", "High risk score", `${agent.risk}/100${top ? ` · largest factor: ${top.label}` : ""}. Review its authority grants.`);
  }
  const typeLabel = kind === "orchestrator" ? "Orchestrator" : kind === "device" ? "Computer" : kind === "verifier" ? "Verifier" : "Specialist";
  // The mapper reports 0 for identities the backend has not scored; without any
  // recorded factor that is "no score", not a measured zero.
  const risk = agent.riskScored === false || (agent.riskScored === undefined && agent.risk === 0 && !agent.riskFactors?.length) ? null : agent.risk;
  return { id: agent.id, name: agent.name, kind, typeLabel, status, risk, trust: agent.trust, samples: agent.samples ?? 0, mission: agent.mission, task: sentence(task), lastActive: agent.lastActive === "—" || agent.lastActive === "Never" ? agent.lastActive : `${agent.lastActive} ago`, href: `/agents/${agent.id}`, issues };
}

/** Alien guests: presence comes from the database-computed lease, never from
 *  registration alone. */
function guestRow(agent: AlienAgent, tasks: AlienTask[], now: number): FleetRow {
  const own = tasks.filter((task) => task.agent_id === agent.id).sort((a, b) => Date.parse(b.updated_at) - Date.parse(a.updated_at));
  const running = own.filter((task) => task.status === "running");
  const issues: FleetIssue[] = [];
  const issue = (id: string, level: IssueLevel, title: string, detail: string, href: string) => issues.push({ id: `${agent.id}:${id}`, agentId: agent.id, agentName: agent.name, level, title, detail: clip(detail), href });
  const status: FleetStatus = agent.status === "revoked" ? "revoked" : agent.status === "suspended" ? "suspended"
    : running.some((task) => task.lease_active === true) ? "active" : running.some((task) => task.lease_active === false) ? "awaiting_resume" : "idle";
  if (agent.status === "suspended") issue("suspended", "warning", "Guest suspended", "New guest requests are blocked until an administrator restores it.", "/alien-agents");
  for (const task of running.filter((item) => item.lease_active === false)) {
    const href = `/alien-agents#task=${encodeURIComponent(task.id)}`;
    // A revoked guest can never reclaim; only an operator transfer or cancel moves the work.
    if (agent.status === "revoked") issue(`stranded:${task.id}`, "warning", "Assignment stranded on a revoked guest", `${task.ref} · ${task.title} continues only after an operator transfers or cancels it.`, href);
    else issue(`lease:${task.id}`, "warning", "Lease expired · awaiting resume", `${task.ref} · ${task.title}. Checkpoints are saved; the guest can reclaim it or an operator can transfer it.`, href);
  }
  for (const task of own.filter((item) => item.status === "awaiting_review")) issue(`review:${task.id}`, "info", "Report awaiting your review", `${task.ref} · ${task.title}`, `/alien-agents#task=${encodeURIComponent(task.id)}`);
  const focus = running[0] ?? own.find((task) => task.status === "awaiting_review") ?? own.find((task) => task.status === "queued");
  return {
    id: agent.id, name: agent.name, kind: "alien", typeLabel: `Alien guest · ${agent.runtime || agent.provider}`, status, risk: null, trust: null, samples: 0,
    mission: focus ? `${focus.ref} · ${focus.title}` : "No open assignment", task: agent.status === "revoked" ? "Access revoked" : focus ? sentence(label(alienTaskStatus(focus))) : own.length ? `${own.length} finished assignment${own.length === 1 ? "" : "s"}` : "Waiting for an assignment",
    lastActive: ago(own[0]?.updated_at ?? agent.created_at, now), href: focus ? `/alien-agents#task=${encodeURIComponent(focus.id)}` : "/alien-agents", issues,
  };
}

/** Open findings attach to the identity they name: Rori, a computer, or the
 *  most recent job of a specialist role, so one finding is shown once. */
function attachFindings(rows: FleetRow[], snapshot: ControlPlaneSnapshot, findings: Finding[]) {
  const byID = new Map(rows.map((row) => [row.id, row]));
  const newestJobByRole = new Map<string, string>();
  for (const job of [...snapshot.records.jobs].sort((a, b) => Date.parse(b.updated_at) - Date.parse(a.updated_at))) if (!newestJobByRole.has(job.assigned_role)) newestJobByRole.set(job.assigned_role, job.id);
  for (const finding of findings.filter((item) => item.status !== "resolved")) {
    const target = byID.get(finding.subject_id === "jarvis" ? "agent-jarvis" : finding.subject_id) ?? byID.get(newestJobByRole.get(finding.subject_id) ?? "");
    if (!target) continue;
    target.issues.push({ id: `${target.id}:finding:${finding.id}`, agentId: target.id, agentName: target.name, level: findingLevel[finding.severity] ?? "warning", title: `Security finding · ${finding.title}`, detail: clip(`${finding.ref} · ${finding.rule} · ${finding.status}`), href: "/security/threats" });
  }
}

export function worstLevel(issues: FleetIssue[]): IssueLevel | null {
  return issues.reduce<IssueLevel | null>((worst, item) => worst === null || levelRank[item.level] < levelRank[worst] ? item.level : worst, null);
}

export function fleetViewModel(snapshot: ControlPlaneSnapshot, guests: GuestInventory, findings: Finding[] | null, now = Date.now()): FleetView {
  const rows = [...snapshot.agents.map((agent) => nativeRow(agent, snapshot, now)), ...(guests.agents ?? []).map((agent) => guestRow(agent, guests.tasks ?? [], now))];
  if (findings) attachFindings(rows, snapshot, findings);
  for (const row of rows) row.issues.sort((a, b) => levelRank[a.level] - levelRank[b.level]);
  const rank = (row: FleetRow) => { const worst = worstLevel(row.issues); return worst === null ? 3 : levelRank[worst]; };
  rows.sort((a, b) => rank(a) - rank(b) || statusRank[a.status] - statusRank[b.status] || a.name.localeCompare(b.name));
  const issues = rows.flatMap((row) => row.issues).sort((a, b) => levelRank[a.level] - levelRank[b.level]);
  const counts = {
    all: rows.length,
    attention: rows.filter((row) => row.issues.length > 0).length,
    active: rows.filter((row) => row.status === "active").length,
    idle: rows.filter((row) => row.status === "idle").length,
    stopped: rows.filter((row) => stopped.includes(row.status)).length,
    guests: rows.filter((row) => row.kind === "alien" && row.status !== "revoked").length,
    critical: issues.filter((item) => item.level === "critical").length,
    warning: issues.filter((item) => item.level === "warning").length,
    info: issues.filter((item) => item.level === "info").length,
  };
  return { rows, issues, counts };
}

export function matchesFilter(row: FleetRow, filter: FleetFilter) {
  switch (filter) {
    case "attention": return row.issues.length > 0;
    case "active": return row.status === "active";
    case "idle": return row.status === "idle";
    case "stopped": return stopped.includes(row.status);
    case "guests": return row.kind === "alien" && row.status !== "revoked";
    default: return true;
  }
}
