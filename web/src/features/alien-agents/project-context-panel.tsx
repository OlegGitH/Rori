"use client";

import Link from "next/link";
import { useCallback, useState } from "react";
import { BookOpen, Save } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Empty, field, label, Loading, Notice, textArea, useAction, useResource } from "@/features/platform/shared";
import { alienService } from "@/services/alien-agents";
import type { BackendProject } from "@/services/backend-types";
import type { AlienAgent, AlienProjectContent, AlienTask } from "@/types/alien-agents";

const blank: AlienProjectContent = { goal: "", rules: "", architecture: "", setup: "", current_state: "", next_steps: "", references: [] };
const sections = [
  ["goal", "Project goal", "What is this app for, and what outcome should the team deliver?"],
  ["rules", "Project rules", "Constraints, working conventions and boundaries. These do not grant additional authority."],
  ["architecture", "Application architecture", "Components, repository layout, data stores and important design decisions."],
  ["setup", "Setup and verification", "How to run the app and tests. Use secret references; never paste API keys."],
  ["current_state", "Current state", "What works, what is missing, blockers and known issues."],
  ["next_steps", "Next steps", "Prioritized next actions and acceptance criteria."],
] as const;

function ProjectContextEditor({ project, canWrite }: { project: string; canWrite: boolean }) {
  const load = useCallback(() => alienService.projectContext(project), [project]);
  const data = useResource(load, 10000);
  const action = useAction(data.reload);
  const [draft, setDraft] = useState<AlienProjectContent | null>(null);
  const [base, setBase] = useState(0);
  const [key, setKey] = useState("");
  const current = data.data?.current;
  return <>
    <Notice error={data.error || action.error} notice={action.notice} />
    {!data.data ? <Loading /> : <>
      <p className="mb-3 text-xs text-muted">{current ? `Revision ${current.version} · saved by ${current.actor}` : "No shared context saved yet."} Stored in PostgreSQL independently of any assistant session.</p>
      {!draft && canWrite && <Button variant="outline" onClick={() => { setDraft(current?.content ?? { ...blank }); setBase(current?.version ?? 0); setKey(crypto.randomUUID()); }}>{current ? "Edit project context" : "Set project context"}</Button>}
      {draft ? <form className="mt-4 grid gap-3" onSubmit={(e) => { e.preventDefault(); void action.run("save-context", async () => { await alienService.saveProjectContext(project, { ...draft, references: draft.references.map((value) => value.trim()).filter(Boolean) }, base, key); setDraft(null); }, "Project context saved as a new revision. Future claims receive it."); }}>
        {sections.map(([name, title, placeholder]) => <label className={label} key={name}>{title}<textarea className={textArea} required={name === "goal" || name === "rules"} maxLength={12000} value={draft[name]} placeholder={placeholder} onChange={(e) => setDraft({ ...draft, [name]: e.target.value })} /></label>)}
        <label className={label}>References · one stable record ID, repository path or URL per line<textarea className={textArea} value={draft.references.join("\n")} onChange={(e) => setDraft({ ...draft, references: e.target.value.split("\n") })} /></label>
        <p className="text-xs text-muted">Saving preserves previous revisions. Concurrent edits are rejected; cancel and reopen to review the newest revision before retrying. Agent progress cannot overwrite these rules.</p>
        <div className="flex gap-2"><Button type="submit" disabled={!!action.busy}><Save size={13} />Save context revision</Button><Button type="button" variant="ghost" disabled={!!action.busy} onClick={() => setDraft(null)}>Cancel edit</Button></div>
      </form> : current ? <div className="mt-4 space-y-2">{sections.map(([name, title]) => current.content[name] && <details key={name} className="rounded border border-line p-3"><summary className="cursor-pointer text-xs font-semibold text-ink">{title}</summary><p className="mt-2 whitespace-pre-wrap text-sm text-ink-2">{current.content[name]}</p></details>)}{current.content.references.length > 0 && <p className="break-words text-xs text-muted">References: {current.content.references.join(" · ")}</p>}</div> : <Empty title="Give the next agent a clear starting point">Save the app goal, rules, architecture, setup and next steps before assigning work.</Empty>}
      <h3 className="mb-2 mt-5 text-sm font-semibold text-ink">Recent continuation notes</h3>
      <p className="mb-3 text-xs text-muted">{data.data.trust} Up to ten recent task summaries are shared within the assigned project; full history stays on each task.</p>
      <div className="space-y-2">{data.data.recent.map((entry) => <Link key={entry.entry_id} href={`/alien-agents#task=${entry.task_id}`} className="block rounded border border-line bg-surface-2 p-3"><b className="text-xs text-ink">{entry.ref} · {entry.title} · {entry.status}</b><p className="mt-1 whitespace-pre-wrap text-sm text-ink-2">{entry.payload.summary}</p>{entry.payload.next_steps && <p className="mt-1 text-xs text-muted">Next: {entry.payload.next_steps}</p>}<span className="mt-2 block text-xs text-muted">{entry.actor} · {entry.kind} · client-reported</span></Link>)}</div>
    </>}
  </>;
}

