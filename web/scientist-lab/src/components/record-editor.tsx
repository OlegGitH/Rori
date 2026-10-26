"use client";
import {useEffect,useRef,useState} from "react";
import {z} from "zod";
import {X,Save,LockKeyhole} from "lucide-react";
import type {Board,Field,Input,ResearchRecord} from "../types";
import {human,label} from "../types";
const envelope=z.object({kind:z.string().min(1),title:z.string().trim().min(1).max(256),status:z.string().min(1),data:z.record(z.string(),z.unknown()),origin:z.enum(["user","seed","import","fixture"]),base_version:z.number().int().nonnegative()});
export function RecordEditor({board,kind,record,prefill,onSave,onClose}:{board:Board;kind:string;record?:ResearchRecord;prefill?:Record<string,unknown>;onSave:(input:Input,key:string,id?:string)=>Promise<void>;onClose:()=>void}){
 const dialog=useRef<HTMLDialogElement>(null);const [error,setError]=useState("");const [busy,setBusy]=useState(false);const key=useRef<string|null>(null);
 useEffect(()=>{dialog.current?.showModal()},[]);
 const definition=board.schema[kind];const immutable=!!record&&(!!record.method_locked_at||record.kind==="notebook"||record.origin==="fixture");
 return <dialog ref={dialog} onCancel={onClose} aria-labelledby="editor-title" className="editor-dialog"><header><div><p className="eyebrow">{record?`${record.ref} · VERSION ${record.version}`:"NEW RESEARCH RECORD"}</p><h2 id="editor-title">{record?"Edit":"New"} {definition.label.toLowerCase()}</h2></div><button className="icon-button" onClick={onClose} aria-label="Close editor"><X size={20}/></button></header><form onSubmit={async event=>{event.preventDefault();setError("");setBusy(true);try{const form=new FormData(event.currentTarget);const data:Record<string,unknown>=immutable?{...record!.data}:{};if(!immutable)for(const field of definition.fields){const values=form.getAll(field.key);const raw=String(values[0]??"").trim();if(field.type==="references"){if(values.length)data[field.key]=values.map(String);continue}if(!raw)continue;data[field.key]=field.type==="number"?Number(raw):field.type==="list"?raw.split("\n").map(v=>v.trim()).filter(Boolean):field.type==="json"?JSON.parse(raw):raw};const input=envelope.parse({kind,title:immutable?record!.title:form.get("title"),status:form.get("status"),data,origin:record?.origin??form.get("origin")??"user",base_version:record?.version??0});key.current??=crypto.randomUUID();await onSave(input,key.current,record?.id)}catch(error){setError(error instanceof z.ZodError?error.issues.map(issue=>issue.message).join("; "):error instanceof Error?error.message:"Could not save")}finally{setBusy(false)}}}>
 {immutable&&<p className="notice"><LockKeyhole size={16}/>Method, original prediction or fixture data is immutable. Only the lifecycle status can change; create a new protocol or notebook follow-up for revisions.</p>}
 <label>Title<input name="title" required maxLength={256} defaultValue={record?.title} disabled={immutable}/></label><label>Status<select name="status" defaultValue={record?.status??definition.statuses[0]}>{definition.statuses.map(status=><option key={status} value={status}>{human(status)}</option>)}</select></label>
 {!record&&<label>Record origin<select name="origin" defaultValue="user"><option value="user">User-entered research record</option><option value="import">Imported external record · supply provenance</option></select></label>}
 {definition.fields.map(field=><EditorField key={field.key} field={field} value={record?.data[field.key]??prefill?.[field.key]} records={board.records} disabled={immutable}/>)}
 {error&&<p role="alert" className="error">{error}</p>}<footer><p className="fine-print">Scientific records are versioned. Scores need a rationale. Saved content grants no execution authority.</p><button className="primary" disabled={busy}><Save size={16}/>{busy?"Saving…":"Save research record"}</button></footer></form></dialog>
}
function EditorField({field:f,value,records,disabled}:{field:Field;value:unknown;records:ResearchRecord[];disabled:boolean}){
 const style=f.key==="falsification"||f.key==="does_not_prove"?"form-field falsification":"form-field";
 const props={name:f.key,required:f.required,disabled};
 let input;
 if(f.type==="reference"||f.type==="references")input=<select {...props} multiple={f.type==="references"} defaultValue={f.type==="references"?(Array.isArray(value)?value.map(String):[]):String(value??"")}>{f.type==="reference"&&<option value="">Select related record…</option>}{records.filter(r=>f.kinds?.includes(r.kind)&&!r.archived_at).map(r=><option key={r.id} value={r.id}>{label(r)} · {r.title}</option>)}</select>;
 else if(f.type==="select")input=<select {...props} defaultValue={String(value??"")}><option value="">Not assessed / not set</option>{f.options?.map(option=><option value={option} key={option}>{human(option)}</option>)}</select>;
 else if(["textarea","list","json"].includes(f.type))input=<textarea {...props} rows={f.type==="json"?5:3} maxLength={8000} defaultValue={f.type==="list"?(Array.isArray(value)?value.join("\n"):""):f.type==="json"?(value?JSON.stringify(value,null,2):""):String(value??"")}/>;
 else input=<input {...props} type={f.type==="number"?"number":f.type==="date"?"date":f.type==="url"?"url":"text"} min={f.min} max={f.max} step={f.type==="number"?"any":undefined} maxLength={8000} defaultValue={value===undefined?"":String(value)}/>;
 return <label className={style}>{f.label}{f.required&&<span className="required">Required</span>}{input}{f.type==="list"&&<small>One value per line.</small>}{f.type==="references"&&<small>Use Ctrl/Cmd to select multiple related records.</small>}</label>
}
