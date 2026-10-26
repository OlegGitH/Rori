"use client";
import {useCallback,useRef,useState} from "react";
import {GitBranch} from "lucide-react";
import {Button} from "@/components/ui/button";
import {Notice,useAction,useResource} from "@/features/platform/shared";
import {sessionWorkerService} from "@/services/session-workers";
import type {RuntimeFallback,RuntimeFallbackInput,SessionWorker} from "@/types/session-workers";

export function compatibleStandby(source:SessionWorker,target:SessionWorker){
 const edit=(w:SessionWorker)=>w.requested_mode==="workspace-write"&&w.allowed_mode==="workspace-write";
 return source.id!==target.id&&source.agent_id!==target.agent_id&&source.runtime!==target.runtime&&!!source.project_id&&source.project_id===target.project_id&&!!source.host_ref&&source.host_ref===target.host_ref&&source.workspace_ref===target.workspace_ref&&!!target.model&&(edit(source)||!edit(target));
}
function FallbackEditor({source,workers,policy,save,busy}:{source:SessionWorker;workers:SessionWorker[];policy?:RuntimeFallback;save:(id:string,input:RuntimeFallbackInput)=>void;busy:boolean}){
 const candidates=workers.filter(target=>compatibleStandby(source,target));
 const [target,setTarget]=useState(policy?.target_worker_id??"");
 const [hours,setHours]=useState(policy?.hours??1);
 const [transfers,setTransfers]=useState(policy?.max_transfers??3);
 const [crash,setCrash]=useState(policy?.on_worker_loss??false);
 const pending=useRef<{fingerprint:string;key:string}|null>(null);
 const submit=(enabled:boolean)=>{const proposal={target_worker_id:target,enabled,on_worker_loss:crash,hours,max_transfers:transfers,base_version:policy?.version??0};const fingerprint=JSON.stringify(proposal);if(pending.current?.fingerprint!==fingerprint)pending.current={fingerprint,key:crypto.randomUUID()};save(source.id,{...proposal,operation_key:pending.current.key});};
 return <article className="min-w-0 rounded-lg border bg-surface p-4" aria-label={`Fallback for ${source.name}`}>
  <h4 className="text-sm font-semibold">{source.name}</h4>
  {policy&&<p className="mt-2 text-xs text-muted">{policy.enabled?"Enabled":"Disabled"} · {policy.outcome.replaceAll("_"," ")} · {policy.transfers}/{policy.max_transfers} transfers<br/>Expires {new Date(policy.expires_at).toISOString().replace("T"," ").slice(0,19)} UTC</p>}
  <label className="mt-3 block text-xs font-medium">Standby worker<select aria-label={`Standby for ${source.name}`} className="mt-1 block w-full min-w-0 rounded border bg-surface p-2" value={target} disabled={busy||!!policy?.transfers} onChange={e=>setTarget(e.target.value)}><option value="">Select a compatible worker</option>{candidates.map(w=><option key={w.id} value={w.id}>{w.name} · {w.model}</option>)}{policy&&!candidates.some(w=>w.id===policy.target_worker_id)&&<option value={policy.target_worker_id}>Configured worker unavailable or incompatible</option>}</select></label>
  {candidates.length===0&&<p className="mt-2 text-xs text-muted">Connect another runtime with a pinned model on the same host, project and workspace. Both supervisors must use the updated connector.</p>}
  <div className="mt-3 grid grid-cols-2 gap-3"><label className="text-xs">Policy hours<input aria-label={`Policy hours for ${source.name}`} type="number" min={1} max={7} className="mt-1 w-full rounded border bg-surface p-2" value={hours} onChange={e=>setHours(Number(e.target.value))}/></label><label className="text-xs">Maximum transfers<input aria-label={`Maximum transfers for ${source.name}`} type="number" min={1} max={50} className="mt-1 w-full rounded border bg-surface p-2" value={transfers} onChange={e=>setTransfers(Number(e.target.value))}/></label></div>
  <label className="mt-3 flex items-start gap-2 text-xs leading-5"><input type="checkbox" className="mt-1" checked={crash} onChange={e=>setCrash(e.target.checked)}/>Also recover lost workers after process and task leases expire</label>
  <div className="mt-3 flex flex-wrap gap-2"><Button disabled={busy||!target||!candidates.some(w=>w.id===target)||hours<1||hours>7||transfers<1||transfers>50} onClick={()=>submit(true)}>{policy?"Save fallback":"Enable fallback"}</Button>{policy?.enabled&&<Button variant="outline" disabled={busy} onClick={()=>submit(false)}>Disable fallback</Button>}</div>
 </article>;
}
export function RuntimeFallbackPanel({workers,admin}:{workers:SessionWorker[];admin:boolean}){
 const load=useCallback(()=>sessionWorkerService.fallbacks(),[]);const resource=useResource(load,5000);const action=useAction(resource.reload);
 const save=(id:string,input:RuntimeFallbackInput)=>{void action.run(id,()=>sessionWorkerService.saveFallback(id,input),"Fallback policy saved. Maintenance checks connected workers approximately every 15 seconds.");};
 const sources=workers.filter(w=>resource.data?.some(p=>p.source_worker_id===w.id)||(admin&&workers.some(target=>compatibleStandby(w,target))));
 return <section className="mt-5 border-t pt-5" aria-label="Automatic worker fallback"><h3 className="flex items-center gap-2 text-sm font-semibold"><GitBranch size={16}/>Automatic worker fallback</h3><p className="mt-2 max-w-3xl text-xs leading-5 text-muted">Continue an unfinished assignment when its worker checkpoints a usage limit. A separately signed-in standby inherits the same task, context, original deadline and chunk budget. One automatic transfer per task; reports still require review. This does not switch the interactive chat.</p><Notice error={resource.error||action.error} notice={action.notice}/>
  {!admin&&<p className="mt-3 text-xs text-muted">Only administrators can configure automatic fallback.</p>}
  {resource.data&&sources.length===0&&<p className="mt-3 rounded border border-dashed p-3 text-xs text-muted">No compatible worker pair is connected. Configure two runtimes with the updated connector, the same project and workspace, and an explicit standby model.</p>}
  <div className="mt-3 grid gap-3 xl:grid-cols-2">{sources.map(source=>{const policy=resource.data?.find(p=>p.source_worker_id===source.id);return admin&&resource.data?<FallbackEditor key={`${source.id}/${policy?.version??0}`} source={source} workers={workers} policy={policy} save={save} busy={!!action.busy}/>:policy?<p key={source.id} className="rounded border p-3 text-xs">{source.name}: {policy.enabled?"Enabled":"Disabled"} · {policy.outcome.replaceAll("_"," ")} · {policy.transfers}/{policy.max_transfers} transfers</p>:null;})}</div>
 </section>;
}
