"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { FileText, RefreshCw, Rocket } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Button } from "@/components/ui/button";
import { CreateWorkButton } from "./create-work-dialog";
import { workService } from "@/services/work";
import type { WorkRecord } from "@/types/work";

export function WorkPage({ linkedWorkID = "" }: { linkedWorkID?: string }) {
  const observation = useRef(0);
  const invalidateObservation = useCallback(() => { observation.current++; }, []);
  const [records, setRecords] = useState<WorkRecord[]>([]);
  const [selected, setSelected] = useState<WorkRecord | null>(null);
  const [query, setQuery] = useState("");
  const [kind, setKind] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [launching, setLaunching] = useState(false);
  const [more, setMore] = useState(false);
  const [role, setRole] = useState("");
  const load = useCallback(async () => {
    const version = ++observation.current;
    setLoading(true); setError("");
    try {
      const next = await workService.list();
      if (version !== observation.current) return;
      setRecords(next); setMore(next.length === 100);
      const id = new URLSearchParams(window.location.search).get("selected");
      if (id) {
        setSelected((old) => old?.id === id ? old : null);
        const record = await workService.get(id);
        if (version === observation.current) setSelected(record);
      } else setSelected((old) => next.find((r) => r.id === old?.id) ?? next[0] ?? null);
    } catch (e) { if (version === observation.current) setError(e instanceof Error ? e.message : "Could not load work"); }
    finally { if (version === observation.current) setLoading(false); }
  }, []);
  useEffect(() => { const frame = requestAnimationFrame(() => { void load(); }); return () => { cancelAnimationFrame(frame); invalidateObservation(); }; }, [load, linkedWorkID, invalidateObservation]);
  useEffect(() => { fetch("/api/auth/me").then((r) => r.json()).then((user) => setRole(user.role ?? "")).catch(() => undefined); }, []);
  useEffect(() => {
    if (!selected?.run_id || ["completed", "failed", "canceled"].includes(selected.status)) return;
    const id = selected.id;
    const timer = setInterval(() => { workService.get(id).then((record) => { setSelected((old) => old?.id === id ? record : old); setRecords((old) => old.map((r) => r.id === id ? record : r)); }).catch(() => undefined); }, 1000);
    return () => clearInterval(timer);
  }, [selected?.id, selected?.run_id, selected?.status]);
  const choose = (record: WorkRecord) => { observation.current++; setLoading(false); setSelected(record); window.history.replaceState(null, "", `/work?selected=${record.id}`); };
  const saved = (record: WorkRecord) => { setRecords((old) => [record, ...old]); choose(record); };
  const launch = async () => {
    if (!selected) return;
    setLaunching(true); setError("");
    try { const run = await workService.launch(selected.id); const next = { ...selected, run_id: run.id, status: run.status }; choose(next); setRecords((old) => old.map((r) => r.id === next.id ? next : r)); }
    catch (e) { setError(e instanceof Error ? e.message : "Could not launch work"); }
    finally { setLaunching(false); }
  };
  const canWrite = role === "admin" || role === "operator";
  const visible = records.filter((r) => (!kind || r.kind === kind) && `${r.ref} ${r.title}`.toLowerCase().includes(query.toLowerCase()));
  return <>
    <PageHeader eyebrow="Control" title="Work inbox" description="Saved projects, tasks, subtasks and supporting inputs. Review a brief before starting a durable mission." status="Backend records" actions={canWrite ? <CreateWorkButton onSaved={saved} /> : undefined} />
    {error && <div role="alert" className="mb-4 rounded border border-bad-line bg-bad-soft p-3 text-sm text-bad">{error}</div>}
    <div className="mb-4 flex flex-wrap items-center gap-2"><input aria-label="Search work" placeholder="Search title or reference…" className="h-9 min-w-48 flex-1 rounded border bg-surface px-3 text-sm" value={query} onChange={(e) => setQuery(e.target.value)} /><select aria-label="Work type filter" className="h-9 rounded border bg-surface px-3 text-xs" value={kind} onChange={(e) => setKind(e.target.value)}><option value="">All work types</option>{["project", "task", "subtask", "input"].map((type) => <option key={type} value={type}>{type}</option>)}</select><Button variant="outline" disabled={loading} onClick={() => void load()}><RefreshCw size={13} />Refresh</Button><Link href="/execution-queues" className="px-2 text-xs font-semibold text-accent-text underline">Task chunks & time windows</Link><Link href="/docs/work-intake" className="px-2 text-xs text-accent-text underline">How to write a brief</Link></div>
    <div className="grid gap-4 xl:grid-cols-[.8fr_1.2fr]"><section aria-label="Saved work" className="overflow-hidden rounded-lg border bg-surface"><div className="border-b px-4 py-3 text-xs font-semibold">Saved work · {records.length} loaded</div>{loading && <p role="status" className="p-5 text-sm text-muted">Loading work…</p>}{!loading && visible.length === 0 && <div className="p-8 text-center"><FileText className="mx-auto mb-3 text-faint" /><h2 className="font-semibold">{records.length ? "No matching work" : "Start with a clear outcome"}</h2><p className="mt-2 text-xs leading-5 text-muted">Create a project for a shared goal, add source inputs, then define a task. Nothing runs until you select Launch task.</p></div>}{visible.map((record) => <button key={record.id} onClick={() => choose(record)} aria-pressed={selected?.id === record.id} className={`block w-full border-b p-4 text-left ${selected?.id === record.id ? "bg-accent-soft" : "hover:bg-surface-2"}`}><span className="flex justify-between text-[10px] uppercase text-muted"><span>{record.ref} · {record.kind}</span><span className={record.status === "failed" ? "text-bad" : "text-accent-text"}>{record.status}</span></span><b className="mt-1 block text-sm">{record.title}</b><span className="mt-1 block text-[11px] text-muted">{record.brief.priority} priority · {record.brief.sensitivity}{record.parent_id && " · linked subtask"}</span></button>)}{more && <Button className="m-4" variant="outline" disabled={loading} onClick={async () => { setLoading(true); try { const next = await workService.list(records.length); setRecords((old) => [...old, ...next]); setMore(next.length === 100); } catch (e) { setError(String(e)); } finally { setLoading(false); } }}>Load more</Button>}</section>
      {selected && <section aria-label="Work details" className="min-w-0 rounded-lg border bg-surface p-5"><div className="mb-5 flex flex-wrap items-center gap-3"><div className="mr-auto"><p className="text-[10px] uppercase text-muted">{selected.ref} · {selected.kind} · {selected.status}</p><h2 className="mt-1 text-lg font-semibold">{selected.title}</h2></div>{selected.kind === "task" && canWrite && <CreateWorkButton kind="subtask" parent={selected} label="Add subtask" onSaved={saved} />}</div>
        <div className="mb-5 rounded-lg border bg-surface-2 p-3 text-xs leading-6"><p>Saved by {selected.created_by} · {new Date(selected.created_at).toISOString().slice(0, 16).replace("T", " ")} UTC</p>{selected.project_id && <p>Project: <Link href="/projects" className="text-accent-text underline">{selected.project_id}</Link></p>}{selected.parent_id && <p>Parent: <button className="text-accent-text underline" onClick={() => void workService.get(selected.parent_id!).then(choose).catch((e) => setError(String(e)))}>{selected.parent_id}</button></p>}<p>Saved briefs are immutable. Create a new record to revise the work.</p></div>
        <dl className="space-y-4">{Object.entries(selected.brief).filter(([, value]) => Array.isArray(value) ? value.length : value).map(([key, value]) => <div key={key}><dt className="text-[10px] font-semibold uppercase tracking-wide text-muted">{key.replaceAll("_", " ")}</dt><dd className="mt-1 whitespace-pre-wrap break-words text-xs leading-6">{Array.isArray(value) ? value.join("\n") : value}</dd></div>)}</dl>
        <details className="mt-6 rounded border p-3"><summary className="cursor-pointer text-xs font-semibold">Exact assembled brief & linked context</summary><p className="mt-2 text-xs text-muted">This frozen snapshot is sent as the user request. The configured agent instructions, tools and permissions still apply.</p><pre className="mt-3 max-h-96 overflow-auto whitespace-pre-wrap break-words text-[11px] leading-5">{selected.prompt}</pre></details>
        {(selected.kind === "task" || selected.kind === "subtask") && <div className="mt-5 rounded-lg border border-accent-line bg-accent-soft p-4">{selected.run_id ? <><b className="text-xs">Mission {selected.status}</b><p className="my-2 break-all font-mono text-[10px]">{selected.run_id}</p><Link href={`/missions?run=${selected.run_id}`} className="text-xs font-semibold text-accent-text underline">Open mission and result →</Link></> : <><h3 className="text-sm font-semibold">Ready to execute this brief?</h3><p className="my-2 text-xs leading-5 text-ink-2">Launch uses the configured model and may incur provider costs. Specialist work receives critic review. Existing tool permissions and finite execution limits apply. Subtasks execute independently; they do not automatically complete their parent.</p>{canWrite && <Button disabled={launching} onClick={() => void launch()}><Rocket size={14} />{launching ? "Launching…" : "Launch task"}</Button>}</>}</div>}
        {selected.kind === "input" && <p className="mt-5 rounded border border-warn-line bg-warn-soft p-3 text-xs leading-5">Saved as unverified supplied material. Select this input when creating a task in the same project. It will not be inserted into running or previously saved tasks.</p>}
      </section>}
    </div>
  </>;
}
