"use client";
import Link from "next/link";
import { useCallback, useMemo, useState } from "react";
import { Activity, ArrowUpRight, Ban, Bot, CircleCheck, CircleSlash, CircleX, Clock, Hourglass, Info, Laptop, Moon, OctagonAlert, Orbit, PowerOff, ScanSearch, Search, ShieldAlert, Sparkles, TriangleAlert, Users, WifiOff, type LucideIcon } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Progress } from "@/components/ui/progress";
import { AlienAgentDot } from "@/features/alien-agents/alien-agent-dot";
import { AlienWorkSummary } from "@/features/alien-agents/alien-work-summary";
import { useAlienInventory } from "@/features/alien-agents/use-alien-inventory";
import { Notice, useResource } from "@/features/platform/shared";
import { useControlPlane } from "@/hooks/use-control-plane";
import { cn } from "@/lib/utils";
import { platform } from "@/services/platform";
import { fleetViewModel, matchesFilter, worstLevel, type FleetFilter, type FleetIssue, type FleetKind, type FleetRow, type FleetStatus, type FleetView, type IssueLevel } from "./fleet-view-model";

type Meta = { label: string; icon: LucideIcon; tone: string };
export const statusMeta: Record<FleetStatus, Meta> = {
  active: { label: "Active", icon: Activity, tone: "border-ok-line bg-ok-soft text-ok" },
  idle: { label: "Idle", icon: Moon, tone: "border-line bg-surface-3 text-muted" },
  awaiting_resume: { label: "Awaiting resume", icon: Hourglass, tone: "border-warn-line bg-warn-soft text-warn" },
  offline: { label: "Offline", icon: WifiOff, tone: "border-warn-line bg-warn-soft text-warn" },
  failed: { label: "Failed", icon: CircleX, tone: "border-bad-line bg-bad-soft text-bad" },
  suspended: { label: "Suspended", icon: Ban, tone: "border-bad-line bg-bad-soft text-bad" },
  quarantined: { label: "Quarantined", icon: ShieldAlert, tone: "border-violet-line bg-violet-soft text-violet" },
  revoked: { label: "Revoked", icon: CircleSlash, tone: "border-line bg-surface-3 text-muted" },
};
const levelMeta: Record<IssueLevel, Meta> = {
  critical: { label: "Critical", icon: OctagonAlert, tone: "bg-bad-soft text-bad" },
  warning: { label: "Warning", icon: TriangleAlert, tone: "bg-warn-soft text-warn" },
  info: { label: "Awaiting decision", icon: Info, tone: "bg-info-soft text-info" },
};
const kindMeta: Record<FleetKind, { label: string; icon: LucideIcon }> = {
  orchestrator: { label: "Orchestrator", icon: Sparkles }, specialist: { label: "Specialist", icon: Bot }, verifier: { label: "Verifier", icon: ScanSearch },
  device: { label: "Computer", icon: Laptop }, alien: { label: "Alien guest", icon: Orbit },
};
/** "3 critical", "1 warning" / "2 warnings", "5 awaiting decision". */
export function levelCount(level: IssueLevel, count: number) {
  return `${count} ${level === "warning" ? (count === 1 ? "warning" : "warnings") : levelMeta[level].label.toLowerCase()}`;
}
const filters: { id: FleetFilter; label: string; icon: LucideIcon }[] = [
  { id: "all", label: "All", icon: Users }, { id: "attention", label: "Needs attention", icon: TriangleAlert }, { id: "active", label: "Active", icon: Activity },
  { id: "idle", label: "Idle", icon: Moon }, { id: "stopped", label: "Stopped", icon: PowerOff }, { id: "guests", label: "Alien guests", icon: Orbit },
];

export function StatusPill({ status }: { status: FleetStatus }) {
  const meta = statusMeta[status]; const Icon = meta.icon;
  return <span className={cn("inline-flex items-center gap-1.5 whitespace-nowrap rounded-full border px-2 py-0.5 text-[11px] font-semibold", meta.tone)}>
    {status === "active" ? <span aria-hidden className="relative flex size-2"><span className="absolute inline-flex size-full rounded-full bg-ok-fill opacity-60 motion-safe:animate-ping" /><span className="relative inline-flex size-2 rounded-full bg-ok-fill" /></span> : <Icon aria-hidden size={12} />}
    {meta.label}
  </span>;
}

