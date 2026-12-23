"use client";

import { ExactProposal, canApprove } from "@/components/exact-proposal";
import Link from "next/link";
import { AlienAgentDot } from "@/features/alien-agents/alien-agent-dot";
import { useAlienInventory } from "@/features/alien-agents/use-alien-inventory";
import { AlienWorkSummary } from "@/features/alien-agents/alien-work-summary";
import type { LucideIcon } from "lucide-react";
import { Activity, ArrowUpRight, BrainCircuit, CheckCircle2, Coins, Database, FileCheck2, FolderKanban, Radio, Rocket, ShieldAlert, ShieldCheck, Siren, UserCheck, Wallet, Waypoints, Workflow } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Badge, severityForRisk } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { TopologyGraph } from "@/components/visuals/topology-graph";
import { useControlPlane } from "@/hooks/use-control-plane";
import type { Severity } from "@/types/control-plane";
import { dashboardViewModel, formatTokens } from "./dashboard-view-model";
import { formatEstimatedCost, operationalActivities, rankProjectUsage } from "./dashboard-presentation";
import { UsageBoardWidget } from "./usage-widget";
import { GettingStarted } from "./getting-started";
import { ReadinessPanel } from "./readiness-panel";
import { MetricCard } from "@/components/ui/metric-card";
import { Progress } from "@/components/ui/progress";
import { modelService } from "@/services/models";
import type { ModelOverview } from "@/types/models";
import { usage, usageTone, usd } from "@/features/models/model-view";
import { useEffect, useState } from "react";

