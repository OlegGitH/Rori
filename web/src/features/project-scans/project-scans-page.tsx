"use client";

import Link from "next/link";
import { useCallback, useState } from "react";
import { Bot, CalendarClock, CircleDollarSign, Pause, Pencil, Play, Plus, ScanSearch, ShieldCheck, Trash2 } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Empty, field, Loading, loadSignedInRole, Notice, RefreshButton, useAction, useResource, when } from "@/features/platform/shared";
import { projectScans } from "@/services/project-scans";
import { projectService } from "@/services/projects";
import type { ProjectScanAgent, ProjectScanConfig } from "@/types/project-scans";
import { editableScanConfig, newScanConfig, scanKinds } from "./scan-config";
import { ScanForm } from "./scan-form";
import { ScanReports } from "./scan-reports";

const loadRole = () => loadSignedInRole("Sign in to manage project scan agents.");

function ScanAgentCard({ agent, reports, projects, busy, canEdit, canScan, onEdit, onToggle, onScan, onRemove }: {
  agent: ProjectScanAgent; reports: number; projects: Map<string, string>; busy: boolean; canEdit: boolean; canScan: boolean;
  onEdit: () => void; onToggle: () => void; onScan: () => void; onRemove: () => void;
}) {
  const [confirmRemove, setConfirmRemove] = useState(false);
  const Icon = agent.kind === "spend" ? CircleDollarSign : agent.kind === "security" ? ShieldCheck : Bot;
  const scanning = agent.status === "running" || agent.status === "recovering";
  return <Card><CardHeader><div className="flex items-center gap-3"><span className="rounded-lg bg-accent-soft p-2.5 text-accent-text"><Icon size={19} /></span><div><CardTitle>{agent.name}</CardTitle><p className="mt-1 text-xs text-muted">{scanKinds.find((kind) => kind.kind === agent.kind)?.title}</p></div></div><Badge severity={scanning || agent.status === "queued" ? "info" : agent.enabled ? "safe" : "inactive"}>{agent.status === "recovering" ? "Waiting to resume" : agent.status === "running" ? "Scanning" : agent.status === "queued" ? "Queued" : agent.enabled ? "Scheduled" : "Paused"}</Badge></CardHeader>
    <CardContent><div className="mb-4 flex flex-wrap gap-1.5">{agent.project_ids.map((id) => <Link className="rounded border border-line bg-surface-2 px-2 py-1 text-xs text-ink-2 hover:text-accent-text" href={`/projects/${id}`} key={id}>{projects.get(id) ?? id}</Link>)}</div>
      <div className="grid grid-cols-2 gap-3 text-xs"><div><span className="text-muted">Frequency</span><p className="mt-1 font-medium text-ink">Every {agent.interval_minutes} minutes</p></div><div><span className="text-muted">Last completed scan</span><p className="mt-1 font-medium text-ink">{when(agent.last_scanned_at)}</p></div><div><span className="text-muted">Next scheduled scan</span><p className="mt-1 font-medium text-ink">{agent.enabled ? when(agent.next_scan_at) : "Schedule paused"}</p></div><div><span className="text-muted">Recent reports</span><p className="mt-1 font-medium text-ink">{reports}</p></div></div>
      {agent.last_error && <p className="mt-3 text-xs text-bad">{agent.last_error}</p>}
      <div className="mt-4 flex flex-wrap gap-2"><Button disabled={!canScan || busy || scanning || !!agent.requested_at} onClick={onScan}><ScanSearch size={13} />Scan now</Button><Button variant="outline" disabled={!canEdit || busy} onClick={onEdit}><Pencil size={13} />Configure</Button><Button variant="ghost" disabled={!canEdit || busy} onClick={onToggle}>{agent.enabled ? <Pause size={13} /> : <Play size={13} />}{agent.enabled ? "Pause" : "Enable"}</Button><Button variant="ghost" disabled={!canEdit || busy} aria-label={`Remove ${agent.name}`} onClick={() => setConfirmRemove(true)}><Trash2 size={13} /></Button></div>
      {confirmRemove && <div className="mt-3 rounded-md border border-warn-line bg-warn-soft p-3 text-xs text-ink"><p>Remove this scan agent? Its saved reports will remain available.</p><div className="mt-2 flex gap-2"><Button variant="danger" disabled={busy} onClick={onRemove}>Remove agent</Button><Button variant="outline" onClick={() => setConfirmRemove(false)}>Keep agent</Button></div></div>}
    </CardContent>
  </Card>;
}

