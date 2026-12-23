"use client";
import { CreateWorkButton } from "@/features/work/create-work-dialog";

import { FormEvent, useCallback, useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { Archive, CheckCircle2, CircleDot, ClipboardList, FolderKanban, Pencil, Plus, Rocket, Search, Target, X } from "lucide-react";
import type { LucideIcon } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Progress } from "@/components/ui/progress";
import { projectService, type ProjectPortfolio } from "@/services/projects";
import type { BackendObjective, BackendProject, ProjectType } from "@/services/backend-types";
import { useControlPlane } from "@/hooks/use-control-plane";

const emptyPortfolio: ProjectPortfolio = { projects: [], objectives: [], runs: [] };
const field = "h-10 w-full rounded-md border border-line-strong bg-surface px-3 text-sm outline-none focus:border-accent focus:ring-2 focus:ring-accent/30";
const statusSeverity = (status: string) => status === "active" ? "safe" : status === "completed" ? "info" : "inactive";
const timestamp = (value: string) => new Intl.DateTimeFormat(undefined, { dateStyle: "medium" }).format(new Date(value));
const projectTypeOptions: Array<{ value: ProjectType; label: string; description: string }> = [
  { value: "general", label: "General", description: "Balanced missions, evidence and decisions" },
  { value: "software_delivery", label: "Software delivery", description: "Engineering execution and release decisions" },
  { value: "research", label: "Research & analysis", description: "Evidence, verification and conclusions" },
  { value: "security_operations", label: "Security operations", description: "Risk, approvals and containment work" },
  { value: "operations", label: "Operations", description: "Devices, recovery and recurring operations" },
];
const projectTypeLabel = (value: ProjectType) => projectTypeOptions.find((option) => option.value === value)?.label ?? value;

