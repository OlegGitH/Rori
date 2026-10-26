"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { Clock3, Layers, Pause, Play, ShieldCheck, Square, XCircle } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Button } from "@/components/ui/button";
import { executionBatchService } from "@/services/execution-batches";
import type { BatchAction, BatchCandidate, ExecutionBatch } from "@/types/execution-batches";
import { batchProgress, windowRemaining } from "./execution-batch-model";

export function ExecutionBatchesPage() {
 const [batches,setBatches] = useState<ExecutionBatch[]>([]);
 const [candidates,setCandidates] = useState<BatchCandidate[]>([]);
 const [selected,setSelected] = useState<string[]>([]);
 const [title,setTitle] = useState("Focused work session");
 const [mode,setMode] = useState<"chunk"|"window">("chunk");
 const [hours,setHours] = useState(1);
 const [concurrency,setConcurrency] = useState(1);
 const [pauseOnFailure,setPauseOnFailure] = useState(true);
 const [project,setProject] = useState("");
 const [error,setError] = useState("");
 const [busy,setBusy] = useState(false);
 const [loaded,setLoaded] = useState(false);
 const [canExecute,setCanExecute] = useState(false);
 const [now,setNow] = useState<number|null>(null);
 const createKey = useRef<string|null>(null);
 const load = useCallback(async () => {
  try {const [records,eligible] = await Promise.all([executionBatchService.list(),executionBatchService.eligible()]);setBatches(records);setCandidates(eligible);setLoaded(true);} catch(e) {setError(e instanceof Error?e.message:"Cannot load execution queues");}
 },[]);
 useEffect(() => {const frame=requestAnimationFrame(()=>{void load();setNow(Date.now());});const timer=setInterval(()=>{void load();setNow(Date.now());},10000);return()=>{cancelAnimationFrame(frame);clearInterval(timer);};},[load]);
 useEffect(()=>{void fetch("/api/auth/me").then(r=>r.json()).then(user=>setCanExecute((user.role==="admin"||user.role==="operator")&&(!user.permissions||user.permissions.includes("execute")))).catch(()=>setCanExecute(false));},[]);
 async function create() {
  setBusy(true);setError("");createKey.current??=crypto.randomUUID();
  try {await executionBatchService.create({title,mode,hours:mode==="window"?hours:0,concurrency,pause_on_failure:pauseOnFailure,work_ids:selected},createKey.current);setSelected([]);createKey.current=null;await load();}
  catch(e){setError(e instanceof Error?e.message:"Cannot save queue");}finally{setBusy(false);}
 }
 async function control(batch: ExecutionBatch, action: BatchAction) {
  if(action==="cancel-active"&&!window.confirm("Stop this queue and request cancellation of all its active runs? Saved checkpoints and history remain."))return;
  setBusy(true);setError("");try{await executionBatchService.control(batch.id,action);await load();}catch(e){setError(e instanceof Error?e.message:"Control failed");}finally{setBusy(false);}
 }
 const projects = [...new Map(candidates.map(c=>[c.project_id??"none",c.project_title])).entries()];
 return <>
  <PageHeader eyebrow="Control · Projects & work" title="Execution queues" description="Run saved briefs through native API workflows, in finite chunks or 1–7 hour admission windows. Close the browser while Rori keeps the checkpoints." status="Persistent controls" actions={<Link href="/docs/execution-queues" className="text-sm text-accent-text underline">How queues work</Link>} />
  <p className="mb-4 rounded-lg border bg-surface-2 p-3 text-xs leading-5">Current lane: <b>native API execution</b>. Signed-in Codex / Claude Code / Gemini workers use the <Link href="/docs/subscription-workers" className="text-accent-text underline">separate Alien session-worker lane</Link>; this queue does not spend your subscription allowance.</p>
  <div className="mb-5 grid gap-3 sm:grid-cols-3">{[{icon:Layers,title:"Explicit task selection",text:"Saved tasks only. Inputs, launched work and existing Alien handoffs are excluded."},{icon:Clock3,title:"Time limits govern starts",text:"The clock keeps running during pauses and provider waits. Active tasks may finish after expiry."},{icon:ShieldCheck,title:"Existing authority stays binding",text:"Native tool approvals, provider retry limits and organization/run budgets still apply."}].map(({icon:Icon,title:label,text})=><div key={label} className="rounded-xl border bg-surface p-4"><Icon size={18} className="mb-2 text-accent-text"/><h2 className="text-sm font-semibold">{label}</h2><p className="mt-2 text-xs leading-5 text-muted">{text}</p></div>)}</div>
  {error&&<div role="alert" className="mb-4 rounded border border-bad-line bg-bad-soft p-3 text-sm text-bad">{error}</div>}
  <div className="grid items-start gap-5 xl:grid-cols-[minmax(280px,.8fr)_minmax(0,1.2fr)]">
   <section className="rounded-xl border bg-surface p-5" aria-label="Queue policy"><h2 className="text-base font-semibold">Create a controlled queue</h2><p className="my-2 text-xs leading-5 text-muted">Save paused, inspect the selected work, then explicitly start. Each selected brief runs independently; a completed run can still contain unresolved review findings.</p>
    <label className="my-4 block text-xs font-semibold">Queue name<input value={title} onChange={e=>{setTitle(e.target.value);createKey.current=null;}} maxLength={160} className="mt-2 h-10 w-full rounded border bg-surface px-3 font-normal"/></label>
    <div className="grid gap-3 sm:grid-cols-2"><label className="text-xs font-semibold">Policy<select aria-label="Policy" value={mode} onChange={e=>{setMode(e.target.value as "chunk"|"window");createKey.current=null;}} className="mt-2 h-10 w-full rounded border bg-surface px-2"><option value="chunk">Task chunk</option><option value="window">Time window</option></select></label><label className="text-xs font-semibold">Concurrent runs<select aria-label="Concurrent runs" value={concurrency} onChange={e=>{setConcurrency(Number(e.target.value));createKey.current=null;}} className="mt-2 h-10 w-full rounded border bg-surface px-2">{[1,2,3].map(n=><option key={n} value={n}>{n}{n===1?" · recommended":""}</option>)}</select></label></div>
    {mode==="window"&&<label className="mt-4 block text-xs font-semibold">Admission window<select aria-label="Admission window" value={hours} onChange={e=>{setHours(Number(e.target.value));createKey.current=null;}} className="mt-2 h-10 w-full rounded border bg-surface px-2">{[1,2,3,4,5,6,7].map(n=><option key={n} value={n}>{n} hour{n>1?"s":""}</option>)}</select></label>}
    <label className="my-4 flex gap-2 text-xs leading-5"><input type="checkbox" checked={pauseOnFailure} onChange={e=>{setPauseOnFailure(e.target.checked);createKey.current=null;}}/>Pause new admissions after a failed or canceled run</label>
    <label className="text-xs font-semibold">Project filter<select aria-label="Project filter" value={project} onChange={e=>setProject(e.target.value)} className="my-2 h-10 w-full rounded border bg-surface px-2"><option value="">All projects</option>{projects.map(([id,name])=><option key={id} value={id}>{name}</option>)}</select></label>
    <p className="mb-2 text-xs text-muted">{selected.length}/50 selected · click order defines execution order</p>
    <div className="max-h-80 overflow-auto rounded border">{candidates.filter(c=>!project||(c.project_id??"none")===project).map(c=><label key={c.id} className="flex cursor-pointer items-start gap-3 border-b p-3 text-xs hover:bg-surface-2"><input type="checkbox" aria-label={`Select ${c.ref}`} checked={selected.includes(c.id)} disabled={busy||!canExecute||selected.length>=50&&!selected.includes(c.id)} onChange={()=>{setSelected(old=>old.includes(c.id)?old.filter(id=>id!==c.id):[...old,c.id]);createKey.current=null;}}/><span><b>{selected.includes(c.id)?`${selected.indexOf(c.id)+1}. `:""}{c.ref} · {c.title}</b><span className="mt-1 block text-muted">{c.project_title}</span><Link href={`/work?selected=${c.id}`} className="text-accent-text underline">Inspect brief</Link></span></label>)}{loaded&&!candidates.length&&<p className="p-4 text-xs leading-5 text-muted">No eligible tasks. Create a task in the Work inbox. Existing runs and tasks covered by an Alien handoff are not queued again.</p>}{!loaded&&<p className="p-4 text-xs">Loading saved records…</p>}</div>
    <Button className="mt-4 w-full" disabled={!canExecute||busy||!selected.length||!title.trim()} onClick={()=>void create()}><Layers size={14}/>Save paused queue · {selected.length} tasks</Button><p className="mt-3 text-[11px] leading-5 text-muted">No automatic credit purchase or new permissions. Token/cost limits are inherited from organization settings per admitted run. External Alien coding agents still require a connected runtime. <Link href="/docs/subscription-workers" className="text-accent-text underline">Connect session workers</Link></p>
   </section>
   <section aria-label="Saved execution queues" className="space-y-4">{!loaded&&<p role="status" className="p-5 text-sm">Connecting to backend…</p>}{loaded&&!batches.length&&<div className="rounded-xl border bg-surface p-8 text-center"><Layers className="mx-auto mb-3 text-accent-text"/><h2 className="font-semibold">No execution queues yet</h2><p className="mt-2 text-sm text-muted">Select a small chunk first. Your queue will appear here with real run links and controls.</p></div>}{batches.map(batch=>{const p=batchProgress(batch);const open=batch.status==="running"||batch.status==="paused";return <article key={batch.id} className="rounded-xl border bg-surface p-5" aria-label={batch.title}>
    <div className="flex flex-wrap items-start justify-between gap-3"><div><p className="text-[10px] uppercase tracking-wide text-muted">{batch.mode==="window"?`${batch.hours}-hour window`:"Task chunk"} · up to {batch.concurrency} active</p><h2 className="mt-1 text-base font-semibold">{batch.title}</h2></div><span className={`rounded-full px-3 py-1 text-xs font-semibold ${batch.status==="running"?"bg-good-soft text-good":"bg-surface-2 text-ink-2"}`}>{batch.status}</span></div>
    <p className="mt-3 text-xs text-muted">{p.finished}/{batch.items.length} settled · {p.active} active · {p.pending} pending</p><progress aria-label={`${batch.title} progress`} value={p.percent} max={100} className="my-3 h-2 w-full accent-[var(--accent)]"/>
    <div className="flex flex-wrap gap-x-5 gap-y-2 text-xs"><span><Clock3 size={12} className="mr-1 inline"/>{batch.mode==="window"?(batch.deadline_at&&now!==null?windowRemaining(batch.deadline_at,now):"Clock starts when you start"):"Finite task count"}</span><span>{batch.recorded_tokens.toLocaleString("en-US")} recorded tokens</span><span>${batch.recorded_cost_usd.toFixed(4)} recorded cost{batch.unpriced_attempts>0?" · includes estimates/unpriced usage":""}</span></div>
    {batch.deadline_at&&<p className="mt-2 text-[11px] text-muted">Admission deadline: {new Date(batch.deadline_at).toISOString().slice(0,19).replace("T"," ")} UTC · pauses do not extend it</p>}{batch.last_error&&<p className="mt-3 rounded bg-warn-soft p-3 text-xs leading-5 text-warn">{batch.last_error}</p>}
    {canExecute&&<div className="my-4 flex flex-wrap gap-2">{batch.status==="paused"&&<Button disabled={busy} onClick={()=>void control(batch,batch.started_at?"resume":"start")}><Play size={13}/>{batch.started_at?"Resume":"Start queue"}</Button>}{batch.status==="running"&&<Button variant="outline" disabled={busy} onClick={()=>void control(batch,"pause")}><Pause size={13}/>Pause queue</Button>}{open&&<Button variant="outline" disabled={busy} onClick={()=>void control(batch,"stop")}><Square size={13}/>Stop new tasks</Button>}{p.active>0&&<Button variant="outline" disabled={busy} onClick={()=>void control(batch,"cancel-active")}><XCircle size={13}/>Cancel active runs</Button>}</div>}
    <ol className="mt-4 divide-y rounded border">{batch.items.map((item,i)=><li key={item.work_id} className="flex flex-wrap items-center justify-between gap-2 p-3 text-xs"><span className="min-w-0"><span className="mr-2 text-muted">{i+1}.</span><Link href={`/work?selected=${item.work_id}`} className="font-medium hover:underline">{item.ref} · {item.title}</Link></span>{item.run_id?<Link href={`/missions?run=${item.run_id}`} className="text-accent-text underline">{item.status} → run</Link>:<span className="text-muted">{open?"pending":"not started"}</span>}</li>)}</ol><p className="mt-3 break-all font-mono text-[10px] text-faint">Queue {batch.id}</p>
   </article>;})}</section>
  </div>
 </>;
}
