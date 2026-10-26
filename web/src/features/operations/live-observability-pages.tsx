"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { Activity, CheckCircle2, Fingerprint, RadioTower, Search, ShieldCheck, TriangleAlert } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { MetricCard } from "@/components/ui/metric-card";
import { useControlPlane } from "@/hooks/use-control-plane";
import type { BackendEventRecord, ControlPlaneSnapshot } from "@/types/control-plane";

const emptyRecords: ControlPlaneSnapshot["records"] = { projects: [], objectives: [], sessions: [], runs: [], jobs: [], results: [], evidence: [], artifacts: [], decisions: [], events: [], deviceReceipts: [] };
const eventTone = (outcome: string) => outcome === "failed" ? "critical" : outcome === "canceled" ? "elevated" : outcome === "requested" ? "warning" : "safe";

function useRequestedRun(records: ControlPlaneSnapshot["records"]) {
  const [runID, setRunID] = useState("");
  useEffect(() => {
    const frame = requestAnimationFrame(() => {
      const requested = new URLSearchParams(window.location.search).get("run");
      if (requested) setRunID(requested);
    });
    return () => cancelAnimationFrame(frame);
  }, []);
  const selected = records.runs.find((run) => run.id === runID) ?? records.runs[0];
  return { selected, setRunID };
}

export function TracesPage() {
  const { snapshot } = useControlPlane();
  const records = snapshot.records ?? emptyRecords;
  const { selected: run, setRunID } = useRequestedRun(records);
  const events = records.events.filter((event) => event.run_id === run?.id).sort((a, b) => (a.seq ?? 0) - (b.seq ?? 0));
  const [selectedEvent, setSelectedEvent] = useState<number | null>(null);
  const inspected = events.find((event) => event.id === selectedEvent) ?? events[0];
  const started = events[0] ? Date.parse(events[0].created_at) : 0;
  const ended = events.at(-1) ? Date.parse(events.at(-1)!.created_at) : started;
  const duration = Math.max(0, ended - started);

  return <>
    <PageHeader eyebrow="Observability" title="Durable Execution Traces" description="Reconstruct workflow causality from ordered append-only run events. Span timing and OpenTelemetry ingestion are not yet implemented." status={snapshot.source === "live" ? "Backend event trace" : "Demo fallback"} />
    <Card className="mb-4"><CardContent><label className="text-xs font-semibold">Run<select value={run?.id ?? ""} onChange={(event) => setRunID(event.target.value)} className="ml-3 h-9 max-w-3xl rounded border bg-surface px-3 text-xs"><option value="">Select a run</option>{records.runs.map((item) => <option key={item.id} value={item.id}>{item.status} · {item.message.slice(0, 90)}</option>)}</select></label></CardContent></Card>
    {!run ? <Card><CardContent className="py-20 text-center text-xs text-muted">No durable runs are available.</CardContent></Card> : <div className="grid gap-4 xl:grid-cols-[1.4fr_.6fr]">
      <Card><CardHeader><div><CardTitle>{run.message}</CardTitle><p className="mt-1 font-mono text-[9px] text-faint">{run.workflow_id}</p></div><Badge severity={run.status === "completed" ? "safe" : run.status === "failed" ? "critical" : "warning"}>{events.length} events · {(duration / 1000).toFixed(1)}s observed</Badge></CardHeader><CardContent>
        {events.length === 0 ? <p className="py-16 text-center text-xs text-muted">No events are available for this run.</p> : <div className="space-y-1">{events.map((event, index) => {
          const offset = Date.parse(event.created_at) - started;
          return <button key={event.id} onClick={() => setSelectedEvent(event.id)} className={`grid w-full grid-cols-[54px_90px_1fr_auto] items-center gap-3 rounded-md p-2 text-left ${inspected?.id === event.id ? "bg-accent-soft" : "hover:bg-surface-2"}`}><span className="font-mono text-[9px] text-faint">#{event.seq ?? index + 1}</span><span className="font-mono text-[9px] text-muted">+{offset}ms</span><span><b className="block text-xs">{event.type}</b><small className="font-mono text-[9px] text-faint">{event.actor} → {event.record_id}</small></span><Badge severity={eventTone(event.outcome)}>{event.outcome}</Badge></button>;
        })}</div>}
      </CardContent></Card>
      <Card><CardHeader><CardTitle>Event inspector</CardTitle><RadioTower size={16} /></CardHeader><CardContent>{inspected ? <><b className="text-sm">{inspected.type}</b><div className="mt-4 space-y-3"><Value label="Event ID" value={String(inspected.id)} /><Value label="Run sequence" value={String(inspected.seq ?? "global")} /><Value label="Actor" value={inspected.actor} /><Value label="Affected record" value={inspected.record_id} /><Value label="Outcome" value={inspected.outcome} /><Value label="Timestamp" value={new Date(inspected.created_at).toLocaleString("en-US")} /></div><details className="mt-4 rounded border p-3"><summary className="cursor-pointer text-xs font-semibold">Event data</summary><pre className="mt-2 overflow-auto whitespace-pre-wrap text-[10px]">{JSON.stringify(inspected.data, null, 2)}</pre></details></> : <p className="text-xs text-muted">Select an event.</p>}</CardContent></Card>
    </div>}
  </>;
}

