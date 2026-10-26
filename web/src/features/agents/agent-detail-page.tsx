"use client";
import { useCallback, useState } from "react";
import Link from "next/link";
import { Ban, Inbox, KeyRound, LockKeyhole, ShieldCheck, Wrench } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Badge, severityForRisk } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Progress } from "@/components/ui/progress";
import { AuthorityPage } from "@/features/platform/governance";
import { Notice, SeverityBadge, StatusBadge, useAction, useResource, when } from "@/features/platform/shared";
import { useControlPlane } from "@/hooks/use-control-plane";
import { cn } from "@/lib/utils";
import { platform } from "@/services/platform";
import type { Agent, ControlPlaneSnapshot, ScoreFactor } from "@/types/control-plane";

const tabs = ["Overview", "Authority", "Activity", "Memory", "Evidence", "Security", "Configuration"];

/** The authority subject and quarantine target the backend knows this
 *  agent by: the executive, a specialist role, or a registered computer. */
function identity(agent: Agent, snapshot: ControlPlaneSnapshot) {
  if (agent.id === "agent-jarvis") return { subject: "jarvis", findingSubject: "jarvis", quarantine: null };
  if (snapshot.devices.some((device) => device.id === agent.id)) return { subject: `device:${agent.id}`, findingSubject: agent.id, quarantine: { type: "device", id: agent.id, label: "Quarantine computer" } };
  const role = snapshot.records?.jobs.find((job) => job.id === agent.id)?.assigned_role ?? "";
  return { subject: role, findingSubject: role, quarantine: agent.runId ? { type: "run", id: agent.runId, label: "Quarantine run" } : null };
}

function Factors({ title, factors, sign }: { title: string; factors: ScoreFactor[]; sign: string }) {
  if (!factors.length) return null;
  return <div><h3 className="mb-1 text-[10px] font-bold uppercase tracking-wide text-muted">{title}</h3><ul className="grid gap-1">{factors.map((factor) => <li key={factor.label} className="flex justify-between gap-3 text-xs"><span className="text-ink-2">{factor.label}</span><b className="tabular-nums text-ink">{sign}{Math.abs(factor.points)}</b></li>)}</ul></div>;
}

