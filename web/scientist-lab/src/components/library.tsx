"use client";
import {useCallback,useEffect,useMemo,useRef,useState} from "react";
import {Archive,BadgeCheck,BookMarked,Copy,Download,FileUp,History,Import,Loader2,Plus,RotateCcw,Search,SquarePen,TriangleAlert,X} from "lucide-react";
import type {Board} from "../types";
import {label} from "../types";
import {formatBytes,links,manuscripts,pathFor,shortHash,type BibEntry,type BibInput,type FileVersion,type ImportResult,type ScienceFile,type Usage} from "../lib/manuscripts";

const message=(e:unknown)=>e instanceof Error?e.message:"Something went wrong";
const when=(iso:string)=>new Date(iso).toLocaleString(undefined,{dateStyle:"medium",timeStyle:"short"});

export function FilesPage({canMutate}:{canMutate:boolean}){
 const [items,setItems]=useState<ScienceFile[]|null>(null);const [usage,setUsage]=useState<Usage|null>(null);const [archived,setArchived]=useState(false);
 const [error,setError]=useState("");const [notice,setNotice]=useState("");const [busy,setBusy]=useState(false);const [open,setOpen]=useState<string|null>(null);const [versions,setVersions]=useState<FileVersion[]>([]);
 const [picked,setPicked]=useState<File|null>(null);const [folder,setFolder]=useState("figures");const [path,setPath]=useState("");const [note,setNote]=useState("");const attempt=useRef<{key:string;id:string}|null>(null);
 const refresh=useCallback(()=>manuscripts.files(archived).then(v=>{setItems(v.items);setUsage(v.usage)}),[archived]);
 useEffect(()=>{let live=true;manuscripts.files(archived).then(v=>{if(live){setItems(v.items);setUsage(v.usage)}}).catch(e=>{if(live)setError(message(e))});return()=>{live=false}},[archived]);
 async function upload(target:string,file:File,text:string){
  setBusy(true);setError("");setNotice("");
  const id=`${target}:${file.name}:${file.size}:${file.lastModified}:${text}`;
  if(attempt.current?.id!==id)attempt.current={key:crypto.randomUUID(),id};
  try{const r=await manuscripts.upload(target,file,text,attempt.current.key);attempt.current=null;setNotice(`${r.file.path} is at version ${r.version.number} · SHA-256 ${shortHash(r.version.sha256)}`);setPicked(null);setNote("");await refresh();if(open===r.file.id)setVersions((await manuscripts.fileVersions(r.file.id)).items)}catch(e){setError(message(e))}finally{setBusy(false)}
 }
 async function toggle(f:ScienceFile){if(open===f.id){setOpen(null);return}setOpen(f.id);try{setVersions((await manuscripts.fileVersions(f.id)).items)}catch(e){setError(message(e))}}
 const share=usage?Math.min(100,usage.bytes/usage.quota*100):0;
 return <>
  <div className="notice"><FileUp size={17}/><span>Datasets, code, figures and documents for this project. Every upload is a permanent version with its SHA-256; article revisions pin the exact version they use. Paths use letters, digits, dot, dash and underscore, with folders such as <span className="mono">figures/plot.png</span>.</span></div>
  {usage&&<div className="usage" aria-label="Storage used"><div><b>{formatBytes(usage.bytes)}</b> of {formatBytes(usage.quota)} · {usage.files} {usage.files===1?"file":"files"}</div><div className="meter"><span style={{width:`${share}%`}}/></div><small className="fine-print">Every version counts toward storage. Archiving hides a file but keeps its history.</small></div>}
  {canMutate&&<form className="panel upload-form" onSubmit={e=>{e.preventDefault();if(picked)void upload(path||pathFor(picked.name,folder),picked,note)}}>
   <label>File<input type="file" onChange={e=>{const f=e.target.files?.[0]??null;setPicked(f);if(f)setPath(pathFor(f.name,folder))}}/></label>
   <label>Folder<input value={folder} onChange={e=>{setFolder(e.target.value);if(picked)setPath(pathFor(picked.name,e.target.value))}} placeholder="figures"/></label>
   <label>Saved as<input className="mono-input" value={path} onChange={e=>setPath(e.target.value)} placeholder="figures/plot.png"/></label>
   <label>Note<input value={note} maxLength={500} onChange={e=>setNote(e.target.value)} placeholder="What changed in this version"/></label>
   <button className="primary" disabled={!picked||busy}>{busy?<Loader2 size={14} className="spin"/>:<FileUp size={14}/>}Upload</button>
   <small className="fine-print">Up to 25 MiB per file. Uploading to an existing path adds a version; identical bytes add nothing.</small>
  </form>}
  {notice&&<p className="notice" role="status">{notice}</p>}{error&&<p role="alert" className="error">{error}</p>}
  <div className="collection-toolbar"><label className="inline small-toggle"><input type="checkbox" checked={archived} onChange={e=>setArchived(e.target.checked)}/>Show archived</label></div>
  {!items?<p className="fine-print">Loading files…</p>:!items.length?<div className="empty"><FileUp size={25}/><h3>No project files yet</h3><p>Upload the data, code and figures your articles and experiments use.</p></div>:
  <div className="table-scroll"><table className="file-table"><thead><tr><th>Path</th><th>Version</th><th>Size</th><th>SHA-256</th><th>Updated</th><th/></tr></thead><tbody>{items.map(f=><FileRow key={f.id} file={f} canMutate={canMutate} busy={busy} open={open===f.id} versions={open===f.id?versions:[]} onToggle={()=>void toggle(f)} onUpload={(file,text)=>void upload(f.path,file,text)} onState={async()=>{try{await manuscripts.fileState(f.id,f.archived_at?"restore":"archive");await refresh()}catch(e){setError(message(e))}}}/>)}</tbody></table></div>}
 </>;
}

