"use client";
import Link from "next/link";
import {useCallback,useEffect,useState} from "react";
import {CirclePause,ExternalLink,Play,RefreshCw,ShieldCheck,Square,Terminal} from "lucide-react";
import {Button} from "@/components/ui/button";
import {Notice,useAction,useResource} from "@/features/platform/shared";
import {sessionWorkerService} from "@/services/session-workers";
import type {SessionWorker,SessionWorkerAction} from "@/types/session-workers";
import {RuntimeFallbackPanel} from "./runtime-fallback-panel";

function WorkerCard({worker,admin,canWrite,control,busy,now}:{worker:SessionWorker;admin:boolean;canWrite:boolean;control:(worker:SessionWorker,action:SessionWorkerAction)=>void;busy:boolean;now:number|null}){
 const online=now!==null&&now-Date.parse(worker.last_seen)<45000;
 const effective=worker.requested_mode==="workspace-write"&&worker.allowed_mode==="workspace-write"?"Workspace edits":"Read only";
 return <article className="rounded-xl border bg-surface p-4" aria-label={`${worker.runtime} worker ${worker.name}`}>
  <div className="flex flex-wrap items-start justify-between gap-2"><div className="flex items-start gap-3"><Terminal size={19} className="mt-1 text-accent-text"/><div><h3 className="text-sm font-semibold">{worker.name}</h3><p className="mt-1 text-xs text-muted">{worker.runtime} · {worker.version}</p></div></div><span className={`rounded-full px-2 py-1 text-[10px] font-semibold ${online?"bg-good-soft text-good":"bg-surface-2 text-muted"}`}>{online?"Heartbeat current":"Offline / stale"}</span></div>
  {worker.project_id&&<Link href={`/projects/${worker.project_id}`} className="mt-3 inline-block text-xs text-accent-text underline">Open granted project →</Link>}
  <dl className="mt-4 grid grid-cols-2 gap-3 text-xs"><div><dt className="text-muted">Operator state</dt><dd className="mt-1 font-medium">{worker.desired_state}</dd></div><div><dt className="text-muted">Client reports</dt><dd className="mt-1 font-medium">{worker.observed_state.replaceAll("_"," ")}</dd></div><div><dt className="text-muted">Account alias</dt><dd className="mt-1 break-all">{worker.account_ref}</dd></div><div><dt className="text-muted">Effective tools</dt><dd className="mt-1">{effective}</dd></div><div><dt className="text-muted">Admitted tasks</dt><dd className="mt-1">{worker.tasks_started} / {worker.max_tasks}</dd></div><div><dt className="text-muted">Chunk limits</dt><dd className="mt-1">{worker.chunk_minutes} min · {worker.max_chunks} per task</dd></div></dl>
  <p className="mt-3 text-xs text-muted">{(worker.observed_tokens_total??0).toLocaleString("en-US")} observed tokens across {worker.observed_token_chunks??0} chunks · cash cost unreported</p>
  <p className="mt-3 text-[11px] text-muted">{worker.deadline_at?`Admission deadline: ${new Date(worker.deadline_at).toISOString().slice(0,19).replace("T"," ")} UTC`:`${worker.hours}-hour window starts with the first claim`}<br/>Last sync: {new Date(worker.last_seen).toISOString().slice(0,19).replace("T"," ")} UTC</p>
  {worker.current_task_id&&<Link href={`/alien-agents#task=${worker.current_task_id}`} className="mt-3 inline-flex items-center gap-1 text-xs text-accent-text underline"><ExternalLink size={12}/>Inspect current assignment and checkpoints</Link>}
  {worker.quota_blocked&&<p className="mt-3 rounded bg-warn-soft p-3 text-xs leading-5 text-warn">Shared account quota wait. {worker.quota_until?`Reported retry time: ${new Date(worker.quota_until).toISOString()}`:"Reset time is unknown. Inspect the official client's usage page before retrying."} Another session does not create a fresh allowance.</p>}
  {worker.waiting_reason&&<p className="mt-2 text-xs text-muted">Reason: {worker.waiting_reason.replaceAll("_"," ")}</p>}
  {canWrite&&<div className="mt-4 flex flex-wrap gap-2">{worker.desired_state!=="running"&&<Button disabled={busy} onClick={()=>control(worker,"resume")}><Play size={12}/>Enable worker</Button>}{worker.desired_state==="running"&&<Button variant="outline" disabled={busy} onClick={()=>control(worker,"pause")}><CirclePause size={12}/>Pause new chunks</Button>}{worker.desired_state!=="stopped"&&<Button variant="outline" disabled={busy} onClick={()=>control(worker,"stop")}><Square size={12}/>Stop worker</Button>}{(worker.quota_blocked||["blocked","needs_sign_in","interrupted"].includes(worker.observed_state))&&<Button variant="outline" disabled={busy} onClick={()=>control(worker,"retry")}><RefreshCw size={12}/>Retry after fixing</Button>}</div>}
  {admin&&worker.requested_mode==="workspace-write"&&<Button className="mt-2" variant="ghost" disabled={busy} onClick={()=>control(worker,worker.allowed_mode==="workspace-write"?"read-only":"allow-edits")}><ShieldCheck size={12}/>{worker.allowed_mode==="workspace-write"?"Restrict to read only":"Allow workspace edits"}</Button>}
  <p className="mt-3 break-all font-mono text-[10px] text-faint">Worker {worker.id} · workspace {worker.workspace_ref.slice(0,16)} · policy {worker.policy_version}</p>
 </article>;
}
export function SessionWorkersPanel({admin,canWrite}:{admin:boolean;canWrite:boolean}){
 const load=useCallback(()=>sessionWorkerService.list(),[]);const resource=useResource(load,5000);const action=useAction(resource.reload);const [now,setNow]=useState<number|null>(null);
 useEffect(()=>{const frame=requestAnimationFrame(()=>setNow(Date.now()));const timer=setInterval(()=>setNow(Date.now()),5000);return()=>{cancelAnimationFrame(frame);clearInterval(timer);};},[]);
 const control=(worker:SessionWorker,command:SessionWorkerAction)=>{
  if(command==="allow-edits"&&!window.confirm("Allow this locally configured worker to edit its selected workspace? This does not grant deployment, trading or Rori approval authority."))return;
  if(command==="stop"&&!window.confirm("Stop this worker and interrupt its current local chunk? The supervisor will preserve a checkpoint where its lease remains valid."))return;
  void action.run(`${worker.id}/${command}`,()=>sessionWorkerService.control(worker.id,command),"Worker instruction saved. Connected clients poll approximately every ten seconds.");
 };
 return <section aria-label="Local session workers" className="mb-6 rounded-xl border bg-surface-2 p-4 sm:p-5">
  <div className="mb-3 flex flex-wrap items-start justify-between gap-3"><div><h2 className="flex items-center gap-2 text-base font-semibold"><Terminal size={18}/>Local session workers</h2><p className="mt-2 max-w-3xl text-xs leading-5 text-muted">Codex, Claude Code and Gemini CLI use local sign-in and assigned Alien work. The supervisor saves context and controls chunks; provider allowance and extra-credit settings remain with your account. Native API queues stay separate.</p></div><Link href="/docs/alien-agents#session-workers" className="text-xs font-semibold text-accent-text underline">Setup and operation guide</Link></div>
  <Notice error={resource.error||action.error} notice={action.notice}/>
  <details className="mb-4 rounded-lg border bg-surface p-3"><summary className="cursor-pointer text-xs font-semibold">Connect a computer — Codex, Claude Code or Gemini</summary><ol className="mt-3 list-decimal space-y-2 pl-5 text-xs leading-6 text-muted"><li>Install the official CLI and sign in locally: <code>codex login</code>, <code>claude auth login</code>, or <code>gemini</code> → Sign in with Google.</li><li>Register a guest below with provider <code>openai</code>, <code>anthropic</code>, or <code>google-gemini</code>, grant exactly one project for its selected workspace and issue a scoped Alien token. Store it in a private file.</li><li>Build the supervisor with <code>go build -o bin/rori-connector ./cmd/rori-connector</code>, then run <code>bin/rori-connector doctor</code>.</li><li>Follow the guide to create a local configuration with runtime, workspace, token file and finite policy. Start <code>bin/rori-connector run --config /absolute/path/worker.json</code>.</li><li>The worker appears here paused. Inspect its mode, enable it, then assign small tasks. No browser password, session cookie or provider token is uploaded.</li></ol></details>
  {!resource.data&&<p role="status" className="p-4 text-sm text-muted">Loading registered workers…</p>}{resource.data?.length===0&&<p className="rounded-lg border border-dashed p-5 text-sm text-muted">No local workers connected. A registered guest alone does not launch a CLI. Complete the local setup to send its first heartbeat.</p>}
  <div className="grid gap-4 xl:grid-cols-2">{resource.data?.map(worker=><WorkerCard key={worker.id} worker={worker} admin={admin} canWrite={canWrite} control={control} busy={!!action.busy} now={now}/>)}</div>
  {resource.data&&<RuntimeFallbackPanel workers={resource.data} admin={admin}/>}
 </section>;
}
