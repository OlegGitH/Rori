"use client";

import Link from "next/link";
import { useState } from "react";
import { ArrowUpRight, CheckCircle2, ChevronRight, FolderKanban, Laptop, LockKeyhole, Pause, Play, Rocket } from "lucide-react";
import { Badge, severityForRisk } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { BackendDevice, BackendRunRecord } from "@/types/control-plane";
import type { WorkRecord } from "@/types/work";
import type { MobileAction } from "./use-mobile-actions";
import { deviceHeartbeat, mobileViewModel } from "./mobile-model";

type View = ReturnType<typeof mobileViewModel>;
type RequestAction = (action: MobileAction) => void;
const card = "min-w-0 rounded-2xl border border-line bg-surface p-4";
export const statusLabel = (status: string) => status.replaceAll("_", " ");
export function savedTime(value: string | null) {
  const milliseconds = value ? Date.parse(value) : NaN;
  return Number.isFinite(milliseconds) ? `${new Date(milliseconds).toISOString().slice(0, 16).replace("T", " ")} UTC` : "Not recorded";
}
function statusSeverity(status: string) {
  return ["completed", "ready", "online", "approved"].includes(status) ? "safe" : ["failed", "revoked"].includes(status) ? "critical" : ["waiting_provider", "pending", "suspended", "degraded", "paused"].includes(status) ? "warning" : "info";
}
export function MobileEmpty({ title, detail }: { title: string; detail: string }) {
  return <div className={`${card} py-8 text-center`}><CheckCircle2 className="mx-auto mb-3 text-muted" size={24} /><h3 className="text-sm font-semibold">{title}</h3><p className="mx-auto mt-2 max-w-sm text-sm leading-6 text-muted">{detail}</p></div>;
}