function FileRow({file:f,canMutate,busy,open,versions,onToggle,onUpload,onState}:{file:ScienceFile;canMutate:boolean;busy:boolean;open:boolean;versions:FileVersion[];onToggle:()=>void;onUpload:(f:File,note:string)=>void;onState:()=>void}){
 const input=useRef<HTMLInputElement>(null);
 const image=/^image\/(png|jpeg|gif|webp)$/.test(f.media_type);
 return <>
  <tr className={f.archived_at?"archived":""}><td><div className="inline">{image&&<img className="thumb" src={links.file(f.id,f.version)} alt="" loading="lazy"/>}<span className="mono path">{f.path}</span></div>{f.description&&<small className="fine-print">{f.description}</small>}</td><td>v{f.version}</td><td>{formatBytes(f.bytes)}</td><td><button className="plain-link mono" title={f.sha256} onClick={()=>void navigator.clipboard.writeText(f.sha256)}>{shortHash(f.sha256)}<Copy size={11}/></button></td><td className="fine-print">{when(f.updated_at)}</td>
  <td><div className="inline row-actions"><a className="button-link" href={links.file(f.id,f.version)} download><Download size={13}/></a><button onClick={onToggle} aria-expanded={open}><History size={13}/>Versions</button>{canMutate&&<><button disabled={busy||!!f.archived_at} onClick={()=>input.current?.click()}><FileUp size={13}/>New version</button><input ref={input} type="file" hidden onChange={e=>{const file=e.target.files?.[0];if(file)onUpload(file,"");e.target.value=""}}/><button onClick={onState}>{f.archived_at?<RotateCcw size={13}/>:<Archive size={13}/>}</button></>}</div></td></tr>
  {open&&<tr className="versions-row"><td colSpan={6}><ol className="versions">{versions.map(v=><li key={v.id}><b>v{v.number}</b><span className="mono">{shortHash(v.sha256)}</span><span>{formatBytes(v.bytes)} · {v.media_type}</span><span className="fine-print">{when(v.created_at)} · {v.actor}</span>{v.note&&<span>{v.note}</span>}<a href={links.file(f.id,v.number)} download><Download size={12}/>Download</a></li>)}</ol></td></tr>}
 </>;
}