export function AgentDetailPage({ id }: { id: string }) {
  const { snapshot, cancelRun } = useControlPlane();
  const agent = snapshot.agents.find((a) => a.id === id);
  const [tab, setTab] = useState("Overview");
  const action = useAction();
  if (!agent) return <Card><CardContent className="py-10 text-center text-sm text-muted">{snapshot.backendStatus === "connecting" ? "Loading agent…" : "No agent with this ID exists in this organization."}</CardContent></Card>;
  const who = identity(agent, snapshot);
  const run = snapshot.records?.runs.find((item) => item.id === agent.runId);
  const created = run?.created_at ?? snapshot.devices.find((device) => device.id === agent.id)?.created_at;
  const jobs = snapshot.records?.jobs.filter((item) => item.run_id === agent.runId) ?? [];
  const finishedJobs = jobs.filter((item) => ["completed", "failed", "canceled"].includes(item.status)).length;
  const progress = run?.status === "completed" ? 100 : jobs.length ? Math.round((finishedJobs / jobs.length) * 100) : run ? 10 : 0;
  const quarantine = () => {
    if (!who.quarantine) return;
    const reason = window.prompt(`Reason for quarantining ${agent.name}? This is recorded in the audit log.`);
    if (!reason?.trim()) return;
    void action.run("quarantine", () => platform.quarantine(who.quarantine!.type, who.quarantine!.id, reason.trim()), who.quarantine.type === "device" ? "Computer suspended. Release it on the Quarantine page." : "Run cancelled and recorded as quarantined.");
  };
  return <>
    <PageHeader eyebrow={`Agent Fleet / ${agent.id}`} title={agent.name} description={`${agent.type}. Values on this page come from durable runs, registered computers, and the backend's trust scoring.`} status={agent.status}
      actions={agent.runId && agent.status === "active" ? <Button variant="danger" onClick={() => void cancelRun(agent.runId!)}><Ban size={13} />Cancel run</Button> : undefined} />
    <Notice error={action.error} notice={action.notice} />
    <div role="tablist" className="mb-4 flex gap-1 overflow-x-auto border-b border-line">{tabs.map((name) => <button key={name} role="tab" aria-selected={tab === name} onClick={() => setTab(name)} className={cn("whitespace-nowrap border-b-2 px-3 py-2 text-xs font-semibold transition", tab === name ? "border-accent text-accent-text" : "border-transparent text-muted hover:text-ink")}>{name}</button>)}</div>
    {tab === "Authority" ? (who.subject ? <AuthorityPage subject={who.subject} embedded /> : <Card><CardContent className="text-sm text-muted">This job has no recorded role.</CardContent></Card>)
      : tab === "Security" ? <SecurityTab subject={who.findingSubject} />
      : tab !== "Overview" ? <AgentTab name={tab} agent={agent} snapshot={snapshot} />
      : <div className="grid gap-4 xl:grid-cols-[1.25fr_.75fr]">
        <div className="space-y-4">
          <Card><CardHeader><CardTitle>Agent passport</CardTitle><Badge severity={agent.attestation === "Verified" ? "safe" : agent.attestation === "Not attested" ? "inactive" : "critical"}>{agent.attestation}</Badge></CardHeader><CardContent><dl className="grid gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">{[["Agent ID", agent.id], ["Name", agent.name], ["Version", agent.version], ["Agent type", agent.type], ["Model", agent.model], ["Created", created ? new Date(created).toLocaleString("en-US") : "Not recorded"], ["Environment", agent.environment], ["Runtime", agent.runtime], ["Public key", agent.publicKey]].map(([k, v]) => <div key={k}><dt className="text-[10px] font-bold uppercase tracking-wide text-muted">{k}</dt><dd className="mt-1 break-all text-xs font-medium text-ink">{v}</dd></div>)}</dl></CardContent></Card>
          <div className="grid gap-4 md:grid-cols-2">
            <Card><CardHeader><CardTitle>Current mission</CardTitle><StatusBadge status={run?.status ?? "idle"} label={run?.status.replaceAll("_", " ") ?? "no active run"} /></CardHeader><CardContent><b className="text-sm text-ink">{agent.mission}</b><p className="mt-2 text-xs text-muted">{agent.task}</p><Progress value={progress} className="mt-4" label="Mission progress" /><div className="mt-2 flex justify-between text-[11px] text-muted"><span>{finishedJobs} of {jobs.length} delegated jobs finished</span><span>{progress}%</span></div></CardContent></Card>
            <Card><CardHeader><CardTitle>Persisted records</CardTitle></CardHeader><CardContent className="space-y-2">{[["Jobs", jobs.length], ["Results", snapshot.records?.results.filter((result) => jobs.some((job) => job.id === result.job_id)).length ?? 0], ["Evidence", snapshot.records?.evidence.filter((evidence) => snapshot.records.results.some((result) => result.id === evidence.result_id && jobs.some((job) => job.id === result.job_id))).length ?? 0], ["Run events", snapshot.records?.events.filter((event) => event.run_id === agent.runId).length ?? 0]].map(([k, v]) => <div key={String(k)} className="flex justify-between border-b border-line pb-2 text-xs last:border-0"><span className="text-ink-2">{k}</span><b className="tabular-nums text-ink">{v}</b></div>)}</CardContent></Card>
          </div>
        </div>
        <div className="space-y-4">
          <Card><CardHeader><CardTitle>Trust and risk</CardTitle><ShieldCheck className="text-ok" size={18} /></CardHeader><CardContent className="grid gap-4">
            <div className="grid grid-cols-2 gap-3"><div><span className="text-[10px] font-bold uppercase tracking-wide text-muted">Trust</span><b className="block text-3xl font-semibold tabular-nums text-ink">{agent.trust ?? "—"}</b><span className="text-[11px] text-muted">{agent.trust == null ? `needs 3 outcomes (has ${agent.samples ?? 0})` : `from ${agent.samples} outcomes`}</span></div>
              <div><span className="text-[10px] font-bold uppercase tracking-wide text-muted">Risk</span><b className="block text-3xl font-semibold tabular-nums text-ink">{agent.riskScored === false ? "Not scored" : agent.risk}</b>{agent.riskScored !== false && <Badge severity={severityForRisk(agent.risk)}>{agent.risk >= 60 ? "elevated" : agent.risk >= 35 ? "moderate" : "low"}</Badge>}</div></div>
            <Factors title="Risk comes from" factors={agent.riskFactors ?? []} sign="+" />
            <Factors title="Trust adjustments" factors={agent.trustFactors ?? []} sign="" />
          </CardContent></Card>
          <Card><CardHeader><CardTitle>Containment</CardTitle></CardHeader><CardContent className="grid gap-2">
            {who.quarantine && <Button variant="danger" className="justify-start" disabled={action.busy !== ""} onClick={quarantine}><LockKeyhole size={14} />{who.quarantine.label}</Button>}
            <Link href="/tools"><Button variant="outline" className="w-full justify-start"><Wrench size={14} />Disable a tool for all runs</Button></Link>
            <Link href="/autonomy"><Button variant="outline" className="w-full justify-start"><KeyRound size={14} />Change autonomy limits</Button></Link>
            <p className="text-[11px] leading-4 text-muted">{who.quarantine?.type === "run" ? "Quarantining a specialist cancels its run; it cannot be undone." : who.quarantine?.type === "device" ? "Quarantine suspends the computer until released." : "Rori is contained through autonomy limits and tool policies."}</p>
          </CardContent></Card>
        </div>
      </div>}
  </>;
}