function AgentCell({ row }: { row: FleetRow }) {
  const Icon = kindMeta[row.kind].icon;
  return <Link href={row.href} className="group flex min-w-0 items-center gap-2.5">
    <span className={cn("relative grid size-8 shrink-0 place-items-center rounded-lg", row.kind === "alien" ? "border border-dashed border-accent bg-surface-2 text-accent-text" : "bg-accent-soft text-accent-text")}><Icon aria-hidden size={15} />{row.kind === "alien" && <AlienAgentDot className="absolute -right-1 -top-1 size-2.5 bg-surface" active={row.status === "active"} interrupted={row.status === "awaiting_resume"} />}</span>
    <span className="min-w-0"><b className="block truncate font-semibold text-ink group-hover:text-accent-text">{row.name}</b><small className="block truncate text-[11px] text-muted">{row.typeLabel}</small></span>
  </Link>;
}

function IssuesCell({ issues }: { issues: FleetIssue[] }) {
  const worst = worstLevel(issues);
  if (!worst) return <span className="inline-flex items-center gap-1.5 text-[11px] text-ok"><CircleCheck aria-hidden size={13} />None</span>;
  const meta = levelMeta[worst]; const Icon = meta.icon;
  return <span title={issues.map((item) => `• ${item.title}`).join("\n")} className="inline-flex max-w-52 items-center gap-1.5">
    <span className={cn("inline-flex shrink-0 items-center gap-1 rounded-full px-1.5 py-0.5 text-[11px] font-bold tabular-nums", meta.tone)}><Icon aria-hidden size={12} />{issues.length}</span>
    <span className="truncate text-[11px] text-ink-2">{issues[0].title}</span>
  </span>;
}

function RiskCell({ row }: { row: FleetRow }) {
  if (row.risk === null) return <span className="text-[11px] text-muted" title={row.kind === "alien" ? "Alien guests are not scored" : "No risk factors recorded"}>—</span>;
  return <div className="w-20" title={row.risk >= 80 ? "High" : row.risk > 35 ? "Moderate" : "Low"}><div className="mb-1 flex justify-between text-[11px]"><b className="text-ink">{row.risk}</b><span className="text-muted">/100</span></div><Progress value={row.risk} tone={row.risk > 70 ? "red" : row.risk > 35 ? "amber" : "green"} label={`Risk for ${row.name}`} /></div>;
}

function StatTile({ icon: Icon, label, value, hint, tone, pressed, onClick }: { icon: LucideIcon; label: string; value: number; hint: string; tone: string; pressed: boolean; onClick: () => void }) {
  return <button type="button" aria-pressed={pressed} onClick={onClick} className={cn("flex items-center gap-3 rounded-lg border bg-surface p-3 text-left transition hover:border-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40", pressed ? "border-accent ring-1 ring-accent/30" : "border-line")}>
    <span className={cn("grid size-10 shrink-0 place-items-center rounded-lg", tone)}><Icon aria-hidden size={18} /></span>
    <span className="min-w-0"><span className="block text-[10px] font-bold uppercase tracking-wide text-muted">{label}</span><strong className="block text-2xl font-semibold tabular-nums leading-7 text-ink">{value}</strong><span title={hint} className="block text-[11px] leading-4 text-muted sm:truncate">{hint}</span></span>
  </button>;
}