export function ProjectContextPanel({ projects, canWrite }: { projects: BackendProject[]; canWrite: boolean }) {
  const [project, setProject] = useState("");
  return <Card className="mb-6"><CardHeader><CardTitle><span className="flex items-center gap-2"><BookOpen size={16} />Persistent project context</span></CardTitle></CardHeader><CardContent>
    <p className="mb-3 text-sm text-ink-2">Keep app knowledge and project rules with the project. Codex, Claude, Gemini or another authorized guest can continue from saved progress.</p>
    <label className={label}>Context project<select className={field} value={project} onChange={(e) => setProject(e.target.value)}><option value="">Select a project</option>{projects.map((p) => <option key={p.id} value={p.id}>{p.ref} · {p.title}</option>)}</select></label>
    {project && <div className="mt-4"><ProjectContextEditor key={project} project={project} canWrite={canWrite} /></div>}
  </CardContent></Card>;
}

export function TaskHandover({ task, agents, after }: { task: AlienTask; agents: AlienAgent[]; after: () => Promise<void> }) {
  const [agent, setAgent] = useState("");
  const [note, setNote] = useState("");
  const [confirmed, setConfirmed] = useState(false);
  const [operationKey, setOperationKey] = useState("");
  const action = useAction(after);
  const candidates = agents.filter((a) => a.id !== task.agent_id && a.status === "active" && a.project_ids.includes(task.project_id));
  if (!["queued", "running"].includes(task.status)) return null;
  return <div className="mt-5 grid gap-3 rounded border border-line bg-surface-2 p-4">
    <h3 className="text-sm font-semibold text-ink">Continue with a different Alien Agent</h3><Notice error={action.error} notice={action.notice} />
    <p className="text-xs text-muted">The task ID, frozen brief and all checkpoints remain. Handover ends the current lease immediately; the previous guest cannot write to this task in Rori. This does not stop its local process. A report awaiting review must be reviewed first.</p>
    <label className={label}>Successor agent<select className={field} value={agent} onChange={(e) => { setAgent(e.target.value); setOperationKey(crypto.randomUUID()); setConfirmed(false); }}><option value="">Select an authorized guest</option>{candidates.map((a) => <option key={a.id} value={a.id}>{a.name} · {a.runtime}</option>)}</select></label>
    {!candidates.length && <p className="text-xs text-muted">Register another guest with access to this project to enable handover.</p>}
    <label className={label}>Handover note<textarea className={textArea} maxLength={4000} value={note} onChange={(e) => { setNote(e.target.value); setOperationKey(crypto.randomUUID()); }} placeholder="Explain where to resume and what must be checked." /></label>
    <label className="flex items-start gap-2 text-xs text-ink-2"><input type="checkbox" checked={confirmed} onChange={(e) => setConfirmed(e.target.checked)} />End the previous lease and transfer this task with its saved context.</label>
    <Button disabled={!agent || !confirmed || !!action.busy} onClick={() => void action.run("handover", () => alienService.handover(task.id, agent, task.agent_id, note, operationKey), "Task transferred. The successor can claim it and resume from saved context.")}>Transfer task</Button>
  </div>;
}
