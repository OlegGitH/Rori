"use client";

import Link from "next/link";
import { useState, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import { ArrowLeft, ArrowRight, Check, FileInput, FolderKanban, GitBranch, ListTodo, Plus, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { type WorkBrief, type WorkKind, type WorkRecord } from "@/types/work";
import { useWorkIntake } from "./use-work-intake";

const kinds = [
  { kind: "task", title: "Task", description: "One outcome with a reviewable deliverable.", icon: ListTodo },
  { kind: "subtask", title: "Subtask", description: "A bounded part of an existing task.", icon: GitBranch },
  { kind: "input", title: "Supporting input", description: "Source material for future work.", icon: FileInput },
  { kind: "project", title: "Project", description: "A shared goal, scope and success measures.", icon: FolderKanban },
] as const;
const control = "mt-1 block w-full rounded-md border border-line-strong bg-surface px-3 py-2 text-sm font-normal text-ink outline-none focus:border-accent focus:ring-2 focus:ring-accent/30 disabled:bg-surface-3";
function Field({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return <label className="block text-xs font-semibold text-ink-2">{label}{hint && <span className="my-1 block text-xs font-normal leading-5 text-muted">{hint}</span>}{children}</label>;
}

export function CreateWorkButton({ kind = "task", projectID = "", parent, label = "Create work", onSaved }: { kind?: WorkKind; projectID?: string; parent?: WorkRecord; label?: string; onSaved?: (record: WorkRecord) => void }) {
  const [open, setOpen] = useState(false);
  const router = useRouter();
  return <><Button className="shrink-0 whitespace-nowrap" onClick={() => setOpen(true)}><Plus size={14} />{label}</Button>{open && <CreateWorkDialog initialKind={kind} projectID={projectID} parent={parent} onClose={() => setOpen(false)} onSaved={(record) => { setOpen(false); if (onSaved) onSaved(record); else router.push(`/work?selected=${record.id}`); }} />}</>;
}

export function CreateWorkDialog({ initialKind, projectID, parent, onClose, onSaved }: { initialKind: WorkKind; projectID: string; parent?: WorkRecord; onClose: () => void; onSaved: (record: WorkRecord) => void }) {
  const { dialog, form, heading, step, input, setInput, criteria, setCriteria, criteriaList, portfolio, records, loading, error, saving, discard, setDiscard, close, brief, selectKind, changeStep, submit, availableInputs, selectedParent } = useWorkIntake({ initialKind, projectID, parent, onClose, onSaved });
  const text = (key: keyof WorkBrief, label: string, hint: string, required = false, rows = 3) => <Field label={label} hint={hint}><textarea required={required} rows={rows} maxLength={key === "content" ? 10000 : 3000} className={control} value={String(input.brief[key])} onChange={(e) => brief(key, e.target.value)} /></Field>;
  return <dialog ref={dialog} aria-labelledby="create-work-title" aria-describedby="create-work-description" onCancel={(event) => { event.preventDefault(); close(); }} className="fixed inset-0 m-auto max-h-[92dvh] w-[min(900px,94vw)] overflow-y-auto rounded-xl border border-line bg-surface p-0 text-ink shadow-2xl backdrop:bg-canvas/50">
    <header className="sticky top-0 z-10 border-b bg-surface px-6 py-4"><div className="flex items-center justify-between"><div><p className="mb-1 text-[10px] font-bold uppercase tracking-widest text-accent-text">Work intake</p><h2 id="create-work-title" ref={heading} tabIndex={-1} className="text-xl font-semibold outline-none">Create {input.kind === "input" ? "supporting input" : input.kind}</h2></div><button type="button" aria-label="Close create work" disabled={saving} onClick={close} className="rounded p-2 hover:bg-hover"><X size={20} /></button></div><p id="create-work-description" className="mt-2 text-xs text-muted">Define the outcome, supply the context, then review. Saving never starts an agent.</p><ol className="mt-4 flex gap-4 text-xs">{["Define", "Context & boundaries", "Review & save"].map((label, index) => <li key={label} aria-current={step === index ? "step" : undefined} className={step === index ? "font-semibold text-accent-text" : "text-faint"}>{index < step ? "✓" : index + 1} · {label}</li>)}</ol></header>
    {discard ? <div className="space-y-4 p-6"><h3 className="font-semibold">Discard this unsaved brief?</h3><p className="text-sm text-ink-2">Your changes have not been saved. Keep editing to save them to the work inbox.</p><Button variant="outline" onClick={() => setDiscard(false)}>Keep editing</Button><Button className="ml-2" variant="danger" onClick={onClose}>Discard changes</Button></div> : <form ref={form} onSubmit={submit}>
      <fieldset disabled={saving} className="space-y-5 p-6">
        {error && <div role="alert" className="rounded border border-bad-line bg-bad-soft p-3 text-sm text-bad">{error}</div>}
        {loading && <p role="status" className="text-xs text-muted">Loading saved projects and work…</p>}
        {step === 0 && <>
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">{kinds.map(({ kind, title, description, icon: Icon }) => <button key={kind} type="button" aria-pressed={input.kind === kind} onClick={() => selectKind(kind)} className={`rounded-lg border p-3 text-left ${input.kind === kind ? "border-accent bg-accent-soft ring-1 ring-accent" : "border-line hover:bg-surface-2"}`}><Icon size={18} className="mb-2 text-accent-text" /><b className="block text-xs">{title}</b><span className="mt-1 block text-[11px] leading-4 text-muted">{description}</span></button>)}</div>
          <Field label="Title *" hint="Use an action and a concrete subject, for example: Compare three deployment options."><input autoFocus required maxLength={160} className={control} value={input.title} onChange={(e) => setInput({ ...input, title: e.target.value })} /></Field>
          {input.kind === "subtask" ? <Field label="Parent task *" hint="A subtask inherits its parent’s project and receives the parent brief as background. It runs independently."><select required className={control} value={input.parent_id} onChange={(e) => { const task = records.find((r) => r.id === e.target.value); setInput({ ...input, parent_id: e.target.value, project_id: task?.project_id ?? "", brief: { ...input.brief, input_ids: [] } }); }}><option value="">Choose a saved task</option>{records.filter((r) => r.kind === "task").map((r) => <option key={r.id} value={r.id}>{r.ref} · {r.title}</option>)}</select></Field> : input.kind !== "project" && <Field label="Project" hint="Optional. Shared context for this work. Selects from the latest 100 projects."><select className={control} value={input.project_id} onChange={(e) => setInput({ ...input, project_id: e.target.value, brief: { ...input.brief, input_ids: [] } })}><option value="">No project</option>{portfolio.projects.filter((p) => p.status === "active").map((p) => <option key={p.id} value={p.id}>{p.ref} · {p.title}</option>)}</select></Field>}
          {input.kind === "input" ? <>
            {text("source", "Original source *", "Identify the document, author, record ID, or URL. URLs are references; Rori does not fetch them here.", true, 2)}
            {text("content", "Source content *", "Paste the relevant excerpt. Do not include API keys or passwords. This remains unverified supplied material.", true, 7)}
            {text("context", "Why this input matters", "Explain how this material helps the task, including any known limitations.")}
          </> : <>
            {text("outcome", input.kind === "project" ? "Project goal *" : "Desired outcome *", "What should change or become known? Explain the purpose and why it matters.", true)}
            <Field label="Success criteria *" hint="One measurable check per line. Example: Compare cost, reliability and recovery time for all three options."><textarea required maxLength={6000} rows={4} className={control} value={criteria} onChange={(e) => setCriteria(e.target.value)} /></Field>
            {text("deliverable", input.kind === "project" ? "Key deliverables" : "Expected deliverable *", "Describe the output: report, patch proposal, comparison table, JSON schema, test evidence…", input.kind !== "project")}
          </>}
        </>}
        {step === 1 && <>
          {input.kind !== "input" && <>
            {text("context", "Background & known facts", "Provide the relevant current state, decisions and assumptions. Explain unfamiliar terms.")}
            <div className="grid gap-4 sm:grid-cols-2">{text("scope", "In scope", "What should this work cover?")}{text("exclusions", "Out of scope", "What should it leave for later?")}</div>
            {text("constraints", "Constraints & dependencies", "Compatibility, standards, available resources, dependencies or prohibited changes. These describe the task; they do not grant tools.")}
            <div className="grid gap-4 sm:grid-cols-2">{text("audience", "Audience & output style", "Who will use the result? Preferred language, length and format.", false, 2)}{text("examples", "Example of a good result", "Include a short input/output example or acceptance example.", false, 2)}</div>
            <Field label="When information is missing"><select className={control} value={input.brief.uncertainty} onChange={(e) => brief("uncertainty", e.target.value as WorkBrief["uncertainty"])}><option value="report_blockers">Return blockers and questions</option><option value="state_assumptions">Proceed with clearly stated assumptions</option></select></Field>
            {input.kind !== "project" && <section aria-label="Supporting inputs" className="rounded-lg border bg-surface-2 p-4"><h3 className="text-xs font-semibold">Attach saved inputs · {input.brief.input_ids.length}/8</h3><p className="my-2 text-xs text-muted">Select from the latest 100 work records in this project. Only selected inputs are included. Save an input first if it is not here.</p>{availableInputs.length === 0 && <p className="text-xs text-muted">No matching inputs saved yet.</p>}{availableInputs.map((r) => <label key={r.id} className="mt-2 flex items-start gap-2 text-xs"><input type="checkbox" checked={input.brief.input_ids.includes(r.id)} disabled={!input.brief.input_ids.includes(r.id) && input.brief.input_ids.length >= 8} onChange={(e) => brief("input_ids", e.target.checked ? [...input.brief.input_ids, r.id] : input.brief.input_ids.filter((id) => id !== r.id))} /><span>{r.ref} · {r.title} <span className="text-faint">({r.brief.sensitivity} · unverified)</span></span></label>)}</section>}
          </>}
          <div className="grid gap-4 sm:grid-cols-3"><Field label="Sensitivity" hint="A descriptive label; existing access rules still apply."><select className={control} value={input.brief.sensitivity} onChange={(e) => brief("sensitivity", e.target.value as WorkBrief["sensitivity"])}><option value="public">Public</option><option value="internal">Internal</option><option value="confidential">Confidential</option></select></Field>{input.kind !== "input" && <><Field label="Priority" hint="Planning only; does not reorder the execution queue."><select className={control} value={input.brief.priority} onChange={(e) => brief("priority", e.target.value as WorkBrief["priority"])}><option value="low">Low</option><option value="normal">Normal</option><option value="high">High</option></select></Field><Field label="Target date" hint="Planning only; does not schedule or stop execution."><input type="date" className={control} value={input.brief.target_date} onChange={(e) => brief("target_date", e.target.value)} /></Field></>}</div>
        </>}
        {step === 2 && <>
          <section className="rounded-lg border border-accent-line bg-accent-soft p-4"><h3 className="font-semibold">{input.title}</h3><p className="mt-1 text-xs capitalize">{input.kind} · {input.brief.sensitivity}{input.kind !== "input" && ` · ${input.brief.priority} priority`}</p><p className="mt-2 text-xs text-ink-2">{selectedParent ? `Parent: ${selectedParent.ref} · ${selectedParent.title}` : portfolio.projects.find((p) => p.id === input.project_id)?.title ?? (input.kind === "project" ? "Creates a new project in the project portfolio." : "No project association.")}</p></section>
          <dl className="space-y-3 text-sm">{Object.entries({ ...input.brief, criteria: criteriaList, input_ids: input.brief.input_ids.map((id) => records.find((r) => r.id === id)?.ref ?? id) }).filter(([, value]) => Array.isArray(value) ? value.length : value).map(([key, value]) => <div key={key} className="grid gap-1 border-b pb-3 sm:grid-cols-[150px_1fr]"><dt className="text-xs font-semibold capitalize text-muted">{key.replaceAll("_", " ")}</dt><dd className="whitespace-pre-wrap break-words text-xs leading-5">{Array.isArray(value) ? value.join("\n") : value}</dd></div>)}</dl>
          <p className="rounded border p-3 text-xs leading-5 text-ink-2">Saving creates an immutable brief and a snapshot of the linked context. You can inspect the exact assembled brief in the work inbox. {input.kind === "task" || input.kind === "subtask" ? "Launch is a separate action and uses the configured model, critic reviews, and execution limits." : "This record does not execute work."}</p>
        </>}
      </fieldset>
      <footer className="sticky bottom-0 flex flex-wrap items-center gap-3 border-t bg-surface px-6 py-4"><Link href="/docs/web-console#plan-work" target="_blank" className="mr-auto text-xs text-accent-text underline">Writing an effective brief ↗</Link>{step > 0 && <Button type="button" variant="outline" disabled={saving} onClick={() => changeStep(step - 1)}><ArrowLeft size={14} />Back</Button>}<Button disabled={loading || saving} type="submit">{saving ? "Saving…" : step < 2 ? "Continue" : `Save ${input.kind === "input" ? "input" : input.kind}`}{step < 2 ? <ArrowRight size={14} /> : <Check size={14} />}</Button></footer>
    </form>}
  </dialog>;
}