const COMMON=["author","title","journal","booktitle","year","volume","number","pages","publisher","doi","url","note"];
const TYPES=["article","inproceedings","book","incollection","techreport","phdthesis","mastersthesis","misc","online","software","dataset","unpublished"];

export function BibliographyPage({board,canMutate}:{board:Board;canMutate:boolean}){
 const [items,setItems]=useState<BibEntry[]|null>(null);const [archived,setArchived]=useState(false);const [query,setQuery]=useState("");
 const [error,setError]=useState("");const [busy,setBusy]=useState("");const [editing,setEditing]=useState<{entry?:BibEntry;draft:BibInput}|null>(null);
 const [doi,setDOI]=useState("");const [importing,setImporting]=useState(false);const [result,setResult]=useState<ImportResult|null>(null);
 const refresh=useCallback(()=>manuscripts.bibliography(archived).then(v=>setItems(v.items)),[archived]);
 useEffect(()=>{let live=true;manuscripts.bibliography(archived).then(v=>{if(live)setItems(v.items)}).catch(e=>{if(live)setError(message(e))});return()=>{live=false}},[archived]);
 const shown=useMemo(()=>(items??[]).filter(e=>!query||`${e.cite_key} ${e.short} ${Object.values(e.fields).join(" ")}`.toLowerCase().includes(query.toLowerCase())),[items,query]);
 const papers=board.records.filter(r=>r.kind==="paper"&&!r.archived_at);
 async function lookup(){setBusy("doi");setError("");try{const r=await manuscripts.lookup(doi);setEditing({draft:{cite_key:r.entry.cite_key,entry_type:r.entry.entry_type,fields:r.entry.fields,paper_id:"",version:0}});setDOI("")}catch(e){setError(message(e))}finally{setBusy("")}}
 async function importText(text:string){setBusy("import");setError("");try{const r=await manuscripts.importBibTeX(text);setResult(r);setImporting(false);await refresh()}catch(e){setError(message(e))}finally{setBusy("")}}
 async function verify(e:BibEntry){setBusy(e.id);setError("");try{await manuscripts.verify(e.id);await refresh()}catch(err){setError(message(err))}finally{setBusy("")}}
 return <>
  <div className="notice"><BookMarked size={17}/><span>Cite entries as <span className="mono">[@key]</span> in Markdown or <span className="mono">\citep{"{key}"}</span> in LaTeX. Look up a DOI to fill an entry from Crossref, then check it before you submit. Only the DOI leaves Rori, through your organization’s network rules.</span></div>
  {canMutate&&<div className="bib-actions panel"><form className="inline wrap" onSubmit={e=>{e.preventDefault();void lookup()}}><label className="grow">Add by DOI<input value={doi} onChange={e=>setDOI(e.target.value)} placeholder="10.1038/nature14539 or https://doi.org/…"/></label><button className="primary" disabled={!doi.trim()||busy==="doi"}>{busy==="doi"?<Loader2 size={14} className="spin"/>:<Search size={14}/>}Look up</button></form>
   <div className="inline wrap"><button onClick={()=>setEditing({draft:{cite_key:"",entry_type:"article",fields:{},paper_id:"",version:0}})}><Plus size={14}/>New entry</button><button onClick={()=>setImporting(!importing)}><Import size={14}/>Import BibTeX</button><a className="button-link" href={links.bibtex()} download><Download size={14}/>Download references.bib</a></div></div>}
  {importing&&<ImportForm busy={busy==="import"} onImport={t=>void importText(t)} onClose={()=>setImporting(false)}/>}
  {result&&<div className="notice" role="status"><Import size={16}/><span>Imported {result.created.length} entries.{result.existing.length>0&&` ${result.existing.length} keys already existed and were left unchanged: ${result.existing.slice(0,8).join(", ")}${result.existing.length>8?"…":""}.`}{result.problems.length>0&&<> {result.problems.length} entries were skipped: {result.problems.slice(0,5).map(p=>`${p.cite_key??"line "+p.line}: ${p.message}`).join("; ")}.</>} <button className="plain-link" onClick={()=>setResult(null)}>Dismiss</button></span></div>}
  {error&&<p role="alert" className="error">{error}</p>}
  {editing&&<EntryEditor key={editing.entry?.id??"new"} initial={editing.draft} entry={editing.entry} papers={papers.map(p=>({id:p.id,label:`${label(p)} · ${p.title}`}))} onClose={()=>setEditing(null)} onSaved={async()=>{setEditing(null);await refresh()}}/>}
  <div className="collection-toolbar"><label className="search-input"><Search size={15}/><input aria-label="Search the bibliography" placeholder="Search keys, authors, titles…" value={query} onChange={e=>setQuery(e.target.value)}/></label><label className="inline small-toggle"><input type="checkbox" checked={archived} onChange={e=>setArchived(e.target.checked)}/>Show archived</label></div>
  {!items?<p className="fine-print">Loading the bibliography…</p>:!shown.length?<div className="empty"><BookMarked size={25}/><h3>{items.length?"No matching entries":"The bibliography is empty"}</h3><p>Add an entry by DOI, import a .bib file from Zotero or another reference manager, or create one by hand.</p></div>:
  <div className="bib-list">{shown.map(e=><article key={e.id} className={`bib-entry ${e.archived_at?"archived":""}`}>
   <div className="card-meta"><span className="mono">@{e.cite_key}</span><span className="tag">{e.entry_type}</span><DOIBadge entry={e}/></div>
   <h3>{e.fields.title?.replace(/[{}]/g,"")}</h3><p className="muted">{e.short}{(e.fields.journal||e.fields.booktitle)&&` · ${(e.fields.journal||e.fields.booktitle).replace(/[{}]/g,"")}`}{e.fields.doi&&<> · <a href={`https://doi.org/${e.fields.doi}`} target="_blank" rel="noopener noreferrer">doi:{e.fields.doi}</a></>}</p>
   {e.doi_status==="mismatch"&&e.doi_record&&<p className="fine-print warning-text">Crossref lists “{String(e.doi_record.title??"")}” ({String(e.doi_record.year??"n.d.")}). Check the title and year.</p>}
   <div className="inline wrap"><button onClick={()=>void navigator.clipboard.writeText(`[@${e.cite_key}]`)}><Copy size={13}/>Copy [@{e.cite_key}]</button>{canMutate&&<><button disabled={!!e.archived_at} onClick={()=>setEditing({entry:e,draft:{cite_key:e.cite_key,entry_type:e.entry_type,fields:e.fields,paper_id:e.paper_id??"",version:e.version}})}><SquarePen size={13}/>Edit</button>{e.fields.doi&&<button disabled={busy===e.id} onClick={()=>void verify(e)}>{busy===e.id?<Loader2 size={13} className="spin"/>:<BadgeCheck size={13}/>}Check DOI</button>}<button onClick={async()=>{try{await manuscripts.entryState(e,e.archived_at?"restore":"archive");await refresh()}catch(err){setError(message(err))}}}>{e.archived_at?<RotateCcw size={13}/>:<Archive size={13}/>}{e.archived_at?"Restore":"Archive"}</button></>}</div>
   <details><summary>BibTeX</summary><pre>{e.bibtex}</pre></details>
  </article>)}</div>}
 </>;
}