export function DashboardPage() {
  const { snapshot, actOnApproval, selectedProject, readiness, readinessError, refreshReadiness } = useControlPlane();
  const alienInventory = useAlienInventory();
  const [models, setModels] = useState<ModelOverview | null>(null);
  const [showIdleProjects, setShowIdleProjects] = useState(false);
  useEffect(() => {
    let active = true;
    const load = () => modelService.overview().then((value) => { if (active) setModels(value); }).catch(() => undefined);
    void load();
    const timer = window.setInterval(load, 30_000);
    return () => { active = false; window.clearInterval(timer); };
  }, []);
  const availableModels = models?.profiles.filter((profile) => profile.status === "available" && profile.mode !== "disabled").length ?? 0;
  const spendPercent = models ? usage(models.budget.spent_today_usd, models.budget.settings.daily_usd) : null;
  const { scopedRuns, scopedJobs, scopedResults, scopedEvidence, scopedDecisions, scopedDeviceJobs, scopedDevices, agents, missions, activities, approvals, template, runningMissions, pausedRuns, completedMissions, incidents, suppliedEvidence, unverifiedEvidence, scopedSessions, artifactCount, projectUsage, portfolioTokens, portfolioCost } = dashboardViewModel(snapshot, selectedProject);
  const usageRanking = rankProjectUsage(projectUsage);
  const usageRows = [...usageRanking.active, ...(showIdleProjects ? usageRanking.idle.map((row) => ({ row, share: 0 })) : [])];
  const stream = operationalActivities(activities);

  // An empty installation has nothing to break down yet; show the way in instead of zeros.
  const computers = snapshot.devices.filter((device) => device.status === "active").length;
  const runCount = Math.max(snapshot.totals.runs, snapshot.records.runs.length);
  const firstRun = !selectedProject && snapshot.backendStatus === "healthy" && runCount === 0 && snapshot.records.projects.length === 0 && !alienInventory.agents?.length && approvals.length === 0;

  return <div className="command-dashboard -mx-4 -mt-4 min-h-screen px-4 pb-7 pt-4 sm:-mx-6 sm:px-6 lg:-mx-7 lg:px-7">
    <PageHeader eyebrow={selectedProject ? `${selectedProject.ref} / ${selectedProject.project_type.replaceAll("_", " ")}` : undefined} title={template?.title ?? "Command Center"} description={template?.description ?? "Whether Rori can run work, what is running, and what is waiting on you."} status={selectedProject ? `${selectedProject.title} · project scope` : undefined} actions={<><Link href="/portfolio"><Button variant="outline"><FolderKanban size={13} />Project portfolio</Button></Link><Link href="/missions"><Button variant="outline"><Rocket size={13} />Missions</Button></Link><Link href="/activity"><Button variant="outline"><Activity size={13} />Live activity</Button></Link><Link href="/records"><Button variant="outline"><Database size={13} />Record history</Button></Link></>} />

    {!selectedProject && snapshot.backendStatus === "healthy" && <GettingStarted readiness={readiness} runs={runCount} computers={computers} />}

    {/* Headline state first: what is running, what waits on you, spend and capacity. */}
    <section aria-label="At a glance" className="mb-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
      <MetricCard label="Runs in progress" value={runningMissions} caption={pausedRuns ? `${pausedRuns} waiting on provider or budget` : `${completedMissions} completed · ${missions.length} total`} icon={Rocket} severity={pausedRuns ? "warning" : "info"} />
      <MetricCard label="Waiting on you" value={approvals.length + pausedRuns} caption={approvals.length + pausedRuns ? `${approvals.length} approval${approvals.length === 1 ? "" : "s"} · ${pausedRuns} paused run${pausedRuns === 1 ? "" : "s"}` : "Nothing needs a decision"} icon={UserCheck} severity={approvals.length + pausedRuns ? "warning" : "safe"} />
      <MetricCard label="Spent today" value={models ? usd(models.budget.spent_today_usd) : "—"} caption={models?.budget.settings.daily_usd ? `of ${usd(models.budget.settings.daily_usd)} daily limit` : models ? "No daily limit" : "Budget unavailable"} icon={Wallet} severity={spendPercent !== null && spendPercent >= 80 ? "warning" : "info"}>
        {spendPercent !== null && <Progress className="mt-3" value={spendPercent} tone={usageTone(spendPercent)} label="Share of today's budget spent" />}
      </MetricCard>
      <MetricCard label="Models available" value={models ? `${availableModels} of ${models.profiles.length}` : "—"} caption={models?.policies[0] ? `Routing policy v${models.policies[0].version}` : "No routing policy yet"} icon={BrainCircuit} severity={models && availableModels === 0 ? "critical" : "info"} />
    </section>
    <ReadinessPanel readiness={readiness} error={readinessError} onRefresh={() => void refreshReadiness()} />
    {!firstRun && <>
    <UsageBoardWidget inventory={alienInventory} projectID={selectedProject?.id} projectTitle={selectedProject?.title} />
    <AlienWorkSummary projectID={selectedProject?.id} inventory={alienInventory} />


    <section className="mt-4 overflow-hidden rounded-lg border border-line bg-surface" aria-labelledby="project-usage-title">
      <div className="flex flex-col gap-3 border-b border-line px-5 py-4 sm:flex-row sm:items-center">
        <div className="flex items-start gap-3"><span className="grid size-9 shrink-0 place-items-center rounded-md bg-warn-soft text-warn"><Coins size={17} /></span><div><h2 id="project-usage-title" className="text-sm font-semibold text-ink">Project token usage & estimated cost</h2><p className="mt-1 text-[10px] text-muted">Saved provider usage across every project. Costs use the backend rate card and update with the control-plane snapshot.</p></div></div>
        <div className="flex gap-2 sm:ml-auto"><Badge severity="info">{formatTokens(portfolioTokens)} tokens</Badge><Badge severity="info">{formatEstimatedCost(portfolioCost)} estimated</Badge></div>
      </div>
      {projectUsage.length === 0 ? <div className="p-8 text-center text-xs text-muted">No project usage yet. Missions launched inside a project report their tokens and cost here.</div> : <div className="overflow-x-auto"><table className="w-full min-w-[760px] text-left"><thead className="border-b border-line bg-surface-2 text-[9px] font-bold uppercase tracking-[.12em] text-muted"><tr><th className="px-5 py-3">Project</th><th className="px-4 py-3">Orchestration</th><th className="px-4 py-3 text-right">Input</th><th className="px-4 py-3 text-right">Output</th><th className="px-4 py-3 text-right">Total tokens</th><th className="px-4 py-3 text-right">Estimated cost</th><th className="px-5 py-3" aria-label="Open project" /></tr></thead><tbody className="divide-y divide-line">{usageRows.length === 0 && <tr><td colSpan={7} className="px-5 py-6 text-center text-xs text-muted">No project has recorded usage yet.</td></tr>}{usageRows.map(({ row: item, share }) => <tr key={item.project_id} className={selectedProject?.id === item.project_id ? "bg-warn-soft" : "hover:bg-surface-2"}><td className="px-5 py-4"><div className="flex items-center gap-3"><span className="grid size-8 place-items-center rounded-md bg-surface-3 text-ink-2"><FolderKanban size={14} /></span><div><Link href={`/projects/${item.project_id}`} className="text-xs font-semibold text-ink hover:text-accent">{item.project_title}</Link><span className="mt-0.5 block font-mono text-[9px] text-faint">{item.project_ref}</span></div></div></td><td className="px-4 py-4"><div className="flex items-center gap-2 text-xs font-semibold text-ink-2"><Workflow size={13} className="text-ok" />{item.orchestrator} · {item.workflow_engine}</div><span className="mt-1 block text-[9px] text-faint">{item.workflow_types.join(" · ") || "No workflow launched"}</span></td><td className="px-4 py-4 text-right font-mono text-xs tabular-nums text-ink-2">{formatTokens(item.input_tokens)}</td><td className="px-4 py-4 text-right font-mono text-xs tabular-nums text-ink-2">{formatTokens(item.output_tokens)}</td><td className="px-4 py-4 text-right"><b className="font-mono text-sm tabular-nums text-ink">{formatTokens(item.total_tokens)}</b></td><td className="px-4 py-4 text-right"><span className="font-mono text-sm font-semibold tabular-nums text-ink">{formatEstimatedCost(item.estimated_cost_usd)}</span>{share > 0 && <span className="ml-auto mt-1.5 block h-1 w-20 overflow-hidden rounded-full bg-surface-3" title={`${share}% of estimated portfolio cost`} aria-hidden="true"><span className="block h-1 rounded-full bg-accent-fill" style={{ width: `${share}%` }} /></span>}</td><td className="px-5 py-4 text-right"><Link href={`/projects/${item.project_id}`} aria-label={`Open ${item.project_title} board`} className="inline-flex size-8 items-center justify-center rounded-md border border-line text-accent-text hover:bg-accent-soft"><ArrowUpRight size={13} /></Link></td></tr>)}</tbody></table>{usageRanking.idle.length > 0 && <button type="button" aria-expanded={showIdleProjects} onClick={() => setShowIdleProjects((value) => !value)} className="w-full border-t border-line px-5 py-3 text-left text-xs font-semibold text-accent-text hover:bg-surface-2 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-[-2px]">{showIdleProjects ? "Hide" : "Show"} {usageRanking.idle.length} project{usageRanking.idle.length === 1 ? "" : "s"} with no recorded usage</button>}</div>}
    </section>

    <section className="mt-4 grid items-start gap-4 xl:grid-cols-[minmax(0,1.65fr)_minmax(340px,.8fr)]">
      <Card className="overflow-hidden border-line-strong"><CardHeader className="bg-surface"><div><div className="mb-1 flex items-center gap-2"><span className="grid size-7 place-items-center rounded-md bg-accent-fill text-white"><Waypoints size={14} /></span><CardTitle>Execution Topology</CardTitle></div><p className="text-[11px] text-muted">Saved execution structure. Connections do not measure live traffic.</p></div><div className="flex flex-wrap justify-end gap-3 text-[9px] font-semibold text-muted"><span className="text-ok">● Registered</span><span className="text-warn">● Suspended</span><span className="text-bad">┄ Blocked</span><span className="flex items-center gap-1"><AlienAgentDot />External guest</span></div></CardHeader><CardContent className="control-grid p-0"><TopologyGraph compact agents={agents} devices={scopedDevices} alienAgents={alienInventory.agents ?? []} alienTasks={alienInventory.tasks ?? []} projectID={selectedProject?.id} animate={snapshot.backendStatus === "healthy" && runningMissions > 0} /></CardContent><div className="flex items-center gap-5 border-t border-line bg-surface px-5 py-3 text-[10px] text-muted"><span><b className="text-ink">{agents.length}</b> identities</span><span><b className="text-ink">{scopedDevices.length}</b> computers</span><span><b className="text-ink">{scopedJobs.length}</b> specialist jobs</span><Link href="/agents" className="ml-auto inline-flex items-center gap-1 font-semibold text-accent-text">Open fleet <ArrowUpRight size={12} /></Link></div></Card>

      <Card className="flex min-h-[452px] flex-col overflow-hidden"><CardHeader className="bg-surface text-ink"><div><div className="flex items-center gap-2"><span className="relative flex size-2"><span className="absolute inline-flex size-full animate-ping rounded-full bg-ok-fill opacity-60" /><span className="relative inline-flex size-2 rounded-full bg-ok-fill" /></span><CardTitle className="text-ink">Operations Stream</CardTitle></div><p className="mt-1 text-[10px] text-faint">Structured events from durable execution</p></div><Badge severity={snapshot.backendStatus === "healthy" ? "safe" : "warning"}>{snapshot.backendStatus === "healthy" ? "Polling 5s" : snapshot.backendStatus === "connecting" ? "Connecting" : "Offline · saved events"}</Badge></CardHeader><div className="flex-1">{stream.shown.length === 0 && <div className="grid min-h-72 place-items-center p-8 text-center"><div><Radio className="mx-auto text-faint" size={26} /><p className="mt-3 text-xs text-muted">{stream.hiddenHeartbeats ? "Only heartbeats were recorded recently." : "No events yet. Every step of a mission appears here as it is saved."}</p></div></div>}{stream.shown.slice(0, 4).map((event) => <ActivityRow key={event.id} event={event} />)}</div><Link href="/activity" className="flex h-11 items-center justify-center gap-2 border-t border-line bg-surface-2 text-xs font-semibold text-accent-text hover:bg-accent-soft">Open complete activity stream{stream.hiddenHeartbeats ? ` · ${stream.hiddenHeartbeats} heartbeat${stream.hiddenHeartbeats === 1 ? "" : "s"} hidden` : ""} <ArrowUpRight size={13} /></Link></Card>
    </section>

    <section className="mt-4 grid gap-4 xl:grid-cols-[minmax(0,1.35fr)_minmax(300px,.65fr)]">
      <Card className={approvals.length ? "border-warn-line" : ""}><CardHeader className={approvals.length ? "bg-warn-soft" : ""}><div><div className="flex items-center gap-2"><span className={`grid size-7 place-items-center rounded-md ${approvals.length ? "bg-warn-fill text-white" : "bg-ok-soft text-ok"}`}><UserCheck size={14} /></span><CardTitle>Human Authority Queue</CardTitle></div><p className="mt-1 text-[10px] text-muted">Exact proposed actions that require an owner decision</p></div><Badge severity={approvals.length ? "warning" : "safe"}>{approvals.length} pending</Badge></CardHeader><div>{approvals.length === 0 && <div className="flex items-center gap-3 p-6"><span className="grid size-10 place-items-center rounded-full bg-ok-soft text-ok"><CheckCircle2 size={18} /></span><div><b className="text-sm text-ink">Queue clear</b><p className="mt-0.5 text-xs text-muted">Nothing is waiting for your decision. Commands and outside changes stop here first.</p></div><Link href="/approvals" className="ml-auto text-xs font-semibold text-accent-text">Approval history</Link></div>}{approvals.slice(0, 3).map((approval) => <div key={approval.id} className="grid gap-4 border-b border-line p-5 last:border-0 md:grid-cols-[1fr_auto] md:items-center"><div className="min-w-0"><div className="flex flex-wrap items-center gap-2"><b className="text-sm text-ink">{approval.action}</b><Badge severity={severityForRisk(approval.risk)}>Risk {approval.risk}</Badge></div><p className="mt-1 text-[10px] font-medium uppercase tracking-wide break-words text-faint">{approval.agent} → {approval.target}</p><p className="mt-2 text-xs leading-5 text-ink-2">{approval.reason}</p><ExactProposal request={approval} /><div className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-[9px] text-muted"><span>Blast radius: <b className="text-ink-2">{approval.blastRadius}</b></span><span>Evidence: <b className="text-ink-2">{approval.evidence}</b></span><span>Confidence: <b className="text-ink-2">{approval.confidence == null ? "Not assessed" : `${approval.confidence}% · supplied score`}</b></span></div></div><div className="flex gap-2"><Button disabled={!canApprove(approval)} onClick={() => void actOnApproval(approval.recordId || approval.id, "approve")}>Approve once</Button><Button variant="danger" onClick={() => void actOnApproval(approval.recordId || approval.id, "deny")}>Deny</Button></div></div>)}</div></Card>

      <Card><CardHeader><div><CardTitle>Trust & Evidence</CardTitle><p className="mt-1 text-[10px] text-muted">Only persisted records in this scope</p></div><Badge severity={unverifiedEvidence ? "warning" : "info"}>{unverifiedEvidence ? "Review needed" : suppliedEvidence ? "Supplied records" : "No evidence yet"}</Badge></CardHeader><CardContent><div className="grid grid-cols-2 gap-3"><RecordTile label="Supplied evidence" value={suppliedEvidence} icon={FileCheck2} severity="safe" /><RecordTile label="Unverified" value={unverifiedEvidence} icon={ShieldAlert} severity={unverifiedEvidence ? "warning" : "safe"} /><RecordTile label="Accepted decisions" value={scopedDecisions.filter((item) => item.status === "accepted").length} icon={ShieldCheck} severity="restricted" /><RecordTile label="Failed runs" value={incidents} icon={Siren} severity={incidents ? "critical" : "safe"} /></div><div className="mt-4 rounded-md border border-line bg-surface-2 p-3 text-[10px] leading-4 text-muted"><b className="text-ink-2">Coverage boundary:</b> Prompt-injection and behavior findings are listed under Security, not in this panel.</div><Link href="/evidence" className="mt-4 inline-flex items-center gap-1 text-xs font-semibold text-accent-text">Inspect evidence records <ArrowUpRight size={12} /></Link></CardContent></Card>
    </section>

    <section className="mt-4 overflow-hidden rounded-lg border border-line bg-surface"><div className="flex flex-col gap-3 border-b border-line px-5 py-4 sm:flex-row sm:items-center"><div><h2 className="text-sm font-semibold text-ink">Durable Record Ledger</h2><p className="mt-0.5 text-[10px] text-muted">PostgreSQL records committed by the current operational scope</p></div><div className="sm:ml-auto"><Badge severity="info">Append-only audit</Badge></div></div><div className="grid grid-cols-2 divide-x divide-y divide-line sm:grid-cols-4 xl:grid-cols-8 xl:divide-y-0">{[["Sessions", scopedSessions], ["Runs", scopedRuns.length], ["Specialist jobs", scopedJobs.length], ["Results", scopedResults.length], ["Evidence", scopedEvidence.length], ["Artifacts", artifactCount], ["Decisions", scopedDecisions.length], ["Device jobs", scopedDeviceJobs.length]].map(([label, value]) => <div key={String(label)} className="px-4 py-4"><b className="block text-xl tabular-nums text-ink">{value}</b><span className="mt-1 block text-[9px] font-bold uppercase tracking-wide text-faint">{label}</span></div>)}</div></section>
    </>}
  </div>;
}

type DashboardActivity = ReturnType<typeof useControlPlane>["snapshot"]["activities"][number];

function ActivityRow({ event }: { event: DashboardActivity }) {
  const dot = event.severity === "critical" ? "bg-bad-fill" : event.severity === "elevated" ? "bg-warn-fill" : event.severity === "safe" ? "bg-ok-fill" : event.severity === "warning" ? "bg-warn-fill" : "bg-accent-fill";
  return <div className="group flex gap-3 border-b border-line px-4 py-3 last:border-0 hover:bg-surface-2"><span className={`mt-1.5 size-2 shrink-0 rounded-full ${dot}`} /><div className="min-w-0 flex-1"><div className="flex items-center gap-2"><b className="truncate text-xs text-ink">{event.agent}</b><span className="ml-auto shrink-0 font-mono text-[9px] text-faint">{event.time}</span></div><div className="mt-1 truncate font-mono text-[10px] text-ink-2">{event.action} → {event.resource}</div><div className="mt-2 flex items-center gap-2"><Badge severity={event.severity}>{event.policy}</Badge></div></div></div>;
}

function RecordTile({ label, value, icon: Icon, severity }: { label: string; value: number; icon: LucideIcon; severity: Severity }) {
  const tones: Record<Severity, string> = { safe: "bg-ok-soft text-ok", info: "bg-accent-soft text-accent-text", warning: "bg-warn-soft text-warn", elevated: "bg-warn-soft text-warn", critical: "bg-bad-soft text-bad", restricted: "bg-violet-soft text-violet", inactive: "bg-surface-3 text-muted" };
  return <div className="rounded-lg border border-line bg-surface p-3"><span className={`grid size-7 place-items-center rounded-md ${tones[severity]}`}><Icon size={14} /></span><b className="mt-3 block text-xl tabular-nums text-ink">{value}</b><small className="mt-0.5 block text-[8px] font-bold uppercase tracking-wide text-faint">{label}</small></div>;
}
