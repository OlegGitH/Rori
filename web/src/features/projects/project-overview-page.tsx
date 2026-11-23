"use client";

import Image from "next/image";
import Link from "next/link";
import { ProjectAccessControl } from "./project-access-control";
import { useRef, useState } from "react";
import { ArrowUpRight, CheckCheck, Code2, ExternalLink, FolderKanban, Globe2, Info, Layers, RefreshCw, Search, Target } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Progress } from "@/components/ui/progress";
import { useResource } from "@/features/platform/shared";
import { CreateWorkButton } from "@/features/work/create-work-dialog";
import { projectService } from "@/services/projects";
import type { BackendObjective, BackendProject } from "@/services/backend-types";
import { objectiveProgress, projectIllustration, projectWebsiteLabel, safeProjectURL } from "./project-overview-model";

export function ProjectOverviewPage() {
  const portfolio = useResource(projectService.list, 15_000);
  const [query, setQuery] = useState("");
  const [status, setStatus] = useState("all");
  const [refreshing, setRefreshing] = useState(false);
  const projects = portfolio.data?.projects ?? [];
  const visible = projects.filter((project) => (status === "all" || project.status === status)
    && `${project.title} ${project.ref} ${project.description}`.toLowerCase().includes(query.trim().toLowerCase()));
  async function refresh() { setRefreshing(true); try { await portfolio.reload(); } finally { setRefreshing(false); } }

  return <div className="mx-auto max-w-[1500px]">
    <PageHeader title="Project Overview" description="Your projects, at a glance. Explore a card to see its purpose, website and delivery state." actions={<div className="flex flex-wrap gap-2"><CreateWorkButton kind="project" label="New project" onSaved={() => void refresh()} /><Link href="/portfolio"><Button variant="outline"><FolderKanban size={14} />Manage portfolio</Button></Link><Button variant="outline" disabled={refreshing} onClick={() => void refresh()}><RefreshCw size={14} className={refreshing ? "animate-spin" : ""} />Refresh projects</Button></div>} />
    <div className="mb-6 grid grid-cols-2 gap-3 lg:grid-cols-4">{[
      { label: "Projects", value: projects.length, icon: Layers },
      { label: "Website links", value: projects.filter((project) => safeProjectURL(project.application_url)).length, icon: Globe2 },
      { label: "In review", value: projects.filter((project) => project.development_status === "review").length, icon: CheckCheck },
      { label: "Completed projects", value: projects.filter((project) => project.status === "completed").length, icon: Target },
    ].map(({ label, value, icon: Icon }) => <div className="flex items-center gap-3 rounded-xl border border-line bg-surface px-4 py-4" key={label}><span className="grid size-10 shrink-0 place-items-center rounded-lg bg-accent-soft text-accent-text"><Icon size={18} /></span><div><span className="block text-xs text-muted">{label}</span><b className="text-2xl font-semibold tabular-nums text-ink">{portfolio.data ? value : "—"}</b></div></div>)}</div>
    <div className="mb-5 flex flex-col gap-3 sm:flex-row sm:items-center"><label className="flex h-11 flex-1 items-center gap-2 rounded-lg border border-line bg-surface px-3"><Search size={16} className="text-muted" /><input className="w-full bg-transparent text-sm text-ink outline-none" aria-label="Search project overview" placeholder="Search projects, descriptions or references…" value={query} onChange={(event) => setQuery(event.target.value)} /></label><select aria-label="Project status filter" className="h-11 rounded-lg border border-line bg-surface px-3 text-sm text-ink" value={status} onChange={(event) => setStatus(event.target.value)}><option value="all">All projects</option><option value="active">Active</option><option value="completed">Completed</option><option value="archived">Archived</option></select></div>
    <p className="mb-5 flex items-start gap-2 text-xs leading-5 text-muted"><Info size={15} className="mt-0.5 shrink-0" /><span>Hover, focus or tap “Project details” to explore; press Escape to close. Website status is the saved deployment record, not an uptime check. Objective progress excludes archived objectives. Records refresh every 15 seconds; images are project illustrations.</span></p>
    {portfolio.error && <p role="alert" className="mb-5 rounded-lg border border-warn-line bg-warn-soft p-4 text-sm text-warn">{portfolio.error}{portfolio.data ? " Showing the last loaded records; refresh to check for updates." : " Projects could not be loaded. Try Refresh projects."}</p>}
    {!portfolio.data && !portfolio.error ? <div role="status" className="grid min-h-64 place-items-center rounded-xl border border-line bg-surface text-sm text-muted">Loading your project overview…</div> : <div className="grid items-start gap-5 md:grid-cols-2 xl:grid-cols-3">{visible.map((project) => <ProjectImageCard key={project.id} project={project} objectives={portfolio.data?.objectives ?? []} />)}</div>}
    {portfolio.data && !visible.length && <div className="rounded-xl border border-dashed border-line-strong bg-surface p-12 text-center"><FolderKanban size={28} className="mx-auto mb-3 text-muted" /><h2 className="text-lg font-semibold text-ink">{projects.length ? "No matching projects" : "No projects saved yet"}</h2><p className="mt-2 text-sm text-muted">{projects.length ? "Try another search or status filter." : "Create your first project in Manage Projects."}</p><Link href="/projects" className="mt-4 inline-block text-sm font-semibold text-accent-text underline">Manage projects</Link></div>}
  </div>;
}

