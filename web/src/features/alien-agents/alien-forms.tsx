"use client";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { field, label, textArea } from "@/features/platform/shared";
import type { BackendProject } from "@/services/backend-types";
import type { AlienAgent, AlienAgentInput, AlienTaskInput } from "@/types/alien-agents";

export function AlienAgentForm({ projects, busy, onSave, onClose }: { projects: BackendProject[]; busy: boolean; onSave: (input: AlienAgentInput) => void; onClose: () => void }) {
  const [form, setForm] = useState<AlienAgentInput>({ name: "", provider: "openai", runtime: "Codex", model: "", project_ids: [], max_concurrency: 1 });
  return <form className="grid gap-4 rounded-lg border border-line bg-surface p-5" onSubmit={(event) => { event.preventDefault(); onSave(form); }}>
    <h2 className="font-semibold text-ink">Register a guest collaborator</h2>
    <div className="grid gap-3 md:grid-cols-2"><label className={label}>Agent name<input required maxLength={120} className={field} value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></label>
      <label className={label}>Provider<input required maxLength={80} list="alien-providers" className={field} value={form.provider} onChange={(e) => setForm({ ...form, provider: e.target.value })} /><datalist id="alien-providers"><option value="openai" /><option value="anthropic" /><option value="google-gemini" /><option value="other" /></datalist></label>
      <label className={label}>Runtime<input required maxLength={120} list="alien-runtimes" className={field} value={form.runtime} onChange={(e) => setForm({ ...form, runtime: e.target.value })} /><datalist id="alien-runtimes"><option value="Codex" /><option value="Claude Code" /><option value="Gemini CLI" /><option value="Custom client" /></datalist></label>
      <label className={label}>Model (optional, declared by you)<input maxLength={160} className={field} value={form.model} onChange={(e) => setForm({ ...form, model: e.target.value })} /></label>
      <label className={label}>Concurrent tasks<input type="number" min={1} max={8} required className={field} value={form.max_concurrency} onChange={(e) => setForm({ ...form, max_concurrency: Number(e.target.value) })} /></label></div>
    <fieldset><legend className="mb-2 text-xs font-semibold text-ink-2">Allowed projects · select at least one</legend><div className="grid gap-2 md:grid-cols-2">{projects.map((project) => <label className="flex items-center gap-2 text-sm text-ink-2" key={project.id}><input type="checkbox" checked={form.project_ids.includes(project.id)} onChange={(e) => setForm({ ...form, project_ids: e.target.checked ? [...form.project_ids, project.id] : form.project_ids.filter((id) => id !== project.id) })} />{project.ref} · {project.title}</label>)}</div></fieldset>
    <p className="text-xs text-muted">Registration does not launch a model. Connect your assistant with a guest token. Provider and runtime names are declarations, not verified attestations.</p>
    <div className="flex gap-2"><Button disabled={busy || !form.project_ids.length} type="submit">Register agent</Button><Button variant="outline" type="button" onClick={onClose}>Cancel</Button></div>
  </form>;
}

export function AlienTaskForm({ agents, projects, busy, onSave, onClose }: { agents: AlienAgent[]; projects: BackendProject[]; busy: boolean; onSave: (input: AlienTaskInput) => void; onClose: () => void }) {
  const [form, setForm] = useState({ agent_id: "", project_id: "", work_id: "", title: "", instructions: "", criteria: "", collaborators: ["jarvis"] });
  const [operationKey] = useState(() => crypto.randomUUID());
  const agent = agents.find((a) => a.id === form.agent_id);
  return <form className="grid gap-4 rounded-lg border border-line bg-surface p-5" onSubmit={(event) => { event.preventDefault(); onSave({ ...form, criteria: form.criteria.split("\n").map((line) => line.trim()).filter(Boolean), operation_key: operationKey }); }}>
    <h2 className="font-semibold text-ink">Assign scoped work</h2>
    <div className="grid gap-3 md:grid-cols-2"><label className={label}>Guest agent<select required className={field} value={form.agent_id} onChange={(e) => setForm({ ...form, agent_id: e.target.value, project_id: "" })}><option value="">Select agent</option>{agents.filter((a) => a.status === "active").map((a) => <option key={a.id} value={a.id}>{a.name} · {a.runtime}</option>)}</select></label>
      <label className={label}>Project<select required className={field} value={form.project_id} onChange={(e) => setForm({ ...form, project_id: e.target.value })}><option value="">Select project</option>{projects.filter((p) => agent?.project_ids.includes(p.id)).map((p) => <option key={p.id} value={p.id}>{p.ref} · {p.title}</option>)}</select></label>
      <label className={label}>Task title<input required maxLength={200} className={field} value={form.title} onChange={(e) => setForm({ ...form, title: e.target.value })} /></label>
      <label className={label}>Existing work ID (optional continuation)<input maxLength={128} className={field} value={form.work_id} onChange={(e) => setForm({ ...form, work_id: e.target.value })} placeholder="Opaque ID from the Work inbox" /></label></div>
    <label className={label}>Instructions and scope<textarea required maxLength={16000} className={textArea} value={form.instructions} onChange={(e) => setForm({ ...form, instructions: e.target.value })} placeholder="Describe the outcome, constraints, workspace and what the assistant may do." /></label>
    <label className={label}>Acceptance criteria · one per line<textarea required maxLength={12000} className={textArea} value={form.criteria} onChange={(e) => setForm({ ...form, criteria: e.target.value })} /></label>
    <fieldset><legend className="mb-2 text-xs font-semibold text-ink-2">Collaborate with team roles</legend><div className="flex flex-wrap gap-4">{["jarvis", "research", "engineering", "critic"].map((role) => <label className="flex items-center gap-2 text-sm capitalize text-ink-2" key={role}><input type="checkbox" checked={form.collaborators.includes(role)} onChange={(e) => setForm({ ...form, collaborators: e.target.checked ? [...form.collaborators, role] : form.collaborators.filter((r) => r !== role) })} />{role}</label>)}</div></fieldset>
    <p className="text-xs text-muted">The task saves a context snapshot. Team roles describe the handoff; they do not open a live chat or expand tool permissions. Completing this task does not automatically complete an existing Rori run.</p>
    <div className="flex gap-2"><Button disabled={busy || !form.collaborators.length} type="submit">Assign task</Button><Button variant="outline" type="button" onClick={onClose}>Cancel</Button></div>
  </form>;
}
