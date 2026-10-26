"use client";
import Link from "next/link";
import { FormEvent, useEffect, useState } from "react";
import { AlertTriangle, CheckCircle2, Circle, KeyRound, Rocket, Search, Wallet, X } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Progress } from "@/components/ui/progress";
import { Button } from "@/components/ui/button";
import { useControlPlane } from "@/hooks/use-control-plane";
import { browserControlPlaneService } from "@/services/browser-control-plane";
import { projectService, type ProjectPortfolio } from "@/services/projects";

function MissionLaunchPanel({ onClose }: { onClose: () => void }) {
  const { snapshot, launchMission, readiness } = useControlPlane();
  const providerCheck = readiness?.checks.find((check) => check.key === "providers");
  const credentialReady = providerCheck ? providerCheck.status === "ok" : null;
  const [title, setTitle] = useState("");
  const [message, setMessage] = useState("");
  const [portfolio, setPortfolio] = useState<ProjectPortfolio>({ projects: [], objectives: [], runs: [] });
  const [projectId, setProjectId] = useState("");
  const [objectiveId, setObjectiveId] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    const requestedProject = new URLSearchParams(window.location.search).get("project") ?? "";
    projectService.list().then((projects) => {
      if (active) {
        setPortfolio(projects);
        const activeProjects = projects.projects.filter((project) => project.status === "active");
        if (activeProjects.some((project) => project.id === requestedProject)) setProjectId(requestedProject);
        else if (activeProjects.length === 1) setProjectId(activeProjects[0].id);
      }
    }).catch((cause: unknown) => { if (active) setError(cause instanceof Error ? cause.message : "Could not load mission projects"); });
    return () => { active = false; };
  }, []);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setSubmitting(true); setError("");
    try {
      await launchMission({ title, message, project_id: projectId, objective_id: objectiveId });
      setTitle(""); setMessage(""); onClose();
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Mission submission failed"); }
    finally { setSubmitting(false); }
  }

  const ready = credentialReady === true && snapshot.backendStatus === "healthy";
  return <Card className="mb-4 border-accent-line shadow-[0_8px_30px_rgba(37,99,235,.08)]">
    <CardHeader><div><CardTitle>Launch a durable mission</CardTitle><p className="mt-1 text-xs text-muted">Creates a saved session and Temporal workflow. You can close the browser while it runs.</p></div><button onClick={onClose} className="rounded p-1 text-faint hover:bg-hover" aria-label="Close mission form"><X size={16} /></button></CardHeader>
    <CardContent>
      {credentialReady === false && <div className="mb-4 flex items-start gap-3 rounded-md border border-warn-line bg-warn-soft p-3 text-xs text-warn"><AlertTriangle className="mt-0.5 shrink-0" size={16} /><div><b className="block">Provider setup required</b>{providerCheck?.detail ?? "Connect a model provider before launching work."}<Link href="/settings/vault" className="mt-1 flex items-center gap-1 font-semibold text-accent-text hover:underline"><KeyRound size={12} />Open Credential Vault</Link></div></div>}
      {snapshot.backendStatus !== "healthy" && <div className="mb-4 rounded-md border border-bad-line bg-bad-soft p-3 text-xs text-bad">The Go backend must be connected before a mission can be submitted.</div>}
      {error && <div role="alert" className="mb-4 rounded-md border border-bad-line bg-bad-soft p-3 text-xs text-bad">{error}</div>}
      <div className="mb-4 grid gap-3 md:grid-cols-2"><label className="text-xs font-semibold text-ink-2">Project <span className="font-normal text-faint">optional</span><select className="mt-1 h-10 w-full rounded-md border border-line-strong bg-surface px-3 text-sm" value={projectId} onChange={(event) => { setProjectId(event.target.value); setObjectiveId(""); }}><option value="">Unscoped mission</option>{portfolio.projects.filter((project) => project.status === "active").map((project) => <option key={project.id} value={project.id}>{project.ref} · {project.title}</option>)}</select></label><label className="text-xs font-semibold text-ink-2">Objective <span className="font-normal text-faint">optional</span><select disabled={!projectId} className="mt-1 h-10 w-full rounded-md border border-line-strong bg-surface px-3 text-sm disabled:bg-surface-3" value={objectiveId} onChange={(event) => setObjectiveId(event.target.value)}><option value="">No specific objective</option>{portfolio.objectives.filter((objective) => objective.project_id === projectId && objective.status === "active").map((objective) => <option key={objective.id} value={objective.id}>{objective.ref} · {objective.title}</option>)}</select></label></div>
      <form onSubmit={submit} className="grid gap-4 lg:grid-cols-[.7fr_1.3fr_auto] lg:items-end">
        <label className="text-xs font-semibold text-ink-2">Mission title<input required maxLength={160} value={title} onChange={(event) => setTitle(event.target.value)} className="mt-1 h-10 w-full rounded-md border border-line-strong px-3 outline-none focus:border-accent focus:ring-2 focus:ring-accent/30" placeholder="Competitive landscape" /></label>
        <label className="text-xs font-semibold text-ink-2">Mission brief<textarea required maxLength={16000} rows={3} value={message} onChange={(event) => setMessage(event.target.value)} className="mt-1 block min-h-10 w-full resize-y rounded-md border border-line-strong px-3 py-2 outline-none focus:border-accent focus:ring-2 focus:ring-accent/30" placeholder="Investigate the topic, delegate where useful, review the evidence, and return a recommendation…" /></label>
        <Button type="submit" className="h-10" disabled={!ready || submitting || !title.trim() || !message.trim()}><Rocket size={14} />{submitting ? "Launching…" : "Launch mission"}</Button>
      </form>
    </CardContent>
  </Card>;
}

