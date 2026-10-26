"use client";

import { useCallback, useState } from "react";
import Link from "next/link";
import { Bot, Gavel, GitBranch, Laptop, Save, Scale, UserRound } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { MetricCard } from "@/components/ui/metric-card";
import { cn } from "@/lib/utils";
import { platform } from "@/services/platform";
import type { CourtCase, DelegationJob, OrganizationSettings } from "@/types/platform";
import { Empty, Loading, Notice, StatusBadge, Toggle, field, label, textArea, useAction, useResource, usd, when } from "./shared";

const subjectIcon = (kind: string) => kind === "device" ? Laptop : kind === "human" ? UserRound : Bot;

/** Resolves what one identity may actually do from the live run template,
 *  organization settings, tool policies, and device grants. */
export function AuthorityPage({ subject: initial, embedded = false }: { subject?: string; embedded?: boolean }) {
  const [subject, setSubject] = useState(initial ?? "");
  const load = useCallback(() => platform.authority(subject || undefined), [subject]);
  const { data, error } = useResource(load, 60_000);
  const groups = data ? [...new Set(data.capabilities.map((c) => c.group))] : [];
  return <>
    {!embedded && <PageHeader eyebrow="Governance" title="Authority" description="What each agent, computer, and human role can do right now, resolved from the run template, autonomy settings, tool policies, and device grants." />}
    <Notice error={error} />
    {!data ? <Loading /> : <div className={cn("grid gap-4", !embedded && "xl:grid-cols-[260px_1fr]")}>
      {!embedded && <Card className="h-fit"><CardHeader><CardTitle>Subject</CardTitle></CardHeader><CardContent className="grid gap-1 p-2">
        {data.subjects.map((item) => { const Icon = subjectIcon(item.kind); const active = item.id === data.subject.id; return <button key={item.id} type="button" onClick={() => setSubject(item.id)} aria-pressed={active} className={cn("flex items-center gap-2.5 rounded-md px-3 py-2 text-left text-sm transition", active ? "bg-accent-soft text-accent-text" : "text-ink-2 hover:bg-hover")}><Icon size={15} className="shrink-0" /><span className="min-w-0 truncate">{item.label}</span><span className="ml-auto text-[10px] uppercase tracking-wide text-muted">{item.kind}</span></button>; })}
      </CardContent></Card>}
      <Card><CardHeader><div><CardTitle>Effective authority · {data.subject.label}</CardTitle><p className="mt-1 text-xs text-muted">Every row names the setting that decides it. Change a decision where its source lives.</p></div>
        <div className="flex flex-wrap gap-2"><Link className="text-xs font-semibold text-accent-text hover:underline" href="/autonomy">Autonomy</Link><Link className="text-xs font-semibold text-accent-text hover:underline" href="/tools">Tool policies</Link></div></CardHeader>
        <CardContent className="grid gap-5">{groups.map((group) => <section key={group}><h3 className="mb-2 text-[11px] font-bold uppercase tracking-wide text-muted">{group}</h3>
          <div className="divide-y divide-line rounded-md border border-line">{data.capabilities.filter((c) => c.group === group).map((c) => <div key={c.capability} className="grid gap-1 px-3 py-2.5 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center"><div className="min-w-0"><b className="block text-sm font-medium text-ink">{c.capability}</b><span className="text-xs text-muted">{c.source}</span></div><StatusBadge status={c.decision} label={c.decision === "approval_required" ? "approval" : c.decision} /></div>)}</div></section>)}</CardContent></Card>
    </div>}
  </>;
}

function JobTree({ jobs }: { jobs: DelegationJob[] }) {
  const children = (parent: string | null) => jobs.filter((job) => (job.parent_job_id ?? job.resumes_job_id ?? null) === parent);
  const render = (job: DelegationJob, depth: number): React.ReactNode => <li key={job.id}>
    <div className="flex flex-wrap items-center gap-2 py-1.5" style={{ paddingLeft: depth * 20 }}>
      <GitBranch size={13} className="text-faint" /><b className="text-xs font-semibold text-ink">{job.ref}</b><span className="text-xs text-ink-2">{job.role}</span><StatusBadge status={job.status} />
      {job.resumes_job_id && <Badge severity="info">continuation</Badge>}
      <span className="min-w-0 flex-1 truncate text-xs text-muted" title={job.objective}>{job.objective}</span>
      <span className="text-[11px] tabular-nums text-muted">{job.tool_calls} tools · {job.device_actions} device · {job.approvals} approvals · {usd(job.cost_usd)}</span>
    </div>
    {job.allowed_tools.length > 0 && <div className="pb-1 text-[11px] text-faint" style={{ paddingLeft: depth * 20 + 21 }}>granted: {job.allowed_tools.join(", ")}</div>}
    <ul>{children(job.id).map((child) => render(child, depth + 1))}</ul>
  </li>;
  return <ul>{children(null).map((job) => render(job, 0))}</ul>;
}