function DOIBadge({entry:e}:{entry:BibEntry}){
 if(!e.fields.doi)return <span className="tag">no DOI</span>;
 const text={unchecked:"DOI not checked",verified:"DOI checked",mismatch:"DOI mismatch",not_found:"DOI not found"}[e.doi_status];
 return <span className={`status ${e.doi_status==="verified"?"reviewed":e.doi_status==="unchecked"?"":"failed"}`} title={e.doi_checked_at?`Checked ${when(e.doi_checked_at)} against Crossref`:undefined}>{e.doi_status!=="verified"&&e.doi_status!=="unchecked"&&<TriangleAlert size={10}/>}{text}</span>;
}

function ImportForm({busy,onImport,onClose}:{busy:boolean;onImport:(text:string)=>void;onClose:()=>void}){
 const [text,setText]=useState("");
 return <form className="panel" onSubmit={e=>{e.preventDefault();onImport(text)}}><div className="section-title"><h3>Import BibTeX</h3><button type="button" className="icon-button" aria-label="Close" onClick={onClose}><X size={16}/></button></div>
  <label>Choose a .bib file<input type="file" accept=".bib,.bibtex,text/x-bibtex,text/plain" onChange={async e=>{const f=e.target.files?.[0];if(f)setText(await f.text())}}/></label>
  <label>or paste entries<textarea className="mono-input" rows={8} value={text} onChange={e=>setText(e.target.value)} placeholder="@article{key, title={…}, author={…}, year={…}}"/></label>
  <div className="inline"><button className="primary" disabled={!text.trim()||busy}>{busy?<Loader2 size={14} className="spin"/>:<Import size={14}/>}Import</button><span className="fine-print">Keys that already exist are never overwritten. Up to 2 MiB per import.</span></div></form>;
}