export function MobileProjects({ view }: { view: View }) {
  return <div className="grid gap-3 sm:grid-cols-2">{view.projects.length === 0 && <MobileEmpty title="No projects in this view" detail="Choose All projects, or create a project with a goal and success criteria." />}{view.projects.map((project) => {
    const usage = view.usage.find((item) => item.project_id === project.id);
    let website: string | null = null;
    try { const url = new URL(project.application_url); if (["https:", "http:"].includes(url.protocol) && !url.username && !url.password) website = url.href; } catch { /* No valid published link */ }
    return <article key={project.id} className={card}>
      <div className="flex items-start gap-3"><span className="grid size-10 shrink-0 place-items-center rounded-xl bg-accent-soft text-accent-text"><FolderKanban size={20} /></span><div className="min-w-0 flex-1"><span className="font-mono text-[10px] text-muted">{project.ref} · v{project.version || "—"}</span><h3 className="mt-1 break-words text-base font-semibold">{project.title}</h3></div><Badge severity={statusSeverity(project.development_status)}>{statusLabel(project.development_status)}</Badge></div>
      <p className="mt-3 line-clamp-3 text-sm leading-6 text-muted">{project.description || "No description saved yet."}</p>
      <dl className="mt-4 grid grid-cols-2 gap-3 rounded-xl bg-surface-2 p-3 text-xs"><div><dt className="text-muted">Reported deployment</dt><dd className="mt-1 font-semibold">{statusLabel(project.deployment_status)}</dd></div><div><dt className="text-muted">Saved token usage</dt><dd className="mt-1 font-semibold tabular-nums">{usage ? usage.total_tokens.toLocaleString("en-US") : "Unavailable"}</dd></div><div><dt className="text-muted">Estimated cost</dt><dd className="mt-1 font-semibold tabular-nums">{usage ? `$${usage.estimated_cost_usd.toFixed(4)}` : "Unavailable"}</dd></div><div><dt className="text-muted">Orchestration</dt><dd className="mt-1 font-semibold">{usage ? `${usage.orchestrator} · ${usage.workflow_engine}` : "Not recorded"}</dd></div></dl>
      <div className="mt-3 flex flex-wrap gap-2"><Link href={`/projects/${encodeURIComponent(project.id)}`} className="inline-flex min-h-11 flex-1 items-center justify-center gap-2 rounded-lg bg-accent-fill px-3 text-sm font-semibold text-white">Project board <ChevronRight size={16} /></Link>{website && <a href={website} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center justify-center gap-2 rounded-lg border border-line-strong px-3 text-sm font-semibold text-ink-2">Website <ArrowUpRight size={15} /></a>}</div>
    </article>;
  })}</div>;
}

export function MobileRuns({ runs, enabled, onAction }: { runs: BackendRunRecord[]; enabled: boolean; onAction: RequestAction }) {
  return <div className="space-y-3">{runs.length === 0 && <MobileEmpty title="No active runs" detail="Save a task, review its brief, then launch it. Submitted work continues when you leave this screen." />}{runs.slice(0, 8).map((run) => <article className={card} key={run.id}><div className="flex items-start gap-3"><Rocket size={19} className="mt-1 shrink-0 text-accent-text" /><div className="min-w-0 flex-1"><h3 className="line-clamp-2 break-words text-sm font-semibold">{run.message}</h3><p className="mt-2 text-xs text-muted">{run.model || "Frozen model configuration"}</p></div><Badge severity={statusSeverity(run.status)}>{statusLabel(run.status)}</Badge></div><div className="mt-4 flex gap-2"><Link href={`/missions?run=${encodeURIComponent(run.id)}`} className="inline-flex min-h-11 flex-1 items-center justify-center gap-2 rounded-lg border border-line-strong px-3 text-sm font-semibold">Inspect run <ChevronRight size={15} /></Link><Button variant="outline" className="h-11 text-bad" disabled={!enabled} onClick={() => onAction({ kind: "cancel", record: run })}>Cancel run</Button></div></article>)}</div>;
}

const workFilters = ["All", "Planned", "In progress", "Completed", "Needs attention"] as const;
export function MobileWork({ view, loading, error, enabled, onAction }: { view: View; loading: boolean; error: string; enabled: boolean; onAction: RequestAction }) {
  const [filter, setFilter] = useState<typeof workFilters[number]>("All");
  const visible = view.workItems.filter((item) => filter === "All" || (filter === "Planned" ? !item.run_id : filter === "Completed" ? view.statusOf(item) === "completed" : filter === "Needs attention" ? ["failed", "canceled", "waiting_provider"].includes(view.statusOf(item)) : ["queued", "running", "cancel_requested"].includes(view.statusOf(item))));
  return <><div role="group" aria-label="Work status filters" className="mb-4 flex flex-wrap gap-2">{workFilters.map((label) => <button key={label} aria-pressed={label === filter} className={`min-h-11 rounded-full border px-4 text-xs font-semibold ${label === filter ? "border-accent-fill bg-accent-fill text-white" : "border-line bg-surface text-ink-2"}`} onClick={() => setFilter(label)}>{label}</button>)}</div>
    {loading && <p role="status" className="mb-3 text-sm text-muted">Loading saved work…</p>}{error && <p role="alert" className="mb-3 rounded-xl bg-warn-soft p-3 text-sm text-warn">Work may be stale: {error}</p>}
    <div className="space-y-3">{!loading && visible.length === 0 && <MobileEmpty title="No tasks match this filter" detail="Tasks, subtasks and their saved run states appear here. Approvals have a separate queue." />}{visible.map((item: WorkRecord) => <article key={item.id} className={card}><div className="flex items-center justify-between gap-2"><span className="font-mono text-[10px] text-muted">{item.ref} · {item.kind}</span><Badge severity={statusSeverity(view.statusOf(item))}>{statusLabel(view.statusOf(item))}</Badge></div><h3 className="mt-2 break-words text-base font-semibold">{item.title}</h3><p className="mt-2 line-clamp-2 text-sm leading-6 text-muted">{item.brief.outcome}</p><p className="mt-3 text-xs text-muted">{item.brief.priority} priority · {item.brief.sensitivity}{item.parent_id ? " · linked subtask" : ""}</p><div className="mt-4 flex gap-2"><Link href={`/work?selected=${encodeURIComponent(item.id)}`} className="inline-flex min-h-11 flex-1 items-center justify-center gap-2 rounded-lg border border-line-strong px-3 text-sm font-semibold">Brief & result <ChevronRight size={15} /></Link>{!item.run_id && <Button className="h-11" disabled={!enabled || !!error} onClick={() => onAction({ kind: "launch", record: item })}><Play size={15} />Launch</Button>}</div></article>)}</div>
    <Link href="/work" className="mt-4 inline-flex min-h-11 items-center text-sm font-semibold text-accent-text underline">Open full inbox · mobile shows the latest 100 saved records</Link>
  </>;
}

export function MobileApprovals({ view, enabled, onAction }: { view: View; enabled: boolean; onAction: RequestAction }) {
  return <div className="space-y-3">{view.approvals.length === 0 && <MobileEmpty title="No pending approvals" detail="Requests for elevated authority appear here. An empty queue does not certify security posture." />}{view.approvals.map((approval) => <article key={approval.id} className={`${card} border-warn-line`}><div className="flex items-center gap-2"><LockKeyhole size={18} className="text-warn" /><span className="font-mono text-[10px] text-muted">{approval.id}</span><Badge className="ml-auto" severity={severityForRisk(approval.risk)}>Risk {approval.risk}</Badge></div><h3 className="mt-3 text-base font-semibold">{approval.action}</h3><p className="mt-2 text-sm leading-6 text-muted">{approval.reason}</p><dl className="mt-3 space-y-2 text-xs"><div><dt className="text-muted">Target</dt><dd className="mt-1 break-all font-semibold">{approval.target}</dd></div><div><dt className="text-muted">Blast radius</dt><dd className="mt-1 font-semibold">{approval.blastRadius}</dd></div></dl>
      <details className="mt-3 rounded-lg border border-line bg-surface-2 p-3"><summary className="min-h-7 cursor-pointer text-sm font-semibold">Inspect exact payload</summary><pre className="mt-3 overflow-auto whitespace-pre-wrap break-words text-xs leading-5">{approval.proposal ? JSON.stringify(approval.proposal, null, 2) : "Exact payload unavailable. Refresh before reviewing."}</pre><p className="mt-3 break-all font-mono text-[10px] text-muted">Hash: {approval.proposalHash || "Unavailable"}</p></details>
      <div className="mt-4 grid grid-cols-2 gap-3"><Button className="h-12" disabled={!enabled || !approval.recordId || !approval.proposal || !approval.proposalHash} onClick={() => onAction({ kind: "approval", record: approval, decision: "approve" })}>Review approval</Button><Button className="h-12" variant="outline" disabled={!enabled || !approval.recordId || !approval.proposal || !approval.proposalHash} onClick={() => onAction({ kind: "approval", record: approval, decision: "deny" })}>Review denial</Button></div>
    </article>)}</div>;
}

export function MobileDevices({ devices, now, enabled, onAction }: { devices: BackendDevice[]; now: number | null; enabled: boolean; onAction: RequestAction }) {
  return <><p className="mb-4 text-sm leading-6 text-muted">Organization fleet. Project selection does not filter computers. A recent heartbeat confirms contact, not completion or current tool authority. Status changes require administrator permission.</p><div className="space-y-3">{devices.length === 0 && <MobileEmpty title="No registered computers" detail="Provision a computer under Computer Agents. Enrollment and OS installation must be completed on that computer." />}{devices.map((device) => <article key={device.id} className={card}><div className="flex items-start gap-3"><span className="grid size-10 place-items-center rounded-xl bg-info-soft text-info"><Laptop size={21} /></span><div className="min-w-0 flex-1"><h3 className="break-words text-base font-semibold">{device.name}</h3><p className="mt-1 text-xs text-muted">{device.platform} · {device.hostname}</p></div><Badge severity={statusSeverity(device.status)}>{device.status}</Badge></div><p className="mt-4 text-sm font-semibold">{deviceHeartbeat(device, now)}</p><p className="mt-1 text-xs text-muted">Last contact: {savedTime(device.last_seen_at)}</p><p className="mt-2 break-words text-xs text-muted">Grants: {device.capabilities.join(", ") || "None"}</p><div className="mt-4 flex gap-2"><Link href="/devices" className="inline-flex min-h-11 flex-1 items-center justify-center rounded-lg border border-line-strong px-3 text-sm font-semibold">Jobs & receipts</Link>{["active", "suspended"].includes(device.status) && <Button className="h-11" variant="outline" disabled={!enabled} onClick={() => onAction({ kind: "device", record: device, status: device.status === "active" ? "suspended" : "active" })}><Pause size={15} />{device.status === "active" ? "Suspend" : "Reactivate"}</Button>}</div></article>)}</div></>;
}
