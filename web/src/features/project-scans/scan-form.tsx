"use client";

import { useState } from "react";
import { Save, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { field, label, Toggle } from "@/features/platform/shared";
import type { ProjectScanConfig } from "@/types/project-scans";
import { editableScanConfig, scanKinds } from "./scan-config";

type Project = { id: string; ref: string; title: string; status: string };
export function ScanForm({ initial, projects, busy, onSave, onCancel }: {
  initial: ProjectScanConfig; projects: Project[]; busy: boolean;
  onSave: (config: ProjectScanConfig) => void; onCancel: () => void;
}) {
  const [draft, setDraft] = useState(() => editableScanConfig(initial));
  const update = (patch: Partial<ProjectScanConfig>) => setDraft((old) => ({ ...old, ...patch }));
  return <Card className="mb-6 border-accent/40">
    <CardHeader><CardTitle>Configure scan agent</CardTitle><Button variant="ghost" onClick={onCancel} aria-label="Close scan configuration"><X size={16} /></Button></CardHeader>
    <CardContent><form onSubmit={(event) => { event.preventDefault(); onSave(draft); }} className="space-y-5">
      <div className="grid gap-4 md:grid-cols-3">
        <label className={label}>Agent name<input autoFocus className={field} value={draft.name} maxLength={120} required onChange={(e) => update({ name: e.target.value })} /></label>
        <label className={label}>Scan type<select className={field} value={draft.kind} onChange={(e) => update({ kind: e.target.value as ProjectScanConfig["kind"] })}>{scanKinds.map((kind) => <option value={kind.kind} key={kind.kind}>{kind.title}</option>)}</select></label>
        <label className={label}>Scan every (minutes)<input type="number" className={field} min={5} max={10080} required value={draft.interval_minutes} onChange={(e) => update({ interval_minutes: Number(e.target.value) })} /></label>
      </div>
      <fieldset className="rounded-md border border-line p-4"><legend className="px-1 text-xs font-semibold text-ink">Projects to check</legend>
        <div className="mb-3 flex flex-wrap items-center gap-3"><span className="text-xs text-muted">{draft.project_ids.length} selected</span><Button variant="ghost" onClick={() => update({ project_ids: projects.filter((p) => p.status !== "archived").map((p) => p.id) })}>Select active projects</Button><Button variant="ghost" onClick={() => update({ project_ids: [] })}>Clear selection</Button></div>
        <div className="grid max-h-64 gap-2 overflow-auto sm:grid-cols-2">{projects.map((project) => <label key={project.id} className="flex cursor-pointer items-center gap-3 rounded-md border border-line bg-surface-2 px-3 py-3 text-sm text-ink">
          <input type="checkbox" checked={draft.project_ids.includes(project.id)} onChange={(e) => update({ project_ids: e.target.checked ? [...draft.project_ids, project.id] : draft.project_ids.filter((id) => id !== project.id) })} />
          <span><b className="font-medium">{project.title}</b><span className="block text-xs text-muted">{project.ref} · {project.status}</span></span>
        </label>)}</div>
        {projects.length === 0 && <p className="text-xs text-muted">Create a project first, or wait for the backend connection.</p>}
        <p className="mt-3 text-xs text-muted">New projects are added explicitly. Removing a project here leaves its tasks and prior scan reports intact.</p>
      </fieldset>
      <div className="grid gap-4 sm:grid-cols-2">
        {draft.kind !== "security" && <label className={label}>Look back (hours)<input type="number" className={field} min={1} max={720} required value={draft.lookback_hours} onChange={(e) => update({ lookback_hours: Number(e.target.value) })} /></label>}
        {draft.kind === "tasks" && <label className={label}>Flag runs unchanged for (hours)<input type="number" className={field} min={1} max={168} required value={draft.stale_hours} onChange={(e) => update({ stale_hours: Number(e.target.value) })} /></label>}
        {draft.kind === "spend" && <label className={label}>Cost alert threshold per project (USD)<input type="number" className={field} min={0.01} max={100000} step={0.01} required value={draft.cost_threshold_usd} onChange={(e) => update({ cost_threshold_usd: Number(e.target.value) })} /></label>}
      </div>
      <Toggle checked={draft.enabled} onChange={(enabled) => update({ enabled })} label="Run automatically" description="The background worker scans on this schedule. A scan already in progress finishes when you pause the schedule." />
      <div className="flex items-center justify-end gap-2"><Button variant="outline" onClick={onCancel}>Cancel</Button><Button type="submit" disabled={busy || draft.project_ids.length === 0}><Save size={14} />Save agent</Button></div>
    </form></CardContent>
  </Card>;
}