function EntryEditor({initial,entry,papers,onClose,onSaved}:{initial:BibInput;entry?:BibEntry;papers:Array<{id:string;label:string}>;onClose:()=>void;onSaved:()=>Promise<void>}){
 const [draft,setDraft]=useState(initial);const [error,setError]=useState("");const [busy,setBusy]=useState(false);
 const extra=Object.keys(draft.fields).filter(k=>!COMMON.includes(k));
 const set=(k:string,v:string)=>setDraft(d=>{const fields={...d.fields};if(v)fields[k]=v;else delete fields[k];return {...d,fields}});
 return <form className="panel entry-editor" onSubmit={async e=>{e.preventDefault();setBusy(true);setError("");try{await manuscripts.saveEntry(draft,entry?.id);await onSaved()}catch(err){setError(message(err))}finally{setBusy(false)}}}>
  <div className="section-title"><h3>{entry?`Edit @${entry.cite_key}`:"New bibliography entry"}</h3><button type="button" className="icon-button" aria-label="Close" onClick={onClose}><X size={16}/></button></div>
  <div className="two-col"><label>Cite key<input className="mono-input" required value={draft.cite_key} onChange={e=>setDraft({...draft,cite_key:e.target.value})} placeholder="smith2020agents"/></label><label>Type<select value={draft.entry_type} onChange={e=>setDraft({...draft,entry_type:e.target.value})}>{TYPES.map(t=><option key={t}>{t}</option>)}</select></label></div>
  {entry&&draft.cite_key!==entry.cite_key&&<p className="fine-print warning-text">Articles that cite @{entry.cite_key} will report an unknown citation until you update them.</p>}
  <div className="two-col">{COMMON.map(k=><label key={k}>{k}{k==="author"&&<small className="fine-print">Last, First and Last, First</small>}<input value={draft.fields[k]??""} onChange={e=>set(k,e.target.value)} required={k==="title"}/></label>)}</div>
  {extra.length>0&&<fieldset><legend>Other fields</legend><div className="two-col">{extra.map(k=><label key={k}>{k}<input value={draft.fields[k]} onChange={e=>set(k,e.target.value)}/></label>)}</div></fieldset>}
  <label>Linked paper in the Literature workspace<select value={draft.paper_id} onChange={e=>setDraft({...draft,paper_id:e.target.value})}><option value="">Not linked</option>{papers.map(p=><option key={p.id} value={p.id}>{p.label}</option>)}</select></label>
  {error&&<p role="alert" className="error">{error}</p>}
  <div className="inline"><button className="primary" disabled={busy}>{busy?<Loader2 size={14} className="spin"/>:<BookMarked size={14}/>}Save entry</button><button type="button" onClick={onClose}>Cancel</button></div>
 </form>;
}