function AttentionPanel({ view, findingsChecked, guestsChecked }: { view: FleetView; findingsChecked: boolean; guestsChecked: boolean }) {
  const [expanded, setExpanded] = useState(false);
  const shown = expanded ? view.issues : view.issues.slice(0, 6);
  const unchecked = [!findingsChecked && "security findings", !guestsChecked && "Alien guest leases"].filter(Boolean).join(" and ");
  if (!view.issues.length) return <Card className="mb-4"><CardContent className="flex items-center gap-3 py-4">
    <span className="grid size-10 shrink-0 place-items-center rounded-full bg-ok-soft text-ok"><CircleCheck aria-hidden size={20} /></span>
    <div><h2 className="text-sm font-semibold text-ink">All clear</h2><p className="text-xs text-muted">No failed runs or jobs, offline computers, expired guest leases, pending reviews{findingsChecked ? ", open security findings" : ""} or high risk scores.{unchecked && ` ${unchecked[0].toUpperCase()}${unchecked.slice(1)} could not be checked.`}</p></div>
  </CardContent></Card>;
  return <Card className="mb-4"><CardHeader className="items-center">
    <div className="flex items-center gap-2"><TriangleAlert aria-hidden size={17} className={view.counts.critical ? "text-bad" : "text-warn"} /><CardTitle>Needs attention</CardTitle></div>
    <div className="flex flex-wrap gap-1.5">{(["critical", "warning", "info"] as IssueLevel[]).filter((level) => view.counts[level]).map((level) => { const meta = levelMeta[level]; const Icon = meta.icon; return <span key={level} className={cn("inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-semibold", meta.tone)}><Icon aria-hidden size={12} />{levelCount(level, view.counts[level])}</span>; })}</div>
  </CardHeader>
    <ul className="divide-y divide-line">{shown.map((item) => { const meta = levelMeta[item.level]; const Icon = meta.icon; return <li key={item.id}>
      <Link href={item.href} className="flex items-start gap-3 px-5 py-3 hover:bg-hover">
        <span className={cn("mt-0.5 grid size-7 shrink-0 place-items-center rounded-full", meta.tone)}><Icon aria-hidden size={14} /><span className="sr-only">{meta.label}</span></span>
        <span className="min-w-0 flex-1"><b className="block text-xs font-semibold text-ink">{item.title}</b><span className="block text-xs text-muted"><span className="font-medium text-ink-2">{item.agentName}</span> · {item.detail}</span></span>
        <ArrowUpRight aria-hidden size={14} className="mt-1 shrink-0 text-muted" />
      </Link>
    </li>; })}</ul>
    {(view.issues.length > 6 || unchecked) && <div className="flex flex-wrap items-center justify-between gap-2 border-t border-line px-5 py-2.5 text-[11px] text-muted">
      <span>{unchecked && `${unchecked[0].toUpperCase()}${unchecked.slice(1)} could not be checked.`}</span>
      {view.issues.length > 6 && <button type="button" onClick={() => setExpanded(!expanded)} className="font-semibold text-accent-text hover:underline">{expanded ? "Show fewer" : `Show all ${view.issues.length}`}</button>}
    </div>}
  </Card>;
}

