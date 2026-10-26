"use client";

import { FormEvent, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { BadgeCheck, BrainCircuit, Download, FileText, Fingerprint, GitCommitHorizontal, Link2, Plus, Search, SearchCheck, ShieldCheck, Split, TriangleAlert, X } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { MetricCard } from "@/components/ui/metric-card";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useControlPlane } from "@/hooks/use-control-plane";
import { Notice, useAction } from "@/features/platform/shared";
import type { ControlPlaneSnapshot } from "@/types/control-plane";

const emptyRecords: ControlPlaneSnapshot["records"] = { projects: [], objectives: [], sessions: [], runs: [], jobs: [], results: [], evidence: [], artifacts: [], decisions: [], events: [], deviceReceipts: [] };
const short = (value: string, size = 140) => value.length > size ? `${value.slice(0, size - 1)}…` : value;

export function EpistemicPage() {
  const { snapshot } = useControlPlane();
  const records = snapshot.records ?? emptyRecords;
  const supplied = records.evidence.filter((item) => item.kind === "supplied");
  const unverified = records.evidence.filter((item) => item.kind === "unverified_model_knowledge");
  const accepted = records.decisions.filter((item) => item.status === "accepted");
  const linked = records.decisions.filter((item) => item.evidence_ids.length + item.result_ids.length > 0);
  const coverage = records.decisions.length ? Math.round((linked.length / records.decisions.length) * 100) : 0;

  return <>
    <PageHeader eyebrow="Trust & Epistemics" title="Epistemic Engine" description="Inspect the durable evidence classifications that support agent reports and decisions. Contradiction detection and independent verification remain planned." status={snapshot.source === "live" ? "Derived from backend records" : "Demo fallback"} />
    <div className="grid grid-cols-2 gap-3 lg:grid-cols-6">
      <MetricCard label="Evidence records" value={records.evidence.length} icon={FileText} />
      <MetricCard label="Supplied material" value={supplied.length} icon={BadgeCheck} severity="safe" />
      <MetricCard label="Unverified model knowledge" value={unverified.length} icon={TriangleAlert} severity="warning" />
      <MetricCard label="Specialist results" value={records.results.length} icon={SearchCheck} />
      <MetricCard label="Accepted decisions" value={accepted.length} icon={Fingerprint} severity="safe" />
      <MetricCard label="Decision linkage" value={`${coverage}%`} icon={BrainCircuit} severity={coverage === 100 ? "safe" : "warning"} />
    </div>

    <Card className="mt-4"><CardHeader><CardTitle>Assurance pipeline</CardTitle><Badge severity="warning">Partial implementation</Badge></CardHeader><CardContent>
      <div className="grid gap-3 md:grid-cols-3 xl:grid-cols-6">
        {[
          ["Report", `${records.results.length} persisted`, true], ["Evidence", `${records.evidence.length} classified`, true],
          ["Contradictions", "Planned", false], ["Verification", "Planned", false],
          ["Confidence", "Not independently assessed", false], ["Decision", `${records.decisions.length} persisted`, true],
        ].map(([label, detail, live]) => <div key={String(label)} className={`rounded-lg border-2 p-4 ${live ? "border-ok-line bg-ok-soft" : "border-line bg-surface-2"}`}><b className="block text-xs">{label}</b><span className="mt-1 block text-[10px] text-muted">{detail}</span><Badge className="mt-3" severity={live ? "safe" : "inactive"}>{live ? "Connected" : "Planned"}</Badge></div>)}
      </div>
    </CardContent></Card>

    <Card className="mt-4"><CardHeader><CardTitle>Unverified model knowledge requiring review</CardTitle><Link href="/evidence" className="text-xs font-semibold text-accent-text">Open evidence explorer →</Link></CardHeader>
      <div className="divide-y">{unverified.length === 0 ? <p className="p-8 text-center text-xs text-muted">No unverified model-authored evidence is stored.</p> : unverified.slice(0, 8).map((item) => <div key={item.id} className="grid items-center gap-3 p-4 md:grid-cols-[1fr_170px_auto]"><div><b className="text-xs">{short(item.content)}</b><small className="mt-1 block font-mono text-[9px] text-faint">{item.id} · result {item.result_id}</small></div><span className="text-[10px] text-muted">{new Date(item.created_at).toLocaleString("en-US")}</span><Link href={`/evidence?selected=${encodeURIComponent(item.id)}`} className="rounded-md border px-3 py-2 text-xs font-semibold text-accent-text">Inspect</Link></div>)}</div>
    </Card>
  </>;
}