/** Raises one run's spending limit; raising it resumes steps paused on it. */
function RunBudgetControl({ runID }: { runID: string }) {
  const { refresh } = useControlPlane();
  const [limit, setLimit] = useState("");
  const [state, setState] = useState<{ busy: boolean; message: string; error: boolean }>({ busy: false, message: "", error: false });
  async function save(event: FormEvent) {
    event.preventDefault();
    const value = Number(limit);
    if (!Number.isFinite(value) || value <= 0) { setState({ busy: false, message: "Enter a positive amount in USD.", error: true }); return; }
    setState({ busy: true, message: "", error: false });
    try {
      const budget = await browserControlPlaneService.setRunBudget(runID, value);
      setState({ busy: false, message: `Limit set to $${value.toFixed(2)}; $${budget.spent_usd.toFixed(4)} spent so far.`, error: false });
      setLimit(""); await refresh();
    } catch (cause) { setState({ busy: false, message: cause instanceof Error ? cause.message : "Could not change the limit", error: true }); }
  }
  return <form onSubmit={save} className="mb-4 flex flex-wrap items-center gap-2 rounded-lg border border-line bg-surface-2 px-4 py-3 text-xs">
    <Wallet size={14} className="text-accent-text" /><span className="font-semibold text-ink">Run budget</span>
    <span className="text-muted">Raise this run&apos;s USD limit; paused steps resume.</span>
    <input aria-label="New run limit in USD" inputMode="decimal" placeholder="e.g. 5" value={limit} onChange={(event) => setLimit(event.target.value)} className="h-8 w-24 rounded-md border border-line-strong bg-surface px-2 sm:ml-auto" />
    <Button type="submit" variant="secondary" disabled={state.busy || !limit.trim()}>{state.busy ? "Saving…" : "Set limit"}</Button>
    {state.message && <span role="status" className={`w-full ${state.error ? "text-bad" : "text-ok"}`}>{state.message}</span>}
  </form>;
}