export function AgentFleetPage() {
  const [query, setQuery] = useState(""); const [filter, setFilter] = useState<FleetFilter>("all"); const [kind, setKind] = useState<FleetKind | "all">("all");
  const { snapshot } = useControlPlane();
  const inventory = useAlienInventory();
  const loadFindings = useCallback(() => platform.findings(), []);
  const findings = useResource(loadFindings, 30_000);
  const { agents: guests, tasks: guestTasks } = inventory;
  const view = useMemo(() => fleetViewModel(snapshot, { agents: guests, tasks: guestTasks }, findings.data), [snapshot, guests, guestTasks, findings.data]);
  const rows = useMemo(() => {
    const needle = query.trim().toLowerCase();
    return view.rows.filter((row) => matchesFilter(row, filter) && (kind === "all" || row.kind === kind) && (!needle || [row.name, row.id, row.typeLabel, row.mission, row.task, ...row.issues.map((item) => item.title)].some((value) => value.toLowerCase().includes(needle))));
  }, [view, query, filter, kind]);
  const kinds = useMemo(() => [...new Set(view.rows.map((row) => row.kind))], [view]);
  const toggle = (next: FleetFilter) => setFilter(filter === next ? "all" : next);
  const control = "h-9 rounded-md border border-line-strong bg-surface px-3 text-xs text-ink outline-none focus:border-accent focus:ring-2 focus:ring-accent/30";
  const attentionTone = view.counts.critical ? "bg-bad-soft text-bad" : view.counts.attention ? "bg-warn-soft text-warn" : "bg-ok-soft text-ok";
  return <><PageHeader eyebrow="Control" title="Agent Fleet" description="Every execution identity: Rori, specialist jobs, registered computers and Alien guests. Status and issues come from saved runs, jobs, heartbeats, leases and findings." />
    <Notice error={inventory.error && `Alien guests could not be loaded: ${inventory.error}`} />
    <div className="mb-4 grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-5">
      <StatTile icon={Users} label="Agents" value={view.counts.all} hint="all identities" tone="bg-accent-soft text-accent-text" pressed={filter === "all"} onClick={() => setFilter("all")} />
      <StatTile icon={Activity} label="Active now" value={view.counts.active} hint="running or holding a lease" tone="bg-ok-soft text-ok" pressed={filter === "active"} onClick={() => toggle("active")} />
      <StatTile icon={view.counts.attention ? TriangleAlert : CircleCheck} label="Needs attention" value={view.counts.attention} hint={view.counts.attention ? (["critical", "warning", "info"] as IssueLevel[]).filter((level) => view.counts[level]).map((level) => levelCount(level, view.counts[level])).join(" · ") : "no open issues"} tone={attentionTone} pressed={filter === "attention"} onClick={() => toggle("attention")} />
      <StatTile icon={PowerOff} label="Stopped" value={view.counts.stopped} hint="offline, failed or suspended" tone={view.counts.stopped ? "bg-warn-soft text-warn" : "bg-surface-3 text-muted"} pressed={filter === "stopped"} onClick={() => toggle("stopped")} />
      <StatTile icon={Orbit} label="Alien guests" value={view.counts.guests} hint="external collaborators" tone="bg-violet-soft text-violet" pressed={filter === "guests"} onClick={() => toggle("guests")} />
    </div>
    <AttentionPanel view={view} findingsChecked={findings.data !== null} guestsChecked={inventory.agents !== null && inventory.tasks !== null} />
    <Card><div className="flex flex-wrap items-center gap-2 border-b border-line p-3">
      <div className="relative min-w-56 flex-1 sm:max-w-xs"><Search aria-hidden className="absolute left-3 top-2.5 text-muted" size={14} /><input value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Search agents, work, issues…" aria-label="Search agents" className={`${control} w-full pl-9`} /></div>
      <div role="group" aria-label="Filter by status" className="flex flex-wrap gap-1">{filters.map(({ id, label, icon: Icon }) => <button key={id} type="button" aria-pressed={filter === id} onClick={() => setFilter(id)} className={cn("inline-flex h-8 items-center gap-1.5 rounded-full border px-2.5 text-[11px] font-semibold transition", filter === id ? "border-accent bg-accent-soft text-accent-text" : "border-line text-ink-2 hover:border-line-strong hover:text-ink")}><Icon aria-hidden size={12} />{label}<span className="tabular-nums text-muted">{view.counts[id]}</span></button>)}</div>
      <select aria-label="Type" value={kind} onChange={(e) => setKind(e.target.value as FleetKind | "all")} className={cn(control, "ml-auto")}><option value="all">All types</option>{kinds.map((value) => <option key={value} value={value}>{kindMeta[value].label}</option>)}</select>
    </div>
    <div className="overflow-x-auto"><table className="w-full min-w-[980px] border-collapse"><caption className="sr-only">Agents with status, issues, risk and current work</caption>
      <thead><tr>{["Agent", "Status", "Issues", "Risk", "Trust", "Current work", "Last active"].map((name) => <th key={name} scope="col" className="border-b border-line bg-surface-2 px-4 py-2.5 text-left text-[10px] font-bold uppercase tracking-wide text-muted">{name}</th>)}</tr></thead>
      <tbody>{rows.map((row) => <tr key={`${row.kind}:${row.id}`} className={cn("border-b border-line text-xs text-ink-2 hover:bg-hover", worstLevel(row.issues) === "critical" && "bg-bad-soft/40")}>
        <td className="max-w-64 px-4 py-3"><AgentCell row={row} /></td>
        <td className="px-4 py-3"><StatusPill status={row.status} /></td>
        <td className="px-4 py-3"><IssuesCell issues={row.issues} /></td>
        <td className="px-4 py-3"><RiskCell row={row} /></td>
        <td className="px-4 py-3">{row.trust == null ? <span className="text-muted" title={row.kind === "alien" ? "Not scored" : `Needs 3 outcomes; has ${row.samples}`}>—</span> : <span className="font-semibold tabular-nums text-ink">{row.trust}</span>}</td>
        <td className="max-w-72 px-4 py-3"><span className="block truncate font-medium text-ink">{row.mission}</span><span className="block truncate text-[11px] text-muted">{row.task}</span></td>
        <td className="whitespace-nowrap px-4 py-3"><span className="inline-flex items-center gap-1.5 text-muted"><Clock aria-hidden size={12} />{row.lastActive}</span></td>
      </tr>)}</tbody></table></div>
    {view.rows.length === 0 ? <p className="p-6 text-center text-sm text-muted">{snapshot.backendStatus === "unavailable" ? "The backend is unreachable." : snapshot.backendStatus === "connecting" ? "Loading…" : "No agents yet. Submit a mission to create one."}</p>
      : rows.length === 0 && <p className="p-6 text-center text-sm text-muted">No agents match these filters.</p>}
    <div className="flex items-center justify-between p-3 text-[11px] text-muted"><span>{rows.length} of {view.rows.length} agents</span><span>Refreshed every 5 seconds · guests every 10 seconds</span></div></Card>
    <AlienWorkSummary inventory={inventory} />
  </>;
}
