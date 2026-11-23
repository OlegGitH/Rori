"use client";

import Link from "next/link";
import { ProjectAccessControl } from "./project-access-control";
import { ProjectNotifications } from "./project-notifications";
import { FormEvent, useCallback, useEffect, useMemo, useState } from "react";
import { Activity, Boxes, Clock3, Code2, ExternalLink, FolderKanban, Gauge, GitBranch, Globe2, ListTodo, Pencil, RadioTower, RefreshCw, Rocket, Search, Server, ShieldCheck, Target, TerminalSquare, X } from "lucide-react";
import type { LucideIcon } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Progress } from "@/components/ui/progress";
import { CreateWorkButton } from "@/features/work/create-work-dialog";
import { useControlPlane } from "@/hooks/use-control-plane";
import { projectService, type ProjectPortfolio } from "@/services/projects";
import type { BackendProject, BackendRun, DeploymentStatus, DevelopmentStatus, ProjectType } from "@/services/backend-types";
import type { Severity } from "@/types/control-plane";

const emptyPortfolio: ProjectPortfolio = { projects: [], objectives: [], runs: [] };
const activeRuns = new Set<BackendRun["status"]>(["queued", "running", "cancel_requested"]);
const field = "mt-1 h-10 w-full rounded-md border border-line-strong bg-surface px-3 text-sm outline-none focus:border-warn focus:ring-2 focus:ring-warn/30";
const developmentOptions: DevelopmentStatus[] = ["planning", "development", "testing", "review", "ready", "maintenance", "paused"];
const deploymentOptions: DeploymentStatus[] = ["not_deployed", "deploying", "online", "degraded", "failed", "offline"];
const projectTypeIcons: Record<ProjectType, LucideIcon> = { general: Boxes, software_delivery: Code2, research: Globe2, security_operations: ShieldCheck, operations: Server };
const words = (value: string) => value.replaceAll("_", " ");
const stableDate = (value: string) => value ? `${new Date(value).toISOString().slice(0, 16).replace("T", " ")} UTC` : "—";
const projectSeverity = (value: BackendProject["status"]): Severity => value === "active" ? "safe" : value === "completed" ? "info" : "inactive";
const deploymentSeverity = (value: DeploymentStatus): Severity => value === "online" ? "safe" : value === "deploying" || value === "degraded" ? "warning" : value === "failed" ? "critical" : "inactive";
const developmentSeverity = (value: DevelopmentStatus): Severity => value === "ready" || value === "maintenance" ? "safe" : value === "paused" ? "warning" : "info";
const runSeverity = (value: BackendRun["status"]): Severity => value === "completed" ? "safe" : value === "failed" || value === "canceled" ? "critical" : "warning";