export function ProjectsPage() {
  const { selectProject } = useControlPlane();
  const [portfolio, setPortfolio] = useState<ProjectPortfolio>(emptyPortfolio);
  const [selectedId, setSelectedId] = useState("");
  const [query, setQuery] = useState("");
  const [status, setStatus] = useState("all");
  const [projectType, setProjectType] = useState("all");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [createOpen, setCreateOpen] = useState(false);
  const [projectDraft, setProjectDraft] = useState<{ title: string; description: string; project_type: ProjectType }>({ title: "", description: "", project_type: "general" });
  const [editing, setEditing] = useState<BackendProject | null>(null);
  const [objectiveDraft, setObjectiveDraft] = useState({ title: "", description: "" });

  const listLifetime = useRef({ mounted: true, request: 0 });
  const load = useCallback(async (requestedProject?: string) => {
    const lifetime = listLifetime.current;
    if (!lifetime.mounted) return;
    const request = ++lifetime.request;
    setLoading(true);
    try {
      const data = await projectService.list();
      if (!lifetime.mounted || request !== lifetime.request) return;
      setPortfolio(data);
      if (requestedProject) setSelectedId(requestedProject);
      setError("");
    } catch (cause) {
      if (lifetime.mounted && request === lifetime.request) setError(cause instanceof Error ? cause.message : "Could not load projects");
    } finally {
      if (lifetime.mounted && request === lifetime.request) setLoading(false);
    }
  }, []);
  // A list observed before a successful mutation must not erase the saved
  // record when it eventually returns. A later explicit refresh remains valid.
  const invalidateOldLists = useCallback(() => {
    ++listLifetime.current.request;
    setLoading(false);
  }, []);

  useEffect(() => {
    const lifetime = listLifetime.current;
    lifetime.mounted = true;
    const requestedProject = new URLSearchParams(window.location.search).get("selected");
    const beforeInitialLoad = lifetime.request;
    const frame = requestAnimationFrame(() => {
      if (lifetime.request === beforeInitialLoad) void load(requestedProject ?? undefined);
    });
    return () => { cancelAnimationFrame(frame); lifetime.mounted = false; ++lifetime.request; };
  }, [load]);

  const visible = useMemo(() => portfolio.projects.filter((project) => {
    const matchesQuery = `${project.ref} ${project.title} ${project.description}`.toLowerCase().includes(query.toLowerCase());
    return matchesQuery && (status === "all" || project.status === status) && (projectType === "all" || project.project_type === projectType);
  }), [portfolio.projects, query, status, projectType]);
  const selected = portfolio.projects.find((project) => project.id === selectedId) ?? visible[0] ?? portfolio.projects[0];
  const objectives = selected ? portfolio.objectives.filter((objective) => objective.project_id === selected.id) : [];
  const runs = selected ? portfolio.runs.filter((run) => run.project_id === selected.id) : [];
  const completedObjectives = objectives.filter((objective) => objective.status === "completed").length;
  const completion = objectives.length ? Math.round((completedObjectives / objectives.length) * 100) : 0;
  const metrics: Array<[string, number, LucideIcon]> = [
    ["Active projects", portfolio.projects.filter((project) => project.status === "active").length, FolderKanban],
    ["Open objectives", portfolio.objectives.filter((objective) => objective.status === "active").length, Target],
    ["Attributed missions", portfolio.runs.filter((run) => run.project_id).length, Rocket],
    ["Completed outcomes", portfolio.objectives.filter((objective) => objective.status === "completed").length, CheckCircle2],
  ];

  async function createProject(event: FormEvent) {
    event.preventDefault(); setSaving(true); setError("");
    try {
      const project = await projectService.create(projectDraft);
      invalidateOldLists();
      setPortfolio((current) => ({ ...current, projects: [project, ...current.projects] }));
      setSelectedId(project.id); setProjectDraft({ title: "", description: "", project_type: "general" }); setCreateOpen(false);
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Could not create project"); }
    finally { setSaving(false); }
  }

  async function saveProject(event: FormEvent) {
    event.preventDefault();
    if (!editing) return;
    setSaving(true); setError("");
    try {
      const updated = await projectService.update(editing.id, { title: editing.title, description: editing.description, status: editing.status, project_type: editing.project_type });
      invalidateOldLists();
      setPortfolio((current) => ({ ...current, projects: current.projects.map((project) => project.id === updated.id ? updated : project) }));
      setEditing(null);
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Could not update project"); }
    finally { setSaving(false); }
  }

  async function updateProjectStatus(project: BackendProject, next: BackendProject["status"]) {
    setSaving(true); setError("");
    try {
      const updated = await projectService.update(project.id, { status: next });
      invalidateOldLists();
      setPortfolio((current) => ({ ...current, projects: current.projects.map((item) => item.id === updated.id ? updated : item) }));
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Could not update project"); }
    finally { setSaving(false); }
  }

  async function createObjective(event: FormEvent) {
    event.preventDefault();
    if (!selected) return;
    setSaving(true); setError("");
    try {
      const objective = await projectService.createObjective({ project_id: selected.id, ...objectiveDraft });
      invalidateOldLists();
      setPortfolio((current) => ({ ...current, objectives: [objective, ...current.objectives] }));
      setObjectiveDraft({ title: "", description: "" });
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Could not create objective"); }
    finally { setSaving(false); }
  }

  async function updateObjective(objective: BackendObjective, next: BackendObjective["status"]) {
    setSaving(true); setError("");
    try {
      const updated = await projectService.updateObjective(objective.id, { status: next });
      invalidateOldLists();
      setPortfolio((current) => ({ ...current, objectives: current.objectives.map((item) => item.id === updated.id ? updated : item) }));
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Could not update objective"); }
    finally { setSaving(false); }
  }

  return <>
    <PageHeader title="Projects" description="Group durable missions, objectives, decisions, and evidence around the outcomes you own." status={loading ? "Loading" : `${portfolio.projects.length} tracked`} actions={<><Button variant="outline" onClick={() => { setLoading(true); void load(); }}>Refresh</Button><CreateWorkButton kind="project" label="New project" onSaved={(record) => { setSelectedId(record.project_id ?? ""); void load(); }} /><Button variant="ghost" onClick={() => setCreateOpen(true)}>Quick project</Button></>} />
    {error && <div role="alert" className="mb-4 rounded-md border border-bad-line bg-bad-soft px-4 py-3 text-xs text-bad">{error}</div>}
    {selected && <div className="mb-4 flex items-center gap-3 rounded-lg border border-accent-line bg-accent-soft px-4 py-3"><ClipboardList size={17} className="text-accent-text" /><div className="min-w-0 flex-1"><b className="block truncate text-xs text-info">{selected.title} status board</b><span className="text-[10px] text-accent-text">Open linked objectives, work, missions, agents, decisions, and computer jobs.</span></div><Link href={`/projects/${selected.id}`}><Button>Open board</Button></Link></div>}
    {createOpen && <Card className="mb-4 border-accent-line"><CardHeader><div><CardTitle>Create project workspace</CardTitle><p className="mt-1 text-xs text-muted">The project type selects the command-center template. Authority and permissions remain controlled by policy.</p></div><button aria-label="Close new project" onClick={() => setCreateOpen(false)}><X size={16} /></button></CardHeader><CardContent><form onSubmit={createProject} className="grid gap-3 lg:grid-cols-[.7fr_.8fr_1.3fr_auto] lg:items-end"><label className="text-xs font-semibold">Name<input required maxLength={512} className={`${field} mt-1`} value={projectDraft.title} onChange={(event) => setProjectDraft({ ...projectDraft, title: event.target.value })} placeholder="Website relaunch" /></label><label className="text-xs font-semibold">Dashboard type<select className={`${field} mt-1`} value={projectDraft.project_type} onChange={(event) => setProjectDraft({ ...projectDraft, project_type: event.target.value as ProjectType })}>{projectTypeOptions.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}</select></label><label className="text-xs font-semibold">Purpose<input className={`${field} mt-1`} value={projectDraft.description} onChange={(event) => setProjectDraft({ ...projectDraft, description: event.target.value })} placeholder="Ship the new site by June" /></label><Button type="submit" disabled={saving || !projectDraft.title.trim()}>Create project</Button></form></CardContent></Card>}
    <div className="mb-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">{metrics.map(([label, value, Icon]) => <Card key={label}><CardContent className="flex items-center gap-3 p-4"><span className="grid size-9 place-items-center rounded-md bg-accent-soft text-accent-text"><Icon size={17} /></span><div><b className="block text-xl">{value}</b><span className="text-[10px] uppercase text-muted">{label}</span></div></CardContent></Card>)}</div>
    <div className="grid grid-cols-1 gap-4 xl:grid-cols-[minmax(0,.85fr)_minmax(0,1.15fr)]">
      <Card className="min-w-0"><CardHeader><CardTitle>Project portfolio</CardTitle><Badge severity="info">PostgreSQL</Badge></CardHeader><div className="grid grid-cols-2 gap-2 border-b p-3"><div className="relative col-span-2 min-w-0"><Search size={13} className="absolute left-3 top-2.5 text-faint" /><input className="h-8 w-full rounded border pl-8 text-xs outline-none" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search projects…" /></div><select aria-label="Filter by project type" className="h-8 min-w-0 w-full rounded border bg-surface px-2 text-xs" value={projectType} onChange={(event) => setProjectType(event.target.value)}><option value="all">All types</option>{projectTypeOptions.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}</select><select aria-label="Filter by project status" className="h-8 min-w-0 w-full rounded border bg-surface px-2 text-xs" value={status} onChange={(event) => setStatus(event.target.value)}><option value="all">All states</option><option value="active">Active</option><option value="completed">Completed</option><option value="archived">Archived</option></select></div><div className="divide-y">{!loading && visible.length === 0 && <div className="p-10 text-center text-xs text-muted"><FolderKanban className="mx-auto mb-2 text-faint" />{portfolio.projects.length ? "No projects match this view." : error ? "Projects could not be loaded." : "No projects yet."}</div>}{visible.map((project) => { const projectObjectives = portfolio.objectives.filter((objective) => objective.project_id === project.id); const done = projectObjectives.filter((objective) => objective.status === "completed").length; const percent = projectObjectives.length ? Math.round((done / projectObjectives.length) * 100) : 0; return <button key={project.id} aria-label={`Select project ${project.title}`} onClick={() => setSelectedId(project.id)} className={`w-full p-4 text-left ${selected?.id === project.id ? "bg-accent-soft" : "hover:bg-surface-2"}`}><div className="flex items-start gap-3"><span className="grid size-8 shrink-0 place-items-center rounded bg-surface-3 text-ink-2"><FolderKanban size={15} /></span><div className="min-w-0 flex-1"><div className="flex items-center gap-2"><b className="truncate text-xs">{project.title}</b><Badge className="ml-auto" severity={statusSeverity(project.status)}>{project.status}</Badge></div><small className="font-mono text-[9px] text-faint">{project.ref} · {projectTypeLabel(project.project_type)}</small><Progress value={percent} className="mt-2" /><div className="mt-1 flex justify-between text-[9px] text-muted"><span>{projectObjectives.length} objectives</span><span>{portfolio.runs.filter((run) => run.project_id === project.id).length} missions · {percent}%</span></div></div></div></button>; })}</div></Card>
      {selected ? <div className="min-w-0 space-y-4"><Card><CardHeader><div className="min-w-0"><div className="flex flex-wrap items-center gap-2"><CardTitle className="[overflow-wrap:anywhere]">{selected.title}</CardTitle><Badge severity="info">{projectTypeLabel(selected.project_type)}</Badge><Badge severity={statusSeverity(selected.status)}>{selected.status}</Badge></div><p className="mt-1 font-mono text-[9px] text-faint">{selected.ref} · updated {timestamp(selected.updated_at)}</p></div><Button variant="outline" onClick={() => setEditing({ ...selected })}><Pencil size={12} />Edit</Button></CardHeader><CardContent><p className="whitespace-pre-wrap text-xs leading-5 text-ink-2 [overflow-wrap:anywhere]">{selected.description || "No project purpose recorded yet."}</p><p className="mt-2 text-[10px] text-muted">{projectTypeOptions.find((option) => option.value === selected.project_type)?.description}</p><div className="mt-4 grid grid-cols-3 gap-3"><div className="rounded border bg-surface-2 p-3"><b className="block">{objectives.length}</b><small className="text-[9px] uppercase text-faint">Objectives</small></div><div className="rounded border bg-surface-2 p-3"><b className="block">{runs.length}</b><small className="text-[9px] uppercase text-faint">Missions</small></div><div className="rounded border bg-surface-2 p-3"><b className="block">{completion}%</b><small className="text-[9px] uppercase text-faint">Outcome progress</small></div></div><div className="mt-4 flex flex-wrap gap-2"><Link href="/dashboard" onClick={() => selectProject(selected.id)}><Button><Rocket size={12} />Open project dashboard</Button></Link>{selected.status === "active" && <Button variant="outline" disabled={saving} onClick={() => void updateProjectStatus(selected, "completed")}><CheckCircle2 size={12} />Complete</Button>} {selected.status !== "archived" && <Button variant="ghost" disabled={saving} onClick={() => void updateProjectStatus(selected, "archived")}><Archive size={12} />Archive</Button>}<CreateWorkButton projectID={selected.id} label="Create project task" /></div></CardContent></Card>
        <Card><CardHeader><div><CardTitle>Objectives</CardTitle><p className="mt-1 text-xs text-muted">Concrete outcomes used to organize project work.</p></div><Target size={17} className="text-accent-text" /></CardHeader><CardContent><form onSubmit={createObjective} className="mb-4 grid gap-2 md:grid-cols-[.8fr_1.2fr_auto]"><input aria-label="Objective title" required className={field} value={objectiveDraft.title} onChange={(event) => setObjectiveDraft({ ...objectiveDraft, title: event.target.value })} placeholder="Objective title" /><input aria-label="Definition of done" className={field} value={objectiveDraft.description} onChange={(event) => setObjectiveDraft({ ...objectiveDraft, description: event.target.value })} placeholder="Definition of done" /><Button type="submit" disabled={saving || !objectiveDraft.title.trim()}><Plus size={12} />Add</Button></form><div className="space-y-2">{objectives.length === 0 && <div className="rounded border border-dashed p-6 text-center text-xs text-muted">Add the first measurable objective.</div>}{objectives.map((objective) => <div key={objective.id} className="flex items-start gap-3 rounded border p-3"><CircleDot size={15} className={objective.status === "completed" ? "text-ok" : "text-accent-text"} /><div className="min-w-0 flex-1"><div className="flex flex-wrap gap-2"><b className="text-xs [overflow-wrap:anywhere]">{objective.title}</b><Badge className="ml-auto" severity={statusSeverity(objective.status)}>{objective.status}</Badge></div><p className="mt-1 text-[10px] text-muted [overflow-wrap:anywhere]">{objective.description || objective.ref}</p></div>{objective.status === "active" && <Button variant="ghost" disabled={saving} onClick={() => void updateObjective(objective, "completed")}><CheckCircle2 size={12} />Done</Button>}</div>)}</div></CardContent></Card>
        <Card><CardHeader><CardTitle>Recent missions</CardTitle><ClipboardList size={17} className="text-faint" /></CardHeader><div className="divide-y">{runs.length === 0 && <div className="p-6 text-center text-xs text-muted">No missions are attributed to this project.</div>}{runs.slice(0, 5).map((run) => <Link href="/missions" key={run.id} className="flex items-center gap-3 p-3 hover:bg-surface-2"><Rocket size={13} className="text-accent-text" /><span className="min-w-0 flex-1 truncate text-xs">{run.message}</span><Badge severity={run.status === "completed" ? "safe" : run.status === "failed" ? "critical" : "warning"}>{run.status}</Badge></Link>)}</div></Card>
      </div> : <Card><CardContent className="py-16 text-center">{loading || error ? <p className="text-xs text-muted">{loading ? "Loading projects…" : "Use Refresh to try again."}</p> : <><FolderKanban className="mx-auto mb-3 text-faint" /><b className="text-sm text-ink">Create your first project</b><p className="mx-auto mt-2 max-w-md text-xs leading-5 text-muted">A project keeps related missions, objectives, decisions and costs together. It is optional: a mission can also run without one.</p><div className="mt-4 flex flex-wrap justify-center gap-2"><Button onClick={() => setCreateOpen(true)}><Plus size={14} />Create a project</Button><Link href="/missions?launch=1"><Button variant="outline"><Rocket size={14} />Launch a mission without one</Button></Link></div></>}</CardContent></Card>}
    </div>
    {editing && <div className="fixed inset-0 z-[80] grid place-items-center bg-canvas/40 p-4"><Card className="w-full max-w-lg"><CardHeader><CardTitle>Edit project</CardTitle><button aria-label="Close edit project" onClick={() => setEditing(null)}><X size={16} /></button></CardHeader><CardContent><form onSubmit={saveProject} className="space-y-4"><label className="block text-xs font-semibold">Name<input required className={`${field} mt-1`} value={editing.title} onChange={(event) => setEditing({ ...editing, title: event.target.value })} /></label><label className="block text-xs font-semibold">Dashboard type<select className={`${field} mt-1`} value={editing.project_type} onChange={(event) => setEditing({ ...editing, project_type: event.target.value as ProjectType })}>{projectTypeOptions.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}</select></label><label className="block text-xs font-semibold">Purpose<textarea className="mt-1 min-h-24 w-full rounded-md border border-line-strong p-3 text-sm outline-none" value={editing.description} onChange={(event) => setEditing({ ...editing, description: event.target.value })} /></label><label className="block text-xs font-semibold">Status<select className={`${field} mt-1`} value={editing.status} onChange={(event) => setEditing({ ...editing, status: event.target.value as BackendProject["status"] })}><option value="active">Active</option><option value="completed">Completed</option><option value="archived">Archived</option></select></label><div className="flex justify-end gap-2"><Button type="button" variant="outline" onClick={() => setEditing(null)}>Cancel</Button><Button type="submit" disabled={saving}>Save changes</Button></div></form></CardContent></Card></div>}
  </>;
}