export function MissionsPage() {
  const { snapshot, cancelRun, resumeRun } = useControlPlane();
  const missions = snapshot.missions;
  const [selectedId, setSelectedId] = useState("");
  const [launchOpen, setLaunchOpen] = useState(false);
  const selected = missions.find((mission) => mission.id === selectedId) ?? missions[0];
  const selectedJobs = snapshot.records?.jobs.filter((job) => job.run_id === selected?.id) ?? [];
  const selectedArtifacts = snapshot.records?.artifacts.filter((artifact) => artifact.run_id === selected?.id) ?? [];
  const selectedEvents = snapshot.records?.events.filter((event) => event.run_id === selected?.id) ?? [];
  useEffect(() => {
    const frame = requestAnimationFrame(() => {
      const params = new URLSearchParams(window.location.search);
      if (params.get("launch") === "1") setLaunchOpen(true);
      if (params.get("run")) setSelectedId(params.get("run")!);
    });
    return () => cancelAnimationFrame(frame);
  }, []);
  return <>
    <PageHeader eyebrow="Control" title="Mission Control" description="Each mission is a durable Rori run with bounded execution, persisted jobs, and restart recovery." status={snapshot.source === "live" ? `${missions.length} backend runs` : "Demo runs"} actions={<div className="flex gap-2"><Button onClick={() => setLaunchOpen(true)}><Rocket size={14} />Run now</Button><Link href="/work"><Button variant="outline">Plan in work inbox</Button></Link></div>} />
    {launchOpen && <MissionLaunchPanel onClose={() => setLaunchOpen(false)} />}
    {!selected ? <Card><CardContent className="py-12 text-center"><Rocket className="mx-auto mb-3 text-faint" /><b>No missions yet</b><p className="mt-2 text-xs text-muted">Use Run now to send Rori a request, or plan a task with its outcome and success criteria in the work inbox.</p></CardContent></Card> : <div className="grid gap-4 xl:grid-cols-[1fr_1.15fr]">
      <Card><CardHeader><CardTitle>Durable Missions</CardTitle><Badge severity="safe">{missions.length} tracked</Badge></CardHeader><div>{missions.map((mission) => <button key={mission.id} onClick={() => setSelectedId(mission.id)} className={`block w-full border-b p-4 text-left last:border-0 ${selected.id === mission.id ? "bg-accent-soft" : "hover:bg-surface-2"}`}><div className="flex items-start"><div><b className="text-xs">{mission.name}</b><small className="block text-[9px] text-faint">{mission.id} · {mission.coordinator}</small></div><Badge className="ml-auto" severity={mission.status === "running" || mission.status === "completed" ? "safe" : mission.status === "failed" ? "critical" : "warning"}>{mission.status}</Badge></div><Progress value={mission.completion} className="mt-3" /><div className="mt-1 flex justify-between text-[9px] text-muted"><span>{mission.agents} agents</span><span>{mission.completion}%</span></div></button>)}</div></Card>
      <Card><CardHeader><div><CardTitle>{selected.name}</CardTitle><p className="mt-1 font-mono text-[9px] text-faint">{selected.id}</p></div><div className="flex items-center gap-2"><Badge severity={selected.status === "failed" ? "critical" : selected.status === "completed" ? "safe" : selected.status === "waiting_provider" ? "warning" : "info"}>{selected.status.replaceAll("_", " ")}</Badge>{snapshot.source === "live" && selected.status === "waiting_provider" && <Button onClick={() => void resumeRun(selected.id)}>Resume run</Button>}{snapshot.source === "live" && ["queued", "running", "waiting_provider"].includes(selected.status) && <Button variant="danger" onClick={() => void cancelRun(selected.id)}>Cancel run</Button>}</div></CardHeader><CardContent>
        {selected.model && <div className="mb-4 flex flex-wrap items-center gap-2 rounded-lg border border-violet-line bg-violet-soft px-4 py-3 text-[10px] text-violet"><b className="uppercase tracking-wide">Rori routing</b><Badge severity={selected.complexity === "hard" ? "restricted" : selected.complexity === "standard" ? "info" : "safe"}>{selected.complexity ?? "legacy"} · score {selected.complexityScore ?? 0}</Badge><code>{selected.model}</code>{selected.reasoningEffort && <span>reasoning {selected.reasoningEffort}</span>}{Object.entries(selected.roleModels ?? {}).map(([role, model]) => <span key={role}><b>{role}</b> → <code>{model}</code></span>)}</div>}
        <div className="grid grid-cols-3 gap-3 md:grid-cols-5">{[["Progress", `${selected.completion}%`], ["Agents", selected.agents], ["Jobs created", selectedJobs.length], ["Durable events", selectedEvents.length], ["Age", selected.runtime]].map(([key, value]) => <div key={key} className="rounded border bg-surface-2 p-3"><b className="block text-sm">{value}</b><small className="text-[8px] uppercase text-faint">{key}</small></div>)}</div>
        {snapshot.source === "live" && ["queued", "running", "waiting_provider"].includes(selected.status) && <RunBudgetControl key={selected.id} runID={selected.id} />}
        {selected.answer && <div className="mt-5 rounded-lg border border-ok-line bg-ok-soft p-4"><div className="mb-2 flex items-center gap-2 text-xs font-semibold text-ok"><CheckCircle2 size={15} />Durable result</div><p className="whitespace-pre-wrap text-xs leading-6 text-ink-2">{selected.answer}</p></div>}
        {selected.error && <div className="mt-5 rounded-lg border border-bad-line bg-bad-soft p-4 text-xs text-bad"><b className="block">Run failed</b>{selected.error}</div>}
        <div className="mt-6"><div className="mb-4 flex items-center"><h3 className="text-[10px] font-bold uppercase text-muted">Delegated jobs</h3><Badge className="ml-auto" severity="info">{selectedJobs.length} persisted</Badge></div>{selectedJobs.length === 0 ? <div className="rounded border bg-surface-2 p-4 text-xs text-muted">No specialist job was created for this run.</div> : selectedJobs.map((job, index) => <div key={job.id} className="flex gap-3"><div className="flex flex-col items-center">{job.status === "completed" ? <CheckCircle2 size={19} className="text-ok" /> : job.status === "failed" ? <AlertTriangle size={19} className="text-bad" /> : <Circle size={19} className="text-accent-text" />}{index < selectedJobs.length - 1 && <div className="h-10 w-px bg-surface-3" />}</div><div className="pb-4"><div className="flex items-center gap-2"><b className="text-xs">{job.ref} · {job.assigned_role}</b><Badge severity={job.status === "completed" ? "safe" : job.status === "failed" ? "critical" : "warning"}>{job.status}</Badge></div><small className="mt-1 block text-[9px] leading-4 text-muted">{job.objective}</small></div></div>)}</div>
        {selectedArtifacts.length > 0 && <div className="mt-5"><h3 className="mb-3 text-[10px] font-bold uppercase text-muted">Saved artifacts</h3><div className="grid gap-2 md:grid-cols-2">{selectedArtifacts.map((artifact) => <div key={artifact.id} className="rounded border p-3"><b className="text-xs capitalize">{artifact.kind}</b><code className="mt-1 block text-[9px] text-faint">{artifact.id}</code></div>)}</div></div>}
      </CardContent></Card>
    </div>}
  </>;
}