/** The delegation chain of recent runs: which role Rori gave work to,
 *  with which tools, and what each job used. */
export function DelegationPage() {
  const runs = useResource(platform.delegations, 15_000);
  const settings = useResource(platform.settings, 0);
  return <>
    <PageHeader eyebrow="Governance" title="Delegation" description="How Rori hands work to specialists. Each job shows the tools it was granted and what it actually used; continuations resume a failed job instead of starting over." />
    <Notice error={runs.error || settings.error} />
    {settings.data && <div className="mb-4 grid gap-3 sm:grid-cols-3">
      <MetricCard icon={GitBranch} label="Jobs per run" value={settings.data.max_jobs} caption="Delegation stops at this limit" />
      <MetricCard icon={Scale} label="Manager rounds" value={settings.data.max_manager_rounds} caption="Rori planning turns per run" />
      <MetricCard icon={Bot} label="Specialist turns" value={settings.data.max_specialist_turns} caption="Tool turns per specialist job" />
    </div>}
    {!runs.data ? <Loading /> : runs.data.length === 0 ? <Empty title="No delegations yet">Runs that delegate to research, engineering, or critic jobs appear here.</Empty> :
      <div className="grid gap-3">{runs.data.map((run) => <Card key={run.run_id}><CardHeader><div className="min-w-0"><CardTitle className="truncate">{run.message || run.run_id}</CardTitle><p className="mt-1 text-xs text-muted">{when(run.created_at)} · {run.jobs.length} job{run.jobs.length === 1 ? "" : "s"}</p></div><StatusBadge status={run.status} /></CardHeader>
        <CardContent className="py-3">{run.jobs.length === 0 ? <p className="text-xs text-muted">Rori answered without delegating.</p> : <JobTree jobs={run.jobs} />}</CardContent></Card>)}</div>}
  </>;
}

/** Organization-wide limits every new run is frozen with. */
export function AutonomyPage() {
  const { data, error, setData } = useResource(platform.settings, 0);
  const action = useAction();
  const [draft, setDraft] = useState<OrganizationSettings | null>(null);
  const value = draft ?? data;
  const update = (patch: Partial<OrganizationSettings>) => value && setDraft({ ...value, ...patch });
  const save = () => value && action.run("save", async () => { const saved = await platform.updateSettings(value); setData(saved); setDraft(null); }, "Autonomy limits saved. New runs use them; running runs keep the limits they started with.");
  const number = (key: "max_jobs" | "max_manager_rounds" | "max_specialist_turns", text: string, hint: string, max: number) => value && <label className={label}>{text}<input className={field} type="number" min={1} max={max} value={value[key]} onChange={(event) => update({ [key]: Number(event.target.value) })} /><span className="font-normal text-muted">{hint}</span></label>;
  return <>
    <PageHeader eyebrow="Governance" title="Autonomy" description="How far agents may go on their own. Limits are frozen into each run when it starts, so a change never alters work in flight." actions={draft && <Button onClick={save} disabled={action.busy !== ""}><Save size={13} />Save changes</Button>} />
    <Notice error={error || action.error} notice={action.notice} />
    {!value ? <Loading /> : <div className="grid gap-4 xl:grid-cols-2">
      <Card><CardHeader><CardTitle>Work limits</CardTitle></CardHeader><CardContent className="grid gap-4 sm:grid-cols-3">
        {number("max_jobs", "Jobs per run", "Specialist jobs Rori may start", 50)}
        {number("max_manager_rounds", "Manager rounds", "Rori planning turns", 30)}
        {number("max_specialist_turns", "Specialist turns", "Tool turns per job", 30)}
      </CardContent></Card>
      <Card><CardHeader><CardTitle>Computer access</CardTitle></CardHeader><CardContent className="grid gap-2">
        <Toggle checked={value.device_reads} onChange={(checked) => update({ device_reads: checked })} label="Agents may read registered computers" description="System facts, file lists, and file contents inside each computer's workspace." />
        <Toggle checked={value.device_commands} onChange={(checked) => update({ device_commands: checked })} label="Agents may propose commands" description="Every command still waits for an exact human approval and the computer's own allowlist." />
      </CardContent></Card>
      <Card className="xl:col-span-2"><CardContent className="flex flex-wrap items-center justify-between gap-3 text-xs text-muted"><span>Spending limits live in <Link href="/costs" className="font-semibold text-accent-text hover:underline">Costs</Link>; per-tool switches live in <Link href="/tools" className="font-semibold text-accent-text hover:underline">Tool Registry</Link>.</span><span>Last changed {when(value.updated_at)}{value.updated_by ? ` by ${value.updated_by}` : ""}</span></CardContent></Card>
    </div>}
  </>;
}