export function ReplayPage() {
  const { snapshot } = useControlPlane();
  const records = snapshot.records ?? emptyRecords;
  const { selected: run, setRunID } = useRequestedRun(records);
  const jobs = records.jobs.filter((job) => job.run_id === run?.id);
  const events = records.events.filter((event) => event.run_id === run?.id).sort((a, b) => (a.seq ?? 0) - (b.seq ?? 0));
  const artifacts = records.artifacts.filter((artifact) => artifact.run_id === run?.id);

  return <>
    <PageHeader eyebrow="Observability" title="Agent Black Box / Replay" description="Reconstruct an actual run from its saved input, jobs, ordered events, artifacts, and terminal result. Counterfactual execution remains planned." status="Read-only reconstruction" />
    <Card className="mb-4"><CardContent><label className="text-xs font-semibold">Run<select value={run?.id ?? ""} onChange={(event) => setRunID(event.target.value)} className="ml-3 h-9 max-w-3xl rounded border bg-surface px-3 text-xs"><option value="">Select a run</option>{records.runs.map((item) => <option key={item.id} value={item.id}>{item.status} · {item.message.slice(0, 90)}</option>)}</select></label></CardContent></Card>
    {!run ? <Card><CardContent className="py-20 text-center text-xs text-muted">No run is available to reconstruct.</CardContent></Card> : <div className="grid gap-4 xl:grid-cols-[.75fr_1.25fr]">
      <div className="space-y-4"><Card><CardHeader><CardTitle>Run input</CardTitle><Badge severity={run.status === "completed" ? "safe" : run.status === "failed" ? "critical" : "warning"}>{run.status}</Badge></CardHeader><CardContent><p className="whitespace-pre-wrap text-xs leading-6">{run.message}</p><div className="mt-4 space-y-2"><Value label="Run ID" value={run.id} /><Value label="Session" value={run.session_id} /><Value label="Workflow" value={run.workflow_id} /><Value label="Project" value={run.project_id ?? "Unscoped"} /></div></CardContent></Card>
        <Card><CardHeader><CardTitle>Counterfactual replay</CardTitle><Badge severity="inactive">Planned</Badge></CardHeader><CardContent><p className="text-xs leading-5 text-muted">The current backend can reconstruct committed records but cannot execute a run under alternate policies, models, network settings, or autonomy limits.</p><button disabled className="mt-4 h-9 w-full cursor-not-allowed rounded-md bg-surface-3 text-xs font-semibold text-muted">Simulation service required</button></CardContent></Card></div>
      <div className="space-y-4"><Card><CardHeader><CardTitle>Ordered execution</CardTitle><Badge severity="info">{events.length} durable events</Badge></CardHeader><CardContent>{events.map((event, index) => <div key={event.id} className="flex gap-4"><div className="flex flex-col items-center"><span className={`size-2.5 rounded-full ${event.outcome === "failed" ? "bg-bad-fill" : event.outcome === "requested" ? "bg-warn-fill" : "bg-accent-fill"}`} />{index < events.length - 1 && <div className="h-9 w-px bg-surface-3" />}</div><div className="pb-4"><span className="font-mono text-[9px] text-faint">{new Date(event.created_at).toISOString()}</span><b className="ml-3 text-xs">{event.type}</b><small className="mt-1 block font-mono text-[9px] text-muted">{event.actor} → {event.record_id} · {event.outcome}</small></div></div>)}</CardContent></Card>
        <div className="grid gap-4 md:grid-cols-2"><Card><CardHeader><CardTitle>Delegated jobs</CardTitle><Badge severity="info">{jobs.length}</Badge></CardHeader><CardContent className="space-y-2">{jobs.length === 0 ? <p className="text-xs text-muted">No specialist jobs.</p> : jobs.map((job) => <div key={job.id} className="rounded border p-3"><div className="flex gap-2"><b className="text-xs">{job.ref}</b><Badge className="ml-auto" severity={job.status === "completed" ? "safe" : job.status === "failed" ? "critical" : "warning"}>{job.status}</Badge></div><p className="mt-1 text-[10px] text-muted">{job.assigned_role} · {job.objective}</p></div>)}</CardContent></Card><Card><CardHeader><CardTitle>Saved artifacts</CardTitle><Badge severity="info">{artifacts.length}</Badge></CardHeader><CardContent className="space-y-2">{artifacts.map((artifact) => <div key={artifact.id} className="rounded border p-3"><b className="text-xs">{artifact.kind}</b><p className="mt-1 font-mono text-[9px] text-faint">{artifact.id}</p></div>)}</CardContent></Card></div>
        {(run.answer || run.error) && <Card><CardHeader><CardTitle>{run.error ? "Terminal error" : "Durable answer"}</CardTitle></CardHeader><CardContent><p className={`whitespace-pre-wrap text-xs leading-6 ${run.error ? "text-bad" : "text-ink-2"}`}>{run.error || run.answer}</p></CardContent></Card>}
      </div>
    </div>}
  </>;
}