export function EvidencePage() {
  const { snapshot } = useControlPlane();
  const records = snapshot.records ?? emptyRecords;
  const [query, setQuery] = useState("");
  const [kind, setKind] = useState("");
  const [selectedID, setSelectedID] = useState("");
  useEffect(() => {
    const frame = requestAnimationFrame(() => {
      const requested = new URLSearchParams(window.location.search).get("selected");
      if (requested) setSelectedID(requested);
    });
    return () => cancelAnimationFrame(frame);
  }, []);
  const visible = useMemo(() => records.evidence.filter((item) => (!kind || item.kind === kind) && `${item.id} ${item.result_id} ${item.content}`.toLowerCase().includes(query.toLowerCase())), [records.evidence, kind, query]);
  const selected = records.evidence.find((item) => item.id === selectedID) ?? visible[0] ?? records.evidence[0];
  const result = records.results.find((item) => item.id === selected?.result_id);
  const job = records.jobs.find((item) => item.id === result?.job_id);
  const run = records.runs.find((item) => item.id === job?.run_id);
  const artifact = records.artifacts.find((item) => item.job_id === job?.id);
  const linkedDecisions = records.decisions.filter((item) => selected && (item.evidence_ids.includes(selected.id) || (result && item.result_ids.includes(result.id))));

  return <>
    <PageHeader eyebrow="Trust & Epistemics" title="Evidence Explorer" description="Inspect persisted supplied material and unverified model knowledge, with links back to the result, specialist job, run, artifact, and decisions that use it." status={`${records.evidence.length} backend records`} />
    <div className="grid gap-4 xl:grid-cols-[.9fr_1.1fr]">
      <Card><div className="flex flex-wrap gap-2 border-b p-3"><div className="relative min-w-52 flex-1"><Search size={13} className="absolute left-3 top-2.5 text-faint" /><input aria-label="Search evidence" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search evidence content or ID…" className="h-8 w-full rounded border pl-8 pr-3 text-xs" /></div><select aria-label="Evidence classification" value={kind} onChange={(event) => setKind(event.target.value)} className="h-8 rounded border bg-surface px-2 text-xs"><option value="">All classifications</option><option value="supplied">Supplied material</option><option value="unverified_model_knowledge">Unverified model knowledge</option></select></div>
        <div className="max-h-[680px] divide-y overflow-y-auto">{visible.length === 0 ? <p className="p-10 text-center text-xs text-muted">No evidence records match this view.</p> : visible.map((item) => <button key={item.id} onClick={() => setSelectedID(item.id)} className={`block w-full p-4 text-left ${selected?.id === item.id ? "bg-accent-soft" : "hover:bg-surface-2"}`}><div className="flex items-center gap-2"><Badge severity={item.kind === "supplied" ? "safe" : "warning"}>{item.kind === "supplied" ? "Supplied" : "Unverified"}</Badge><span className="ml-auto font-mono text-[9px] text-faint">{item.id.slice(0, 12)}</span></div><p className="mt-2 text-xs leading-5 text-ink-2">{short(item.content, 220)}</p><small className="mt-2 block text-[9px] text-faint">Result {item.result_id}</small></button>)}</div>
      </Card>

      <div className="space-y-4">{selected ? <>
        <Card><CardHeader><div><CardTitle>Evidence record</CardTitle><p className="mt-1 font-mono text-[9px] text-faint">{selected.id}</p></div><Badge severity={selected.kind === "supplied" ? "safe" : "warning"}>{selected.kind.replaceAll("_", " ")}</Badge></CardHeader><CardContent><p className="whitespace-pre-wrap text-xs leading-6 text-ink-2">{selected.content}</p><div className="mt-4 grid gap-3 sm:grid-cols-2"><Record label="Created" value={new Date(selected.created_at).toLocaleString("en-US")} /><Record label="Result" value={selected.result_id} mono /><Record label="Source trust" value={selected.kind === "supplied" ? "User-supplied; authenticity not independently verified" : "Model-authored; explicitly unverified"} /><Record label="Decision links" value={String(linkedDecisions.length)} /></div></CardContent></Card>
        <Card><CardHeader><CardTitle>Durable provenance chain</CardTitle><GitCommitHorizontal size={16} className="text-accent-text" /></CardHeader><CardContent><div className="space-y-2">{[
          ["Evidence", selected.id, true], ["Result", result?.id ?? "Missing relation", !!result], ["Specialist job", job ? `${job.ref} · ${job.assigned_role}` : "Missing relation", !!job],
          ["Run", run?.id ?? "Missing relation", !!run], ["Artifact", artifact?.id ?? "No artifact found", !!artifact], ["Decisions", linkedDecisions.map((item) => item.ref).join(", ") || "No decision references this evidence", linkedDecisions.length > 0],
        ].map(([label, value, exists], index) => <div key={String(label)} className="flex gap-3"><div className="flex flex-col items-center"><span className={`grid size-7 place-items-center rounded-full text-[10px] font-bold text-white ${exists ? "bg-accent-fill" : "bg-line-strong"}`}>{index + 1}</span>{index < 5 && <span className="h-7 w-px bg-surface-3" />}</div><div className="pb-3"><b className="block text-[10px] uppercase text-faint">{label}</b><span className="break-all text-xs">{String(value)}</span></div></div>)}</div>{run && <Link href={`/missions?run=${run.id}`} className="mt-3 inline-flex text-xs font-semibold text-accent-text">Open mission and durable result →</Link>}</CardContent></Card>
        {result && <Card><CardHeader><CardTitle>Specialist report</CardTitle><Badge severity="info">Persisted result</Badge></CardHeader><CardContent><p className="text-sm font-semibold">{result.report.summary}</p><List title="Findings" items={result.report.findings} /><List title="Uncertainties" items={result.report.uncertainties} /><List title="Follow-ups" items={result.report.follow_ups} /></CardContent></Card>}
      </> : <Card><CardContent className="py-20 text-center text-xs text-muted">No evidence has been recorded yet.</CardContent></Card>}</div>
    </div>
  </>;
}