// Critic scores are 0-10 (the critic's output schema and the backend's ruling check).
const validScore = (value: string) => value.trim() !== "" && Number(value) >= 0 && Number(value) <= 10;

function RulingForm({ item, onDone }: { item: CourtCase; onDone: () => Promise<void> }) {
  const [score, setScore] = useState("");
  const [note, setNote] = useState("");
  const action = useAction(onDone);
  return <div className="grid gap-2 border-t border-line pt-3">
    <Notice error={action.error} />
    <label className={label}>Note<textarea className={cn(textArea, "min-h-16")} value={note} onChange={(event) => setNote(event.target.value)} placeholder="Why the critic was right or wrong" /></label>
    <div className="flex flex-wrap items-end gap-2">
      <Button variant="secondary" disabled={action.busy !== ""} onClick={() => void action.run("upheld", () => platform.rule(item.job_id, "upheld", null, note))}>Uphold critic</Button>
      <label className={cn(label, "w-36")}>Corrected score<input className={field} inputMode="decimal" placeholder="0–10" value={score} onChange={(event) => setScore(event.target.value)} /></label>
      <Button disabled={action.busy !== "" || !validScore(score)} onClick={() => void action.run("overturned", () => platform.rule(item.job_id, "overturned", Number(score), note))}>Overturn</Button>
    </div>
  </div>;
}

/** Human review of critic verdicts. Overturned scores replace the critic's
 *  score in the model steward's learning. */
export function AgentCourtPage() {
  const { data, error, reload } = useResource(platform.court, 30_000);
  const [open, setOpen] = useState("");
  const pending = data?.filter((item) => !item.ruling).length ?? 0;
  return <>
    <PageHeader eyebrow="Trust & Evidence" title="Agent Court" description="Review what the critic decided about each specialist job. Uphold it, or overturn it with a corrected score; the model steward learns from your ruling instead of the critic's." status={data ? `${pending} awaiting ruling` : undefined} statusSeverity={pending ? "warning" : "safe"} />
    <Notice error={error} />
    {!data ? <Loading /> : data.length === 0 ? <Empty title="No reviewed jobs yet">When the critic reviews a research or engineering job, the case appears here.</Empty> :
      <div className="grid gap-3">{data.map((item) => <Card key={item.job_id}><CardContent className="grid gap-3">
        <div className="flex flex-wrap items-start justify-between gap-3"><div className="min-w-0"><div className="flex flex-wrap items-center gap-2"><Gavel size={14} className="text-accent-text" /><b className="text-sm font-semibold text-ink">{item.job_ref}</b><span className="text-xs text-ink-2">{item.role}</span><span className="text-xs text-muted">{item.model_ref}</span></div><p className="mt-1 text-sm text-ink-2">{item.objective}</p></div>
          <div className="flex flex-wrap items-center gap-2"><StatusBadge status={item.verdict === "accept" ? "passed" : item.verdict === "revise" ? "warn" : item.verdict === "" ? "pending" : "failed"} label={`critic: ${item.verdict || "pending"}${item.score != null ? ` · ${item.score.toFixed(2)}` : ""}`} />
            {item.ruling ? <StatusBadge status={item.ruling.ruling === "upheld" ? "passed" : "warn"} label={item.ruling.ruling === "upheld" ? "upheld" : `overturned · ${item.ruling.score?.toFixed(2)}`} /> : <Button variant="outline" onClick={() => setOpen(open === item.job_id ? "" : item.job_id)}>Rule</Button>}</div></div>
        {item.review_summary && <p className="rounded-md bg-surface-2 px-3 py-2 text-xs text-ink-2"><b className="font-semibold text-ink">{item.review_ref}: </b>{item.review_summary}</p>}
        {item.review_findings && item.review_findings.length > 0 && <ul className="list-disc pl-5 text-xs text-muted">{item.review_findings.map((finding) => <li key={finding}>{finding}</li>)}</ul>}
        {item.ruling?.note && <p className="text-xs text-muted">Ruling note: {item.ruling.note} — {item.ruling.decided_by}, {when(item.ruling.decided_at)}</p>}
        {open === item.job_id && !item.ruling && <RulingForm item={item} onDone={async () => { setOpen(""); await reload(); }} />}
      </CardContent></Card>)}</div>}
  </>;
}