function SecurityTab({ subject }: { subject: string }) {
  const load = useCallback(() => platform.findings(), []);
  const { data, error } = useResource(load, 30_000);
  const findings = (data ?? []).filter((finding) => finding.subject_id === subject);
  return <Card><CardHeader><CardTitle>Security findings</CardTitle><Badge severity={findings.some((f) => f.status !== "resolved") ? "warning" : "safe"}>{findings.length}</Badge></CardHeader><CardContent className="grid gap-2">
    <Notice error={error} />
    {findings.length === 0 ? <p className="text-sm text-muted">No findings name this identity.</p> : findings.map((finding) => <div key={finding.id} className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-line px-3 py-2"><span className="min-w-0"><b className="block text-sm text-ink">{finding.title}</b><span className="text-xs text-muted">{finding.ref} · {finding.rule} · {when(finding.last_seen)}</span></span><span className="flex gap-2"><SeverityBadge severity={finding.severity} /><StatusBadge status={finding.status} /></span></div>)}
    <Link className="text-xs font-semibold text-accent-text hover:underline" href="/security/threats">All threats</Link>
  </CardContent></Card>;
}

function AgentTab({ name, agent, snapshot }: { name: string; agent: Agent; snapshot: ControlPlaneSnapshot }) {
  const runID = agent.runId;
  const jobs = snapshot.records?.jobs.filter((job) => job.run_id === runID) ?? [];
  const resultIDs = new Set(snapshot.records?.results.filter((result) => jobs.some((job) => job.id === result.job_id)).map((result) => result.id) ?? []);
  const rows = name === "Activity" ? (snapshot.records?.events.filter((event) => event.run_id === runID).map((event) => ({ id: String(event.id), title: event.type, detail: `${event.actor} · ${event.outcome} · ${new Date(event.created_at).toLocaleString("en-US")}` })) ?? [])
    : name === "Evidence" ? (snapshot.records?.evidence.filter((evidence) => resultIDs.has(evidence.result_id)).map((evidence) => ({ id: evidence.id, title: evidence.kind.replaceAll("_", " "), detail: evidence.content })) ?? [])
    : name === "Memory" ? (snapshot.records?.artifacts.filter((artifact) => artifact.run_id === runID).map((artifact) => ({ id: artifact.id, title: artifact.kind, detail: artifact.content })) ?? [])
    : [];
  if (name === "Configuration") return <Card><CardContent><dl className="grid gap-4 sm:grid-cols-2">{[["Runtime", agent.runtime], ["Model", agent.model], ["Environment", agent.environment], ["Version", agent.version], ["Authority", agent.authority]].map(([k, v]) => <div key={k}><dt className="text-[10px] font-bold uppercase tracking-wide text-muted">{k}</dt><dd className="mt-1 text-sm text-ink">{v}</dd></div>)}</dl></CardContent></Card>;
  if (rows.length) return <Card><CardHeader><CardTitle>{name} records</CardTitle><Badge severity="info">{rows.length}</Badge></CardHeader><CardContent className="space-y-2">{rows.map((row) => <div key={row.id} className="rounded-md border border-line p-3"><b className="text-xs capitalize text-ink">{row.title}</b><p className="mt-1 line-clamp-4 whitespace-pre-wrap text-xs text-ink-2">{row.detail}</p></div>)}</CardContent></Card>;
  return <Card><CardContent className="flex min-h-56 flex-col items-center justify-center gap-2 text-center"><Inbox className="text-faint" /><b className="text-sm text-ink">No {name.toLowerCase()} records</b><p className="max-w-sm text-xs text-muted">{agent.runId ? "This identity's run has not produced any yet." : "This identity is not tied to a run."}</p></CardContent></Card>;
}