export function AuditPage() {
  const { snapshot } = useControlPlane();
  const records = snapshot.records ?? emptyRecords;
  const [query, setQuery] = useState("");
  const visible = useMemo(() => records.events.filter((event) => `${event.type} ${event.actor} ${event.record_id} ${event.run_id ?? ""}`.toLowerCase().includes(query.toLowerCase())), [records.events, query]);
  return <>
    <PageHeader eyebrow="Observability" title="Audit Events & Signed Device Receipts" description="Review append-only application events and cryptographically signed receipts returned by registered computers. Generic hash-chained action certificates remain planned." status="Backend records" />
    <div className="mb-4 grid gap-3 md:grid-cols-4"><MetricCard label="Audit events loaded" value={records.events.length} icon={Activity} /><MetricCard label="Signed device receipts" value={records.deviceReceipts.length} icon={Fingerprint} severity="safe" /><MetricCard label="Failed outcomes" value={records.events.filter((item) => item.outcome === "failed").length} icon={TriangleAlert} severity="critical" /><MetricCard label="Successful outcomes" value={records.events.filter((item) => item.outcome === "succeeded").length} icon={CheckCircle2} severity="safe" /></div>
    <div className="grid gap-4 xl:grid-cols-[1.2fr_.8fr]"><Card><CardHeader><div><CardTitle>Append-only event log</CardTitle><p className="mt-1 text-[10px] text-muted">Application credentials cannot update or delete these rows.</p></div><div className="relative"><Search size={13} className="absolute left-3 top-2.5 text-faint" /><input aria-label="Search audit events" value={query} onChange={(event) => setQuery(event.target.value)} className="h-8 rounded border pl-8 pr-3 text-xs" placeholder="Search events…" /></div></CardHeader><div className="max-h-[720px] divide-y overflow-y-auto">{visible.map((event) => <AuditEvent key={event.id} event={event} />)}</div></Card>
      <Card><CardHeader><CardTitle>Signed device receipts</CardTitle><ShieldCheck size={17} className="text-ok" /></CardHeader><div className="divide-y">{records.deviceReceipts.length === 0 ? <p className="p-8 text-center text-xs text-muted">No computer agent has returned a signed receipt.</p> : records.deviceReceipts.map((receipt) => <div key={receipt.id} className="p-4"><div className="flex items-center gap-2"><b className="font-mono text-xs">{receipt.id}</b><Badge className="ml-auto" severity="safe">Signed</Badge></div><div className="mt-3 space-y-2"><Value label="Device" value={receipt.device_id} /><Value label="Job" value={receipt.job_id} /><Value label="Payload hash" value={receipt.payload_hash} /><Value label="Key fingerprint" value={receipt.key_fingerprint} /></div><details className="mt-3 rounded border p-2"><summary className="cursor-pointer text-[10px] font-semibold">Verified payload</summary><pre className="mt-2 overflow-auto whitespace-pre-wrap text-[9px]">{JSON.stringify(receipt.payload, null, 2)}</pre></details></div>)}</div></Card></div>
  </>;
}