export function ProjectScansPage() {
  const portfolio = useResource(projectService.list, 30_000);
  const agents = useResource(projectScans.agents, 5000);
  const role = useResource(loadRole, 0);
  const [filter, setFilter] = useState("");
  const loadReports = useCallback(() => projectScans.reports(filter || undefined), [filter]);
  const reports = useResource(loadReports, 5000);
  const reloadAgents = agents.reload;
  const reloadReports = reports.reload;
  const reload = useCallback(async () => { await Promise.all([reloadAgents(), reloadReports()]); }, [reloadAgents, reloadReports]);
  const action = useAction(reload);
  const [editor, setEditor] = useState<{ id?: string; config: ProjectScanConfig } | null>(null);
  const canEdit = role.data === "admin";
  const canScan = canEdit || role.data === "operator";
  const projects = portfolio.data?.projects ?? [];
  const names = new Map<string, string>();
  for (const report of reports.data ?? []) for (const project of report.projects) if (!names.has(project.project_id)) names.set(project.project_id, project.title);
  for (const project of projects) names.set(project.id, project.title);
  const save = (config: ProjectScanConfig) => void action.run("save", async () => { await projectScans.save(config, editor?.id); setEditor(null); }, "Scan agent saved.");
  return <>
    <PageHeader eyebrow="Projects & work" title="Project scan agents" description="Small background watchers inspect saved task health, spending, and project security findings. Configure exactly which projects each watcher checks." actions={<RefreshButton onClick={() => void reload()} />} />
    <Notice error={action.error || agents.error || reports.error || role.error || portfolio.error} notice={action.notice} />
    <div className="mb-6 flex flex-wrap items-center gap-3 rounded-lg border border-line bg-surface-2 p-4 text-xs text-muted"><ShieldCheck size={16} className="text-ok" /><span>Read-only checks · no model calls · 0 scan tokens · $0 model cost</span><CalendarClock size={16} className="ml-auto text-accent-text" /><span>Schedules and reports survive restart</span><Link className="font-semibold text-accent-text hover:underline" href="/docs/project-scans">How scans work</Link></div>
    {editor && <ScanForm key={editor.id ?? "new"} initial={editor.config} projects={projects} busy={!!action.busy} onSave={save} onCancel={() => setEditor(null)} />}
    <div className="mb-6 grid gap-3 lg:grid-cols-3">{scanKinds.map((kind) => <Card key={kind.kind}><CardContent><div className="flex items-center justify-between"><h2 className="text-sm font-semibold text-ink">{kind.title}</h2><Button variant="ghost" disabled={!canEdit || !!action.busy || !portfolio.data} onClick={() => setEditor({ config: newScanConfig(kind.kind) })}><Plus size={13} />Add agent</Button></div><p className="mt-2 text-xs leading-5 text-muted">{kind.description}</p></CardContent></Card>)}</div>
    {!agents.data ? <Loading label="Loading scan agents" /> : agents.data.length === 0 ? <Empty title="No project watchers configured">Add an agent above, select its projects, and enable its schedule or run a manual scan.</Empty> : <div className="mb-6 grid gap-4 xl:grid-cols-2">{agents.data.map((agent) => <ScanAgentCard key={agent.id} agent={agent} projects={names} reports={reports.data?.filter((report) => report.agent_id === agent.id).length ?? 0} busy={!!action.busy} canEdit={canEdit} canScan={canScan}
      onEdit={() => setEditor({ id: agent.id, config: editableScanConfig(agent) })}
      onToggle={() => void action.run(agent.id, () => projectScans.save({ ...editableScanConfig(agent), enabled: !agent.enabled }, agent.id), agent.enabled ? "Schedule paused." : "Schedule enabled.")}
      onScan={() => void action.run(agent.id, () => projectScans.scan(agent.id), "Scan queued. Results appear here after the background worker checks the projects.")}
      onRemove={() => void action.run(agent.id, async () => { await projectScans.remove(agent.id); if (editor?.id === agent.id) setEditor(null); if (filter === agent.id) setFilter(""); }, "Agent removed. Its reports are retained.")} />)}</div>}
    <label className="mb-4 grid max-w-sm gap-1 text-xs font-medium text-ink">Report filter<select className={field} value={filter} onChange={(e) => setFilter(e.target.value)}><option value="">All watchers, including removed agents</option>{agents.data?.map((agent) => <option key={agent.id} value={agent.id}>{agent.name}</option>)}</select></label>
    {reports.data && <ScanReports reports={reports.data} />}
  </>;
}