export function DecisionsPage() {
  const { snapshot, decide, proposeDecision } = useControlPlane();
  const decisionAction = useAction();
  const records = snapshot.records ?? emptyRecords;
  const certificates = snapshot.certificates;
  const [open, setOpen] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [form, setForm] = useState({ title: "", recommendation: "", rationale: "", project_id: "", supersedes_id: "", evidence_ids: [] as string[], result_ids: [] as string[] });

  const toggle = (field: "evidence_ids" | "result_ids", id: string) => setForm((current) => ({ ...current, [field]: current[field].includes(id) ? current[field].filter((item) => item !== id) : [...current[field], id] }));
  async function submit(event: FormEvent) {
    event.preventDefault(); setSaving(true); setError("");
    const previous = records.decisions.find((item) => item.id === form.supersedes_id);
    try {
      await proposeDecision({ ...form, project_id: previous?.project_id ?? form.project_id });
      setForm({ title: "", recommendation: "", rationale: "", project_id: "", supersedes_id: "", evidence_ids: [], result_ids: [] }); setOpen(false);
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Decision proposal failed"); }
    finally { setSaving(false); }
  }
  const exportRecord = (id: string) => {
    const record = records.decisions.find((item) => item.id === id); if (!record) return;
    const url = URL.createObjectURL(new Blob([JSON.stringify(record, null, 2)], { type: "application/json" }));
    const anchor = document.createElement("a"); anchor.href = url; anchor.download = `${record.ref || record.id}.json`; anchor.click(); URL.revokeObjectURL(url);
  };

  return <>
    <PageHeader eyebrow="Trust & Epistemics" title="Decisions" description="Create durable proposals with supporting result and evidence references. Only an authenticated user operation can adopt, reject, or supersede a decision." status={`${certificates.length} backend decisions`} actions={<Button onClick={() => setOpen((value) => !value)}><Plus size={14} />Propose decision</Button>} />
    <Notice error={decisionAction.error} />
    {open && <Card className="mb-4 border-accent-line"><CardHeader><div><CardTitle>New decision proposal</CardTitle><p className="mt-1 text-xs text-muted">Saving creates a proposed record. It does not adopt the recommendation.</p></div><button onClick={() => setOpen(false)} aria-label="Close decision form"><X size={16} /></button></CardHeader><CardContent><form onSubmit={submit} className="space-y-4">
      {error && <p role="alert" className="rounded border border-bad-line bg-bad-soft p-3 text-xs text-bad">{error}</p>}
      <div className="grid gap-3 md:grid-cols-2"><Field label="Title" value={form.title} onChange={(value) => setForm({ ...form, title: value })} /><Field label="Project ID or reference (optional)" value={form.project_id} disabled={!!form.supersedes_id} onChange={(value) => setForm({ ...form, project_id: value })} /></div>
      <TextField label="Recommendation" value={form.recommendation} onChange={(value) => setForm({ ...form, recommendation: value })} /><TextField label="Rationale" value={form.rationale} onChange={(value) => setForm({ ...form, rationale: value })} />
      <label className="block text-xs font-semibold">Revision of accepted decision <span className="font-normal text-faint">optional</span><select value={form.supersedes_id} onChange={(event) => setForm({ ...form, supersedes_id: event.target.value })} className="mt-1 h-10 w-full rounded border bg-surface px-3 text-sm"><option value="">New decision</option>{records.decisions.filter((item) => item.status === "accepted").map((item) => <option key={item.id} value={item.id}>{item.ref} · {item.title}</option>)}</select></label>
      <div className="grid gap-4 lg:grid-cols-2"><ReferencePicker title="Supporting evidence" records={records.evidence.slice(0, 20).map((item) => [item.id, `${item.kind}: ${short(item.content, 80)}`])} selected={form.evidence_ids} onToggle={(id) => toggle("evidence_ids", id)} /><ReferencePicker title="Supporting results" records={records.results.slice(0, 20).map((item) => [item.id, short(item.report.summary, 90)])} selected={form.result_ids} onToggle={(id) => toggle("result_ids", id)} /></div>
      <div className="flex justify-end"><Button type="submit" disabled={saving || !form.title.trim() || !form.recommendation.trim() || !form.rationale.trim()}>{saving ? "Saving…" : "Save proposal"}</Button></div>
    </form></CardContent></Card>}
    {certificates.length === 0 && <Card><CardContent className="py-12 text-center"><Fingerprint className="mx-auto mb-3 text-faint" /><b>No decisions recorded</b><p className="mt-2 text-xs text-muted">Create a proposal and explicitly adopt it after reviewing its supporting records.</p></CardContent></Card>}
    <div className="space-y-4">{certificates.map((certificate) => {
      const record = records.decisions.find((item) => item.id === certificate.recordId);
      const revision = !!record?.supersedes_id;
      return <Card key={certificate.id}><CardHeader><div><div className="flex items-center gap-2"><CardTitle>{certificate.id}</CardTitle><Badge severity={certificate.status === "accepted" ? "safe" : certificate.status === "rejected" ? "critical" : certificate.status === "superseded" ? "inactive" : "warning"}>{certificate.status}</Badge></div><p className="mt-1 text-[10px] text-muted">{certificate.agent} · {certificate.mission} · {new Date(certificate.timestamp).toLocaleString("en-US")}</p></div><Fingerprint className="text-accent-text" /></CardHeader><CardContent><div className="grid gap-5 xl:grid-cols-[1.2fr_1fr_auto]"><div><small className="text-[9px] font-bold uppercase text-faint">Recommendation</small><h3 className="mt-1 font-semibold">{certificate.action}</h3><p className="mt-3 text-xs leading-5 text-ink-2">{record?.rationale || "No rationale returned in the summarized view."}</p></div><div className="grid grid-cols-2 gap-3 text-[10px]"><Record label="Evidence" value={String(record?.evidence_ids.length ?? 0)} /><Record label="Results" value={String(record?.result_ids.length ?? 0)} /><Record label="Project" value={record?.project_id ?? "Unscoped"} /><Record label="Run" value={record?.run_id ?? "User proposal"} /><Record label="Revision of" value={record?.supersedes_id ?? "—"} mono /><Record label="UI record digest" value={certificate.hash} mono /></div><div className="flex min-w-44 flex-col gap-2">{certificate.status === "proposed" && certificate.recordId && <><Button disabled={decisionAction.busy !== ""} onClick={() => void decisionAction.run(certificate.recordId!, () => decide(certificate.recordId!, revision ? "supersede" : "accept"))}><ShieldCheck size={13} />{revision ? "Adopt revision" : "Accept decision"}</Button><Button variant="danger" disabled={decisionAction.busy !== ""} onClick={() => void decisionAction.run(certificate.recordId!, () => decide(certificate.recordId!, "reject"))}><X size={13} />Reject decision</Button></>}<Link href={`/evidence${record?.evidence_ids[0] ? `?selected=${encodeURIComponent(record.evidence_ids[0])}` : ""}`} className="inline-flex h-8 items-center justify-center gap-2 rounded-md border text-xs font-semibold text-ink-2"><Link2 size={13} />Inspect evidence</Link>{record?.run_id && <Link href={`/replay?run=${record.run_id}`} className="inline-flex h-8 items-center justify-center rounded-md border text-xs font-semibold text-ink-2">Inspect run</Link>}<Button variant="outline" onClick={() => certificate.recordId && exportRecord(certificate.recordId)}><Download size={13} />Export JSON</Button></div></div></CardContent></Card>;
    })}</div>
  </>;
}

export function ProvenancePage() {
  const { snapshot } = useControlPlane();
  const records = snapshot.records ?? emptyRecords;
  const [selectedID, setSelectedID] = useState("");
  const evidence = records.evidence.find((item) => item.id === selectedID) ?? records.evidence[0];
  const result = records.results.find((item) => item.id === evidence?.result_id);
  const job = records.jobs.find((item) => item.id === result?.job_id);
  const run = records.runs.find((item) => item.id === job?.run_id);
  const session = records.sessions.find((item) => item.id === run?.session_id);
  const decisions = records.decisions.filter((item) => evidence && (item.evidence_ids.includes(evidence.id) || (result && item.result_ids.includes(result.id))));
  const stages = evidence ? [
    [evidence.kind === "supplied" ? "Supplied context" : "Model-authored statement", evidence.id, evidence.kind === "supplied" ? "Recorded as supplied material" : "Recorded as unverified model knowledge"],
    ["Specialist result", result?.id ?? "Missing", result?.report.summary ?? "No result relation"],
    ["Agent job", job?.ref ?? "Missing", job ? `${job.assigned_role} · ${job.objective}` : "No job relation"],
    ["Durable run", run?.id ?? "Missing", run?.message ?? "No run relation"],
    ["Session", session?.id ?? "Missing", session?.title || "Untitled session"],
    ["Decision use", decisions.map((item) => item.ref).join(", ") || "Not used", decisions.length ? `${decisions.length} linked decision(s)` : "No decision currently cites this record"],
  ] : [];
  return <>
    <PageHeader eyebrow="Trust & Epistemics" title="Context Provenance Explorer" description="Trace a persisted evidence record through its result, specialist job, durable run, session, and adopted or proposed decisions." status="Backend relationships" />
    <Card className="mb-4"><CardContent><label className="text-xs font-semibold">Evidence record<select value={evidence?.id ?? ""} onChange={(event) => setSelectedID(event.target.value)} className="ml-3 h-9 max-w-xl rounded border bg-surface px-3 text-xs"><option value="">Select evidence</option>{records.evidence.map((item) => <option key={item.id} value={item.id}>{item.kind} · {short(item.content, 70)}</option>)}</select></label></CardContent></Card>
    <Card><CardHeader><CardTitle>Where did this record come from?</CardTitle><Badge severity={evidence ? "safe" : "inactive"}>{evidence ? "Relations resolved" : "No evidence"}</Badge></CardHeader><CardContent>{stages.length === 0 ? <p className="py-16 text-center text-xs text-muted">No evidence records are available.</p> : <div className="mx-auto max-w-4xl">{stages.map(([title, id, detail], index) => <div key={String(title)} className="flex gap-5"><div className="flex flex-col items-center"><span className="grid size-9 place-items-center rounded-full border-2 border-accent-line bg-accent-soft text-accent-text"><Split size={15} /></span>{index < stages.length - 1 && <div className="h-16 w-px bg-accent-soft" />}</div><div className="flex-1 pb-5"><b>{title}</b><small className="block break-all font-mono text-[9px] text-faint">{id}</small><p className="mt-1 text-xs leading-5 text-ink-2">{detail}</p></div></div>)}</div>}</CardContent></Card>
  </>;
}

function Record({ label, value, mono = false }: { label: string; value: string; mono?: boolean }) { return <div><span className="block text-[9px] font-bold uppercase text-faint">{label}</span><b className={`mt-1 block break-all text-[10px] ${mono ? "font-mono" : ""}`}>{value}</b></div>; }
function List({ title, items }: { title: string; items: string[] }) { if (!items.length) return null; return <div className="mt-4"><b className="text-[10px] uppercase text-faint">{title}</b><ul className="mt-1 list-disc space-y-1 pl-5 text-xs text-ink-2">{items.map((item) => <li key={item}>{item}</li>)}</ul></div>; }
function Field({ label, value, onChange, disabled = false }: { label: string; value: string; onChange: (value: string) => void; disabled?: boolean }) { return <label className="text-xs font-semibold">{label}<input required={!label.includes("optional")} disabled={disabled} value={value} onChange={(event) => onChange(event.target.value)} className="mt-1 h-10 w-full rounded border px-3 text-sm disabled:bg-surface-3" /></label>; }
function TextField({ label, value, onChange }: { label: string; value: string; onChange: (value: string) => void }) { return <label className="block text-xs font-semibold">{label}<textarea required rows={3} value={value} onChange={(event) => onChange(event.target.value)} className="mt-1 w-full rounded border p-3 text-sm" /></label>; }
function ReferencePicker({ title, records, selected, onToggle }: { title: string; records: string[][]; selected: string[]; onToggle: (id: string) => void }) { return <fieldset className="rounded-lg border p-3"><legend className="px-1 text-xs font-semibold">{title}</legend><div className="max-h-44 space-y-2 overflow-y-auto">{records.length === 0 ? <p className="text-[10px] text-faint">No records available.</p> : records.map(([id, label]) => <label key={id} className="flex items-start gap-2 text-[10px]"><input type="checkbox" checked={selected.includes(id)} onChange={() => onToggle(id)} /><span><b className="font-mono">{id.slice(0, 10)}</b> · {label}</span></label>)}</div></fieldset>; }
