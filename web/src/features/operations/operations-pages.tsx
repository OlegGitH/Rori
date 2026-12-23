"use client";
import Link from "next/link";
import { FormEvent, useEffect, useState } from "react";
import { Activity, AlertTriangle, CheckCircle2, Circle, KeyRound, Rocket, ShieldCheck, Wallet, X } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { MetricCard } from "@/components/ui/metric-card";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Progress } from "@/components/ui/progress";
import { Button } from "@/components/ui/button";
import { useControlPlane } from "@/hooks/use-control-plane";
import { browserControlPlaneService } from "@/services/browser-control-plane";
import type { Mission } from "@/types/control-plane";
import { projectService, type ProjectPortfolio } from "@/services/projects";

function MissionLaunchPanel({ onClose }: { onClose: () => void }) {
  const { snapshot, launchMission, readiness } = useControlPlane();
  const providerCheck = readiness?.checks.find((check) => check.key === "providers");
  // "attention" means configured but not tested here, for example a key in .env,
  // a local model or the demo. The API accepts the run, so the form must too.
  const credentialReady = providerCheck ? ["ok", "attention"].includes(providerCheck.status) : null;
  const untested = providerCheck?.status === "attention";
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
      {untested && <p className="mb-4 text-xs text-muted">The model provider is configured but has not been tested here. You can launch; if the provider refuses, the run shows why.</p>}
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

const completedWithFailures = (mission: Mission) => mission.status === "completed" && !!mission.failedJobs;
/** A completed run can contain failed jobs; the label says so instead of looking clean. */
const missionStatusLabel = (mission: Mission) => completedWithFailures(mission)
  ? `Completed, ${mission.failedJobs} job${mission.failedJobs === 1 ? "" : "s"} failed`
  : mission.status.replaceAll("_", " ");

export function MissionsPage() {
  const { snapshot, cancelRun, resumeRun } = useControlPlane();
  const missions = snapshot.missions;
  const [selectedId, setSelectedId] = useState("");
  const [launchOpen, setLaunchOpen] = useState(false);
  const selected = missions.find((mission) => mission.id === selectedId) ?? missions[0];
  const selectedJobs = snapshot.records?.jobs.filter((job) => job.run_id === selected?.id) ?? [];
  const selectedArtifacts = snapshot.records?.artifacts.filter((artifact) => artifact.run_id === selected?.id) ?? [];
  const selectedEvents = snapshot.records?.events.filter((event) => event.run_id === selected?.id) ?? [];
  const runs = snapshot.records.runs;
  const completed = runs.filter((run) => run.status === "completed").length;
  const finished = runs.filter((run) => ["completed", "failed", "canceled"].includes(run.status)).length;
  useEffect(() => {
    const frame = requestAnimationFrame(() => {
      const params = new URLSearchParams(window.location.search);
      if (params.get("launch") === "1") setLaunchOpen(true);
      if (params.get("run")) setSelectedId(params.get("run")!);
    });
    return () => cancelAnimationFrame(frame);
  }, []);
  return <>
    <PageHeader title="Mission Control" description="Each mission is a durable Rori run with bounded execution, persisted jobs, and restart recovery." status={`${missions.length} runs`} actions={<div className="flex gap-2"><Button onClick={() => setLaunchOpen(true)}><Rocket size={14} />Run now</Button><Link href="/work"><Button variant="outline">Plan in work inbox</Button></Link></div>} />
    {launchOpen && <MissionLaunchPanel onClose={() => setLaunchOpen(false)} />}
    {runs.length > 0 && <div className="mb-4 grid grid-cols-2 gap-3 md:grid-cols-4">
      <MetricCard label="Completed runs" value={completed} icon={CheckCircle2} severity="safe" />
      <MetricCard label="Success rate" value={finished ? `${Math.round((completed / finished) * 100)}%` : "—"} caption={finished ? `of ${finished} finished runs` : "No run has finished"} icon={ShieldCheck} severity={!finished || completed === finished ? "safe" : "warning"} />
      <MetricCard label="Completed specialist jobs" value={snapshot.records.jobs.filter((job) => job.status === "completed").length} icon={Activity} />
      <MetricCard label="In progress" value={runs.length - finished} icon={Rocket} />
    </div>}
    {!selected ? <Card><CardContent className="py-12 text-center"><Rocket className="mx-auto mb-3 text-faint" /><b>No missions yet</b><p className="mx-auto mt-2 max-w-lg text-xs leading-5 text-muted">A mission is one request to Rori. It plans the work, delegates to specialists, has a critic review it, and keeps every step here, even across restarts. A mission needs a connected model provider.</p><div className="mt-4 flex flex-wrap justify-center gap-2"><Button onClick={() => setLaunchOpen(true)}><Rocket size={14} />Launch first mission</Button><Link href="/settings/vault"><Button variant="outline"><KeyRound size={14} />Add a provider key</Button></Link></div></CardContent></Card> : <div className="grid gap-4 xl:grid-cols-[1fr_1.15fr]">
      <Card><CardHeader><CardTitle>Durable Missions</CardTitle><Badge severity="safe">{missions.length} tracked</Badge></CardHeader><div>{missions.map((mission) => <button key={mission.id} onClick={() => setSelectedId(mission.id)} className={`block w-full border-b p-4 text-left last:border-0 ${selected.id === mission.id ? "bg-accent-soft" : "hover:bg-surface-2"}`}><div className="flex items-start"><div><b className="text-xs">{mission.name}</b><small className="block text-[9px] text-faint">{mission.id} · {mission.coordinator}</small></div><Badge className="ml-auto shrink-0" severity={completedWithFailures(mission) ? "warning" : mission.status === "running" || mission.status === "completed" ? "safe" : mission.status === "failed" ? "critical" : "warning"}>{missionStatusLabel(mission)}</Badge></div><Progress value={mission.completion} className="mt-3" /><div className="mt-1 flex justify-between text-[9px] text-muted"><span>{mission.agents} agents</span><span>{mission.completion}%</span></div></button>)}</div></Card>
      <Card><CardHeader><div><CardTitle>{selected.name}</CardTitle><p className="mt-1 font-mono text-[9px] text-faint">{selected.id}</p></div><div className="flex items-center gap-2"><Badge severity={selected.status === "failed" ? "critical" : completedWithFailures(selected) ? "warning" : selected.status === "completed" ? "safe" : selected.status === "waiting_provider" ? "warning" : "info"}>{missionStatusLabel(selected)}</Badge>{selected.status === "waiting_provider" && <Button onClick={() => void resumeRun(selected.id)}>Resume run</Button>}{["queued", "running", "waiting_provider"].includes(selected.status) && <Button variant="danger" onClick={() => void cancelRun(selected.id)}>Cancel run</Button>}</div></CardHeader><CardContent>
        {selected.model && <div className="mb-4 flex flex-wrap items-center gap-2 rounded-lg border border-violet-line bg-violet-soft px-4 py-3 text-[10px] text-violet"><b className="uppercase tracking-wide">Rori routing</b><Badge severity={selected.complexity === "hard" ? "restricted" : selected.complexity === "standard" ? "info" : "safe"}>{selected.complexity ?? "legacy"} · score {selected.complexityScore ?? 0}</Badge><code>{selected.model}</code>{selected.reasoningEffort && <span>reasoning {selected.reasoningEffort}</span>}{Object.entries(selected.roleModels ?? {}).map(([role, model]) => <span key={role}><b>{role}</b> → <code>{model}</code></span>)}</div>}
        <div className="grid grid-cols-3 gap-3 md:grid-cols-5">{[["Progress", `${selected.completion}%`], ["Agents", selected.agents], ["Jobs created", selectedJobs.length], ["Durable events", selectedEvents.length], ["Age", selected.runtime]].map(([key, value]) => <div key={key} className="rounded border bg-surface-2 p-3"><b className="block text-sm">{value}</b><small className="text-[8px] uppercase text-faint">{key}</small></div>)}</div>
        {["queued", "running", "waiting_provider"].includes(selected.status) && <RunBudgetControl key={selected.id} runID={selected.id} />}
        {completedWithFailures(selected) && <div className="mt-5 flex items-start gap-3 rounded-lg border border-warn-line bg-warn-soft p-4 text-xs leading-5 text-warn"><AlertTriangle size={16} className="mt-0.5 shrink-0" /><div><b className="block">{selected.failedJobs === 1 ? "1 specialist job failed" : `${selected.failedJobs} specialist jobs failed`}</b>The run still finished. Check that the result covers their work; the failed jobs are listed below.</div></div>}
        {selected.answer && <div className="mt-5 rounded-lg border border-ok-line bg-ok-soft p-4"><div className="mb-2 flex items-center gap-2 text-xs font-semibold text-ok"><CheckCircle2 size={15} />Durable result</div><p className="whitespace-pre-wrap text-xs leading-6 text-ink-2">{selected.answer}</p></div>}
        {selected.error && <div className="mt-5 rounded-lg border border-bad-line bg-bad-soft p-4 text-xs text-bad"><b className="block">Run failed</b>{selected.error}</div>}
        <div className="mt-6"><div className="mb-4 flex items-center"><h3 className="text-[10px] font-bold uppercase text-muted">Delegated jobs</h3><Badge className="ml-auto" severity="info">{selectedJobs.length} persisted</Badge></div>{selectedJobs.length === 0 ? <div className="rounded border bg-surface-2 p-4 text-xs text-muted">No specialist job was created for this run.</div> : selectedJobs.map((job, index) => <div key={job.id} className="flex gap-3"><div className="flex flex-col items-center">{job.status === "completed" ? <CheckCircle2 size={19} className="text-ok" /> : job.status === "failed" ? <AlertTriangle size={19} className="text-bad" /> : <Circle size={19} className="text-accent-text" />}{index < selectedJobs.length - 1 && <div className="h-10 w-px bg-surface-3" />}</div><div className="pb-4"><div className="flex items-center gap-2"><b className="text-xs">{job.ref} · {job.assigned_role}</b><Badge severity={job.status === "completed" ? "safe" : job.status === "failed" ? "critical" : "warning"}>{job.status}</Badge></div><small className="mt-1 block text-[9px] leading-4 text-muted">{job.objective}</small></div></div>)}</div>
        {selectedArtifacts.length > 0 && <div className="mt-5"><h3 className="mb-3 text-[10px] font-bold uppercase text-muted">Saved artifacts</h3><div className="grid gap-2 md:grid-cols-2">{selectedArtifacts.map((artifact) => <div key={artifact.id} className="rounded border p-3"><b className="text-xs capitalize">{artifact.kind}</b><code className="mt-1 block text-[9px] text-faint">{artifact.id}</code></div>)}</div></div>}
      </CardContent></Card>
    </div>}
  </>;
}