function ProjectImageCard({ project, objectives }: { project: BackendProject; objectives: BackendObjective[] }) {
  const detailsButton = useRef<HTMLButtonElement>(null);
  const [pinned, setPinned] = useState(false);
  const [hovered, setHovered] = useState(false);
  const [focused, setFocused] = useState(false);
  const show = pinned || hovered || focused;
  const progress = objectiveProgress(project.id, objectives);
  const website = safeProjectURL(project.application_url);
  const detailsID = `project-details-${project.id}`;
  const websiteTone = project.deployment_status === "failed" ? "critical" : project.deployment_status === "online" && website ? "safe" : project.deployment_status === "degraded" || project.deployment_status === "deploying" ? "warning" : "inactive";
  return <article aria-label={`${project.title} project card`} className="group overflow-hidden rounded-2xl border border-line bg-surface transition hover:border-line-strong hover:shadow-md focus-within:ring-2 focus-within:ring-accent/40"
    onPointerEnter={(event) => { if (event.pointerType === "mouse") setHovered(true); }} onPointerLeave={() => setHovered(false)}
    onFocusCapture={(event) => { if (event.target.matches(":focus-visible")) setFocused(true); }} onBlurCapture={(event) => { if (!event.currentTarget.contains(event.relatedTarget)) setFocused(false); }}
    onKeyDown={(event) => { if (event.key === "Escape") { event.preventDefault(); detailsButton.current?.focus(); setPinned(false); setHovered(false); setFocused(false); } }}>
    <div className="relative aspect-[16/9] min-h-60 w-full overflow-hidden bg-surface-2">
      <Image src={`/projects/${projectIllustration(project)}.svg`} alt="" fill sizes="(max-width: 768px) 100vw, (max-width: 1280px) 50vw, 33vw" className="object-cover transition duration-500 motion-reduce:transition-none group-hover:scale-[1.025]" />
      <div className="absolute left-4 top-4 z-10"><Badge severity={project.status === "active" ? "info" : project.status === "completed" ? "safe" : "inactive"}>{project.status}</Badge></div>
      <button ref={detailsButton} type="button" aria-label={`Project details for ${project.title}`} aria-expanded={show} aria-controls={detailsID} onClick={() => setPinned(!pinned)} className="absolute right-4 top-4 z-10 inline-flex min-h-10 items-center gap-1.5 rounded-lg border border-line bg-surface px-3 text-xs font-semibold text-ink shadow-sm focus-visible:outline-2 focus-visible:outline-accent"><Info size={14} />Project details</button>
      <div id={detailsID} hidden={!show} className="absolute inset-0 flex flex-col justify-end bg-surface/95 px-5 pb-5 pt-16">
        <p className="line-clamp-3 text-sm leading-6 text-ink-2">{project.description || "No description has been saved for this project yet."}</p>
        <div className="mt-3 flex flex-wrap gap-2">{website ? <a href={website} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-10 items-center gap-1.5 rounded-lg bg-accent-fill px-3 text-xs font-semibold text-white">Open website<ExternalLink size={13} /></a> : <span className="flex min-h-10 items-center text-xs text-muted">Website link not configured</span>}<Link href={`/projects/${project.id}`} className="inline-flex min-h-10 items-center gap-1.5 rounded-lg border border-line-strong bg-surface px-3 text-xs font-semibold text-ink">Project board<ArrowUpRight size={13} /></Link></div>
      </div>
    </div>
    <div className="p-5"><div className="mb-2 flex items-center justify-between gap-2 text-[10px] font-semibold uppercase tracking-wider text-muted"><span>{project.ref} · {project.project_type.replaceAll("_", " ")}</span><span>{project.version ? `v${project.version}` : "Version not set"}</span></div><Link href={`/projects/${project.id}`} className="text-lg font-semibold tracking-tight text-ink hover:text-accent-text"><h2>{project.title}</h2></Link>
      <dl className="mt-4 grid gap-3 text-xs"><div className="flex flex-wrap items-center justify-between gap-2"><dt className="flex items-center gap-1.5 text-muted"><Globe2 size={13} />Website</dt><dd><Badge severity={websiteTone}>{projectWebsiteLabel(project)}</Badge></dd></div><div className="flex items-center justify-between gap-2"><dt className="flex items-center gap-1.5 text-muted"><Code2 size={13} />Development</dt><dd className="font-semibold capitalize text-ink-2">{project.development_status.replaceAll("_", " ")}</dd></div></dl>
      <div className="mt-4 border-t border-line pt-4"><div className="flex items-center justify-between text-xs"><span className="text-muted">Objective progress</span><b className="tabular-nums text-ink">{progress.percent === null ? "Not tracked" : `${progress.percent}%`}</b></div>{progress.percent !== null && <Progress value={progress.percent} tone={progress.percent === 100 ? "green" : "amber"} className="mt-2 h-1.5" />}<p className="mt-2 text-[11px] text-muted">{progress.total ? `${progress.completed} of ${progress.total} objectives completed` : "No active or completed objectives saved"}</p></div>
    </div>
    <div className="px-5 pb-5"><ProjectAccessControl key={project.id} projectID={project.id} compact /></div>
  </article>;
}