export function ProjectPortfolioPage() {
  const { selectProject } = useControlPlane();
  const [portfolio, setPortfolio] = useState<ProjectPortfolio>(emptyPortfolio);
  const [selectedID, setSelectedID] = useState("");
  const [query, setQuery] = useState("");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [editing, setEditing] = useState<BackendProject | null>(null);
  const [panel, setPanel] = useState<"overview" | "resources" | "activity">("overview");
  const [lastSync, setLastSync] = useState("");

  const load = useCallback(async () => {
    try {
      const next = await projectService.list();
      setPortfolio(next);
      setLastSync(new Date().toISOString());
      setSelectedID((current) => {
        const requested = new URLSearchParams(window.location.search).get("project") ?? "";
        if (current && next.projects.some((project) => project.id === current)) return current;
        const matched = next.projects.find((project) => project.id === requested || project.ref === requested);
        return matched?.id ?? next.projects[0]?.id ?? "";
      });
      setError("");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Could not load project operations"); }
    finally { setLoading(false); }
  }, []);

  useEffect(() => {
    const frame = requestAnimationFrame(() => void load());
    const timer = window.setInterval(() => void load(), 15_000);
    return () => { cancelAnimationFrame(frame); window.clearInterval(timer); };
  }, [load]);

  const visible = useMemo(() => portfolio.projects.filter((project) => `${project.ref} ${project.title} ${project.description}`.toLowerCase().includes(query.trim().toLowerCase())), [portfolio.projects, query]);
  const selected = portfolio.projects.find((project) => project.id === selectedID) ?? visible[0] ?? null;
  const objectives = selected ? portfolio.objectives.filter((objective) => objective.project_id === selected.id) : [];
  const runs = selected ? portfolio.runs.filter((run) => run.project_id === selected.id).sort((a, b) => Date.parse(b.updated_at ?? b.created_at) - Date.parse(a.updated_at ?? a.created_at)) : [];
  const completedObjectives = objectives.filter((objective) => objective.status === "completed").length;
  const completion = objectives.length ? Math.round(completedObjectives / objectives.length * 100) : 0;

  function chooseProject(project: BackendProject) {
    setSelectedID(project.id); selectProject(project.id); setPanel("overview");
    const url = new URL(window.location.href); url.searchParams.set("project", project.id); window.history.replaceState(null, "", url);
  }

  async function saveProject(event: FormEvent) {
    event.preventDefault();
    if (!editing) return;
    setSaving(true); setError("");
    try {
      const updated = await projectService.update(editing.id, {
        development_status: editing.development_status, deployment_status: editing.deployment_status,
        version: editing.version.trim(), repository_url: editing.repository_url.trim(),
        application_url: editing.application_url.trim(), logs_url: editing.logs_url.trim(),
      });
      setPortfolio((current) => ({ ...current, projects: current.projects.map((project) => project.id === updated.id ? updated : project) }));
      setEditing(null);
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Could not save project operations"); }
    finally { setSaving(false); }
  }

  return <>
    <PageHeader eyebrow="Control / Projects" title="Project Portfolio" description="Switch projects from the left rail, then operate delivery, deployments, missions, and project resources from one durable workspace." status={loading ? "Loading" : `${portfolio.projects.length} persisted projects`} actions={<><Button variant="outline" onClick={() => { setLoading(true); void load(); }} disabled={loading}><RefreshCw size={13} className={loading ? "animate-spin" : ""} />Refresh</Button><Link href="/projects"><Button variant="outline">Manage records</Button></Link><CreateWorkButton kind="project" label="New project" onSaved={() => void load()} /></>} />
    {error && <div role="alert" className="mb-4 rounded-md border border-bad-line bg-bad-soft px-4 py-3 text-xs text-bad">{error}</div>}
    <div className="grid min-h-[680px] gap-4 xl:grid-cols-[300px_minmax(0,1fr)]">
      <aside className="overflow-hidden rounded-xl border border-line-strong bg-surface-2 text-ink shadow-sm xl:sticky xl:top-20 xl:h-[calc(100vh-8.5rem)]" aria-label="Project switcher">
        <div className="border-b border-line p-4"><div className="flex items-center gap-2"><Boxes size={16} className="text-accent-text" /><b className="text-xs uppercase tracking-[.16em]">Projects</b><span className="ml-auto rounded bg-ink/10 px-2 py-0.5 text-[10px]">{portfolio.projects.length}</span></div><label className="relative mt-3 block"><Search size={13} className="absolute left-3 top-2.5 text-ink/45" /><input aria-label="Search projects" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Find a project…" className="h-8 w-full rounded-md border border-line bg-ink/5 pl-8 pr-3 text-xs text-ink outline-none placeholder:text-white/35 focus:border-accent" /></label></div>
        <div className="max-h-[calc(100%-112px)] overflow-y-auto p-2">
          {visible.map((project) => <button key={project.id} onClick={() => chooseProject(project)} className={`group mb-1 w-full rounded-lg border p-3 text-left transition duration-200 ${selected?.id === project.id ? "border-accent/70 bg-accent/15 shadow-[inset_3px_0_0_var(--jv-accent)]" : "border-transparent hover:-translate-y-px hover:border-line hover:bg-ink/5"}`} aria-pressed={selected?.id === project.id}><div className="flex items-start gap-3"><ProjectTypeGlyph project={project} /><div className="min-w-0 flex-1"><b className="block truncate text-xs text-ink">{project.title}</b><span className="mt-0.5 block font-mono text-[9px] text-ink/45">{project.ref} · {project.version ? `v${project.version}` : "unversioned"}</span><div className="mt-2 flex items-center gap-1.5 text-[9px] uppercase tracking-wide text-ink/55"><span>{words(project.development_status)}</span><span>·</span><span>{words(project.deployment_status)}</span></div></div></div></button>)}
          {!loading && visible.length === 0 && <div className="px-4 py-12 text-center text-xs text-ink/45">No matching projects.</div>}
        </div>
      </aside>

      {selected ? <main className="min-w-0 space-y-4">
        <section className="overflow-hidden rounded-xl border border-line-strong bg-surface-2 shadow-sm">
          <div className="border-b border-line bg-surface-2 px-5 py-3"><div className="flex flex-wrap items-center gap-2"><span className="font-mono text-[10px] font-semibold text-muted">{selected.ref}</span><Badge severity={projectSeverity(selected.status)}>{selected.status}</Badge><span className="ml-auto flex items-center gap-1 text-[10px] text-muted"><Clock3 size={11} />Updated {stableDate(selected.updated_at)}</span></div></div>
          <div className="p-5 sm:p-7"><div className="flex flex-col gap-5 lg:flex-row lg:items-start"><div className="min-w-0 flex-1"><p className="text-[10px] font-bold uppercase tracking-[.18em] text-accent-fill">Project operations</p><h2 className="mt-2 text-3xl font-semibold tracking-tight text-hover">{selected.title}</h2><p className="mt-3 max-w-3xl text-sm leading-6 text-ink-2">{selected.description || "No project purpose has been recorded."}</p></div><div className="flex shrink-0 flex-wrap gap-2"><Button variant="outline" onClick={() => setEditing({ ...selected })}><Pencil size={13} />Edit operations</Button><CreateWorkButton projectID={selected.id} label="Add task" /></div></div>
            <div className="mt-6 grid gap-3 sm:grid-cols-2 xl:grid-cols-4"><StatusMetric icon={Code2} label="Development" value={words(selected.development_status)} severity={developmentSeverity(selected.development_status)} /><StatusMetric icon={Server} label="Deployment" value={words(selected.deployment_status)} severity={deploymentSeverity(selected.deployment_status)} /><StatusMetric icon={GitBranch} label="Version" value={selected.version ? `v${selected.version}` : "Not set"} severity={selected.version ? "info" : "inactive"} /><StatusMetric icon={Gauge} label="Objective progress" value={`${completion}%`} severity={completion === 100 ? "safe" : "info"} /></div>
            <div className="mt-5 flex flex-wrap items-center gap-x-4 gap-y-2 border-t border-line pt-4 text-[10px] text-muted"><span className="flex items-center gap-2 font-semibold text-ok"><span className="live-status-dot relative size-2 rounded-full bg-ok-fill text-ok" />Live record sync</span><span className="flex items-center gap-1.5"><RadioTower size={12} />Auto-refresh every 15 seconds</span><span className="ml-auto flex items-center gap-1.5"><Clock3 size={12} />{lastSync ? `Synced ${stableDate(lastSync)}` : "Connecting…"}</span></div>
          </div>
        </section>
        <ProjectAccessControl key={selected.id} projectID={selected.id} />
        <ProjectNotifications key={`notifications-${selected.id}`} projectID={selected.id} />
        <nav aria-label="Project sections" className="flex flex-wrap gap-1 rounded-xl border border-line-strong bg-surface p-1.5"><ProjectPanelButton active={panel === "overview"} onClick={() => setPanel("overview")} icon={Gauge} label="Overview" detail={`${completion}% complete`} /><ProjectPanelButton active={panel === "resources"} onClick={() => setPanel("resources")} icon={ExternalLink} label="Resources" detail={`${[selected.application_url, selected.repository_url, selected.logs_url].filter(Boolean).length}/3 configured`} /><ProjectPanelButton active={panel === "activity"} onClick={() => setPanel("activity")} icon={Activity} label="Activity" detail={`${runs.length} missions`} /></nav>

        {panel === "resources" && <section className="space-y-3" aria-label="Project resources"><div className="flex items-end justify-between gap-3"><div><h3 className="text-sm font-semibold text-ink">Project resources</h3><p className="mt-1 text-xs text-muted">Deployment, source, and operational observability links.</p></div><Button variant="outline" onClick={() => setEditing({ ...selected })}><Pencil size={12} />Configure</Button></div><div className="grid gap-3 md:grid-cols-3"><ProjectLink title="Website" description="Open the deployed product" url={selected.application_url} icon={Globe2} /><ProjectLink title="Repository" description="Inspect source and changes" url={selected.repository_url} icon={GitBranch} /><ProjectLink title="Logs" description="Inspect runtime activity" url={selected.logs_url} icon={TerminalSquare} /></div></section>}

        {panel === "overview" && <Card className="min-w-0"><CardHeader><div><CardTitle>Delivery overview</CardTitle><p className="mt-1 text-xs text-muted">Persisted objectives and mission execution for this project.</p></div><Badge severity="info">Recorded state</Badge></CardHeader><CardContent><div className="grid grid-cols-3 gap-2"><CompactMetric label="Objectives" value={objectives.length} icon={Target} /><CompactMetric label="Missions" value={runs.length} icon={Rocket} /><CompactMetric label="Active" value={runs.filter((run) => activeRuns.has(run.status)).length} icon={Activity} /></div><div className="mt-5 flex items-center justify-between"><div><b className="text-xs text-ink">Objective completion</b><p className="mt-1 text-[10px] text-muted">{completedObjectives} of {objectives.length} objectives completed</p></div><b className="text-2xl tabular-nums text-ink">{completion}%</b></div><Progress value={completion} tone={completion === 100 ? "green" : "amber"} className="mt-3 h-2" /><div className="mt-5 flex flex-wrap gap-2"><Link href={`/projects/${selected.id}`}><Button><ListTodo size={13} />Open status board</Button></Link><Link href="/dashboard" onClick={() => selectProject(selected.id)}><Button variant="outline">Scoped dashboard</Button></Link><Link href={`/projects?selected=${selected.id}`}><Button variant="ghost">Objectives & settings</Button></Link></div></CardContent></Card>}

        {panel === "activity" && <Card className="min-w-0"><CardHeader><div><CardTitle>Recent missions</CardTitle><p className="mt-1 text-xs text-muted">Latest agent work linked to this project.</p></div><Link href="/missions" onClick={() => selectProject(selected.id)} className="text-[10px] font-semibold text-warn hover:underline">View all</Link></CardHeader><div className="divide-y divide-line">{runs.length === 0 && <div className="px-5 py-12 text-center text-xs text-muted">No missions are linked to this project.</div>}{runs.slice(0, 8).map((run) => <Link href="/missions" key={run.id} onClick={() => selectProject(selected.id)} className="flex min-w-0 items-start gap-3 px-5 py-3 hover:bg-surface-2"><Activity size={13} className="mt-0.5 shrink-0 text-accent-fill" /><div className="min-w-0 flex-1"><p className="line-clamp-2 break-words text-xs font-medium leading-5 text-ink-2">{run.message}</p><span className="mt-1 block font-mono text-[9px] text-faint">{stableDate(run.updated_at ?? run.created_at)}</span></div><Badge severity={runSeverity(run.status)}>{run.status}</Badge></Link>)}</div></Card>}
      </main> : <div className="grid min-h-96 place-items-center rounded-xl border border-dashed border-line-strong bg-surface-2"><div className="text-center"><FolderKanban className="mx-auto text-faint" size={34} /><h2 className="mt-3 text-sm font-semibold">Create the first project</h2></div></div>}
    </div>

    {editing && <div className="fixed inset-0 z-[90] grid place-items-center overflow-y-auto bg-canvas/55 p-4"><Card className="my-6 w-full max-w-2xl"><CardHeader><div><CardTitle>Edit project operations</CardTitle><p className="mt-1 text-xs text-muted">These values are stored in PostgreSQL and shown to every authorized operator.</p></div><button aria-label="Close project editor" onClick={() => setEditing(null)}><X size={17} /></button></CardHeader><CardContent><form onSubmit={saveProject} className="space-y-4"><div className="grid gap-4 sm:grid-cols-2"><label className="text-xs font-semibold text-ink-2">Development status<select className={field} value={editing.development_status} onChange={(event) => setEditing({ ...editing, development_status: event.target.value as DevelopmentStatus })}>{developmentOptions.map((option) => <option value={option} key={option}>{words(option)}</option>)}</select></label><label className="text-xs font-semibold text-ink-2">Deployment status<select className={field} value={editing.deployment_status} onChange={(event) => setEditing({ ...editing, deployment_status: event.target.value as DeploymentStatus })}>{deploymentOptions.map((option) => <option value={option} key={option}>{words(option)}</option>)}</select></label></div><label className="block text-xs font-semibold text-ink-2">Version<input className={field} maxLength={128} value={editing.version} onChange={(event) => setEditing({ ...editing, version: event.target.value })} placeholder="1.0.0" /></label><URLField label="Website URL" value={editing.application_url} onChange={(value) => setEditing({ ...editing, application_url: value })} placeholder="https://app.example.com" /><URLField label="Repository URL" value={editing.repository_url} onChange={(value) => setEditing({ ...editing, repository_url: value })} placeholder="https://github.com/company/project" /><URLField label="Logs URL" value={editing.logs_url} onChange={(value) => setEditing({ ...editing, logs_url: value })} placeholder="https://logs.example.com/project" /><div className="flex justify-end gap-2 border-t pt-4"><Button type="button" variant="outline" onClick={() => setEditing(null)}>Cancel</Button><Button type="submit" disabled={saving}>{saving ? "Saving…" : "Save operations"}</Button></div></form></CardContent></Card></div>}
  </>;
}

function StatusMetric({ icon: Icon, label, value, severity }: { icon: LucideIcon; label: string; value: string; severity: Severity }) {
  return <div className="group rounded-lg border border-line bg-surface p-4 transition duration-200 hover:-translate-y-0.5 hover:border-accent hover:shadow-sm"><div className="flex items-center gap-2 text-muted"><span className="grid size-7 place-items-center rounded-md bg-surface-2 text-accent-fill-hover transition group-hover:bg-surface-3"><Icon size={13} /></span><span className="text-[9px] font-bold uppercase tracking-[.12em]">{label}</span></div><div className="mt-3 flex items-center justify-between gap-2"><b className="truncate text-sm capitalize text-ink">{value}</b><Badge severity={severity}>{severity === "safe" ? "healthy" : severity}</Badge></div></div>;
}
function CompactMetric({ icon: Icon, label, value }: { icon: LucideIcon; label: string; value: number }) { return <div className="rounded-lg border border-line bg-surface-2 p-3"><Icon size={13} className="text-faint" /><b className="mt-2 block text-lg tabular-nums text-ink">{value}</b><span className="text-[9px] font-bold uppercase tracking-wide text-faint">{label}</span></div>; }
function ProjectPanelButton({ active, onClick, icon: Icon, label, detail }: { active: boolean; onClick: () => void; icon: LucideIcon; label: string; detail: string }) { return <button type="button" aria-pressed={active} onClick={onClick} className={`flex min-w-40 flex-1 items-center gap-3 rounded-lg px-4 py-3 text-left transition ${active ? "bg-accent text-white shadow-sm" : "text-faint hover:bg-hover/[.05] hover:text-white"}`}><Icon size={15} /><span><b className="block text-xs">{label}</b><small className={`mt-0.5 block text-[9px] ${active ? "text-ink/70" : "text-ink-2"}`}>{detail}</small></span></button>; }
function ProjectLink({ title, description, url, icon: Icon }: { title: string; description: string; url: string; icon: LucideIcon }) {
  if (!url) return <div className="rounded-xl border border-dashed border-line-strong bg-surface-2 p-4 text-faint"><div className="flex items-center gap-3"><span className="grid size-9 place-items-center rounded-md bg-surface-3"><Icon size={16} /></span><div><b className="block text-xs text-muted">{title} not configured</b><span className="text-[10px]">Add a URL in Edit operations</span></div></div></div>;
  return <a href={url} target="_blank" rel="noreferrer" className="group rounded-xl border border-line-strong bg-surface-2 p-4 transition hover:-translate-y-0.5 hover:border-accent-fill hover:shadow-md"><div className="flex items-center gap-3"><span className="grid size-9 place-items-center rounded-md bg-surface-2 text-accent-fill-hover"><Icon size={16} /></span><div className="min-w-0 flex-1"><b className="block text-xs text-ink">{title}</b><span className="block truncate text-[10px] text-muted">{description}</span></div><ExternalLink size={14} className="text-faint group-hover:text-accent-fill" /></div></a>;
}
function URLField({ label, value, onChange, placeholder }: { label: string; value: string; onChange: (value: string) => void; placeholder: string }) { return <label className="block text-xs font-semibold text-ink-2">{label}<div className="relative"><ExternalLink size={13} className="absolute left-3 top-4 text-faint" /><input className={`${field} pl-9`} type="url" maxLength={2048} value={value} onChange={(event) => onChange(event.target.value)} placeholder={placeholder} /></div></label>; }
function ProjectTypeGlyph({ project }: { project: BackendProject }) { const Icon = projectTypeIcons[project.project_type]; const live = project.deployment_status === "online"; return <span className="relative grid size-9 shrink-0 place-items-center rounded-lg border border-line bg-ink/[.06] text-accent-text transition group-hover:bg-ink/[.1]"><Icon size={16} /><span className={`absolute -bottom-0.5 -right-0.5 size-2.5 rounded-full border-2 border-surface-2 ${live ? "live-status-dot bg-ok-fill text-ok" : project.deployment_status === "failed" ? "bg-bad-fill" : project.deployment_status === "degraded" || project.deployment_status === "deploying" ? "bg-warn-fill" : "bg-faint"}`} /></span>; }