export function ActivityPage() { const { snapshot } = useControlPlane(); const activities = snapshot.activities; const [query, setQuery] = useState(""); const visible = activities.filter((e) => `${e.agent} ${e.action} ${e.resource} ${e.mission} ${e.policy}`.toLowerCase().includes(query.toLowerCase())); return <><PageHeader eyebrow="Observability" title="Activity Stream" description="Every loaded durable backend event with actor, operation, affected record, outcome, and run correlation." status={snapshot.source === "live" ? "Backend events · polling 5s" : "Demo stream"} /><Card><div className="flex flex-wrap items-center gap-3 border-b p-3"><div className="relative min-w-64 flex-1"><Search size={14} className="absolute left-3 top-2.5 text-faint" /><input value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Filter actor, operation, record, run, or outcome…" className="h-9 w-full rounded border pl-9 text-xs outline-none" /></div><span className="text-[10px] text-muted">{visible.length} of {activities.length} loaded events</span></div><div className="divide-y">{visible.length === 0 && <div className="p-10 text-center text-xs text-muted">No events match this filter.</div>}{visible.map((e) => <div key={e.id} className="grid gap-3 p-4 md:grid-cols-[80px_1fr_1fr_1fr_80px_120px]"><span className="font-mono text-[10px] text-faint">{e.time}</span><div><small className="block text-[8px] uppercase text-faint">Actor</small><b className="text-xs">{e.agent}</b></div><div><small className="block text-[8px] uppercase text-faint">Operation</small><code className="text-[11px]">{e.action}</code></div><div><small className="block text-[8px] uppercase text-faint">Record / run</small><span className="text-[10px]">{e.resource}<br />{e.mission}</span></div><div><small className="block text-[8px] uppercase text-faint">Derived risk</small><b>{e.risk}</b></div><Badge severity={e.severity}>{e.policy}</Badge></div>)}</div></Card></>; }