export function ReputationPage() {
  const { snapshot } = useControlPlane();
  const records = snapshot.records ?? emptyRecords;
  const completedRuns = records.runs.filter((run) => run.status === "completed").length;
  const terminalRuns = records.runs.filter((run) => ["completed", "failed", "canceled"].includes(run.status)).length;
  const successRate = terminalRuns ? Math.round((completedRuns / terminalRuns) * 100) : 0;
  const failedEvents = records.events.filter((event) => event.outcome === "failed").length;
  return <>
    <PageHeader eyebrow="Observability" title="Execution Reliability" description="Backend-derived execution history. A durable cross-version reputation model and behavioral scoring service remain planned." status="Derived from durable records" />
    <div className="grid gap-3 md:grid-cols-4"><MetricCard label="Completed runs" value={completedRuns} icon={CheckCircle2} severity="safe" /><MetricCard label="Terminal success rate" value={`${successRate}%`} icon={ShieldCheck} severity={successRate >= 90 ? "safe" : "warning"} /><MetricCard label="Completed specialist jobs" value={records.jobs.filter((job) => job.status === "completed").length} icon={Activity} /><MetricCard label="Failed audit outcomes" value={failedEvents} icon={TriangleAlert} severity={failedEvents ? "critical" : "safe"} /></div>
    <Card className="mt-4"><CardHeader><CardTitle>What this score means</CardTitle><Badge severity="warning">Reputation service planned</Badge></CardHeader><CardContent><p className="text-xs leading-6 text-ink-2">These metrics count persisted run, job, result, evidence, and event records. They do not yet establish identity continuity, normalize task difficulty, decay old behavior, or distinguish provider failure from agent behavior, so the console does not present them as a trust score.</p><div className="mt-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">{[["Results", records.results.length], ["Evidence", records.evidence.length], ["Artifacts", records.artifacts.length], ["Signed receipts", records.deviceReceipts.length]].map(([label, value]) => <div key={String(label)} className="rounded border bg-surface-2 p-4"><b className="block text-xl">{value}</b><small className="text-[9px] uppercase text-faint">{label}</small></div>)}</div></CardContent></Card>
  </>;
}

function Value({ label, value }: { label: string; value: string }) { return <div><span className="block text-[9px] font-bold uppercase text-faint">{label}</span><b className="block break-all font-mono text-[10px] text-ink-2">{value}</b></div>; }
function AuditEvent({ event }: { event: BackendEventRecord }) { return <div className="grid gap-3 p-4 md:grid-cols-[70px_1fr_1fr_auto]"><span className="font-mono text-[10px] text-faint">#{event.id}</span><div><b className="block text-xs">{event.type}</b><small className="font-mono text-[9px] text-faint">{event.actor}</small></div><div><span className="block break-all text-[10px]">{event.record_id}</span>{event.run_id && <Link href={`/replay?run=${event.run_id}`} className="text-[9px] font-semibold text-accent-text">Open run</Link>}</div><Badge severity={eventTone(event.outcome)}>{event.outcome}</Badge></div>; }
