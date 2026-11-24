"use client";
import {useCallback,useEffect,useMemo,useRef,useState} from "react";
import Link from "next/link";
import {useRouter} from "next/navigation";
import {AlertTriangle,Archive,ArrowLeft,BookMarked,CheckCircle2,Download,FileCode2,FileText,FunctionSquare,GitCommitVertical,History,ImagePlus,ListTree,Loader2,Plus,Printer,RotateCcw,Save,Sigma,Table2,X} from "lucide-react";
import type {Board} from "../types";
import {human} from "../types";
import {ARTICLE_STATUSES,saveRetryDelay,citeSnippet,equationSnippet,figureSnippet,formatBytes,inputOf,insertText,lineDiff,links,manuscripts,shortHash,tableSnippet,type Article,type ArticleFormat,type ArticleInput,type BibEntry,type Build,type Builder,type Diagnostic,type ManuscriptDocument,type Revision,type ScienceFile} from "../lib/manuscripts";
import {ResearchAPIError} from "../lib/service";
import {ManuscriptPreview} from "./manuscript-preview";

const when=(iso:string)=>new Date(iso).toLocaleString(undefined,{dateStyle:"medium",timeStyle:"short"});
const message=(e:unknown)=>e instanceof Error?e.message:"Something went wrong";

export function ArticlesPage({canMutate}:{canMutate:boolean}){
 const router=useRouter();
 const [items,setItems]=useState<Article[]|null>(null);const [archived,setArchived]=useState(false);const [error,setError]=useState("");
 const [creating,setCreating]=useState(false);const dialog=useRef<HTMLDialogElement>(null);const key=useRef<string|null>(null);
 useEffect(()=>{let live=true;manuscripts.articles(archived).then(v=>{if(live)setItems(v.items)}).catch(e=>{if(live)setError(message(e))});return()=>{live=false}},[archived]);
 useEffect(()=>{if(creating)dialog.current?.showModal();else dialog.current?.close()},[creating]);
 async function create(form:FormData){
  setError("");key.current??=crypto.randomUUID();
  try{const v=await manuscripts.create(String(form.get("title")??""),String(form.get("format")) as ArticleFormat,key.current);key.current=null;router.push(`/articles/${v.article.id}`)}catch(e){setError(message(e))}
 }
 return <>
  <div className="notice"><FileText size={17}/><span>Write in Markdown (live preview, exports to LaTeX and pandoc) or native LaTeX (PDF builds). Drafts save as you type. <b>Save revision</b> freezes the text, the cited BibTeX entries and the exact file versions under one SHA-256.</span></div>
  <div className="collection-toolbar"><label className="inline small-toggle"><input type="checkbox" checked={archived} onChange={e=>setArchived(e.target.checked)}/>Show archived</label><button className="primary" disabled={!canMutate} onClick={()=>setCreating(true)}><Plus size={15}/>New article</button></div>
  {error&&<p role="alert" className="error">{error}</p>}
  {!items?<p className="fine-print" role="status">Loading articles…</p>:items.length===0?<div className="empty"><FileText size={25}/><h3>No articles yet</h3><p>Start one from a study: question, method, results and limitations already live in the lab.</p></div>:
  <div className="record-grid">{items.map(a=><Link key={a.id} href={`/articles/${a.id}`} className="record-card article-card"><div className="card-meta"><span className="mono">{a.ref}</span><span className={`status ${a.status}`}>{human(a.status)}</span></div><h3>{a.title}</h3><p>{a.format==="latex"?"LaTeX":"Markdown"} · {a.revision?`revision ${a.revision}`:"no revision yet"} · {formatBytes(a.body_bytes)}</p><div className="card-bottom"><span>Updated {when(a.updated_at)}</span>{a.archived_at&&<span className="tag red">Archived</span>}</div></Link>)}</div>}
  <dialog ref={dialog} className="editor-dialog" onCancel={()=>setCreating(false)} aria-labelledby="new-article-title"><header><div><p className="eyebrow">NEW ARTICLE</p><h2 id="new-article-title">Start an article</h2></div><button className="icon-button" onClick={()=>setCreating(false)} aria-label="Close"><X size={20}/></button></header>
   <form onSubmit={e=>{e.preventDefault();void create(new FormData(e.currentTarget))}}><label>Title<input name="title" required maxLength={300} autoFocus placeholder="What the article shows"/></label>
   <fieldset className="format-choice"><legend>Format · fixed for the article’s life</legend><label><input type="radio" name="format" value="markdown" defaultChecked/><span><b>Markdown</b><small>Live preview with math, citations, figures and cross-references. Exports to LaTeX, pandoc and PDF.</small></span></label><label><input type="radio" name="format" value="latex"/><span><b>LaTeX</b><small>Full control of the document class and packages. Preview by building the PDF.</small></span></label></fieldset>
   {error&&<p role="alert" className="error">{error}</p>}<footer><p className="fine-print">The article starts from an IMRaD outline you can replace.</p><button className="primary"><Plus size={15}/>Create article</button></footer></form></dialog>
 </>;
}

type SaveState="saved"|"dirty"|"saving"|"error"|"conflict";
type Tab="preview"|"checks"|"revisions"|"builds"|"details";

export function ArticleWorkspace({id,board,canMutate}:{id:string;board:Board;canMutate:boolean}){
 const [article,setArticle]=useState<Article|null>(null);const [input,setInput]=useState<ArticleInput|null>(null);const [doc,setDoc]=useState<ManuscriptDocument|null>(null);
 const [entries,setEntries]=useState<BibEntry[]>([]);const [files,setFiles]=useState<ScienceFile[]>([]);
 const [save,setSave]=useState<SaveState>("saved");const [error,setError]=useState("");const [tab,setTab]=useState<Tab>("preview");
 const [insert,setInsert]=useState<""|"cite"|"figure">("");const [filter,setFilter]=useState("");
 const [builds,setBuilds]=useState<Build[]>([]);const [builder,setBuilder]=useState<Builder|null>(null);const [building,setBuilding]=useState(false);
 const [revisions,setRevisions]=useState<Revision[]>([]);const [revising,setRevising]=useState(false);const [busy,setBusy]=useState(false);
 const editor=useRef<HTMLTextAreaElement>(null);
 const inputRef=useRef(input);const articleRef=useRef(article);const flushRef=useRef<()=>Promise<void>>(async()=>{});
 useEffect(()=>{inputRef.current=input},[input]);useEffect(()=>{articleRef.current=article},[article]);
 const dirty=useRef(false);const saving=useRef<Promise<void>|null>(null);const pending=useRef(false);const attempt=useRef<{key:string;body:string}|null>(null);
 const timer=useRef<ReturnType<typeof setTimeout>|undefined>(undefined);const firstDirty=useRef(0);const failures=useRef(0);const retryIn=useRef(2000);
 const readOnly=!canMutate||!!article?.archived_at;

 const fetchAll=useCallback(()=>Promise.all([manuscripts.article(id),manuscripts.bibliography(),manuscripts.files()]),[id]);
 const apply=useCallback(([view,bib,lib]:Awaited<ReturnType<typeof fetchAll>>)=>{
  articleRef.current=view.article;inputRef.current=inputOf(view.article);
  setArticle(view.article);setInput(inputRef.current);setDoc(view.document);setEntries(bib.items);setFiles(lib.items);dirty.current=false;setSave("saved");setError("");
 },[]);
 const load=useCallback(()=>fetchAll().then(apply).catch(e=>setError(message(e))),[fetchAll,apply]);
 useEffect(()=>{let live=true;fetchAll().then(v=>{if(live)apply(v)}).catch(e=>{if(live)setError(message(e))});return()=>{live=false}},[fetchAll,apply]);

 const flush=useCallback(async():Promise<void>=>{
  if(saving.current){pending.current=true;return saving.current}
  const current=articleRef.current,snapshot=inputRef.current;
  if(!dirty.current||!current||!snapshot)return;
  clearTimeout(timer.current);
  const run=(async()=>{
   setSave("saving");
   const payload={...snapshot,version:current.version};const body=JSON.stringify(payload);
   if(attempt.current?.body!==body)attempt.current={key:crypto.randomUUID(),body};
   try{
    const view=await manuscripts.save(current.id,payload,attempt.current!.key);attempt.current=null;failures.current=0;retryIn.current=2000;
    setArticle(view.article);articleRef.current=view.article;
    if(inputRef.current===snapshot){dirty.current=false;setSave("saved");setDoc(view.document)}else pending.current=true;
    setError("");
   }catch(e){
    const wait=saveRetryDelay(e,++failures.current);
    if(e instanceof ResearchAPIError&&e.status===409){setSave("conflict");setError(e.message);pending.current=false}
    else if(wait===null){setSave("error");setError(`${message(e)} · your text is still here; fix this and the draft saves again.`);pending.current=inputRef.current!==snapshot;retryIn.current=1500}
    else{setSave("error");setError(`${message(e)} · your text is still here; saving retries in ${Math.round(wait/1000)} s.`);pending.current=true;retryIn.current=wait}
   }
  })();
  saving.current=run;await run;saving.current=null;
  if(pending.current){pending.current=false;timer.current=setTimeout(()=>void flushRef.current(),retryIn.current)}
 },[]);
 useEffect(()=>{flushRef.current=flush},[flush]);

 const change=useCallback((patch:Partial<ArticleInput>)=>{
  if(!inputRef.current)return;
  const next={...inputRef.current,...patch};inputRef.current=next;setInput(next);
  if(!dirty.current)firstDirty.current=Date.now();
  dirty.current=true;failures.current=0;setSave(s=>s==="conflict"?s:"dirty");
  clearTimeout(timer.current);
  timer.current=setTimeout(()=>void flush(),Date.now()-firstDirty.current>10000?0:1500);
 },[flush]);

 // Live preview: the server parses the text after each short pause.
 const body=input?.body;const format=article?.format;
 useEffect(()=>{
  if(body===undefined||!format)return;
  const abort=new AbortController();
  const t=setTimeout(()=>{manuscripts.render(format,body,abort.signal).then(setDoc).catch(()=>{})},300);
  return()=>{clearTimeout(t);abort.abort()};
 },[body,format]);

 useEffect(()=>{const warn=(e:BeforeUnloadEvent)=>{if(dirty.current){e.preventDefault()}};window.addEventListener("beforeunload",warn);return()=>window.removeEventListener("beforeunload",warn)},[]);
 // Coming back to the tab (perhaps after signing in again elsewhere) retries an unsaved draft at once.
 useEffect(()=>{const back=()=>{if(dirty.current&&!saving.current&&document.visibilityState==="visible")void flushRef.current()};window.addEventListener("focus",back);document.addEventListener("visibilitychange",back);return()=>{window.removeEventListener("focus",back);document.removeEventListener("visibilitychange",back)}},[]);
 useEffect(()=>{const keys=(e:KeyboardEvent)=>{if((e.metaKey||e.ctrlKey)&&e.key==="s"){e.preventDefault();void flush()}};window.addEventListener("keydown",keys);return()=>window.removeEventListener("keydown",keys)},[flush]);
 useEffect(()=>()=>clearTimeout(timer.current),[]);

 const refreshBuilds=useCallback(()=>manuscripts.builds(id).then(v=>{setBuilds(v.items);setBuilder(v.builder)}),[id]);
 const refreshRevisions=useCallback(()=>manuscripts.revisions(id).then(v=>setRevisions(v.items)),[id]);
 useEffect(()=>{let live=true;manuscripts.builds(id).then(v=>{if(live){setBuilds(v.items);setBuilder(v.builder)}}).catch(()=>{});return()=>{live=false}},[id]);
 useEffect(()=>{if(tab!=="revisions")return;let live=true;manuscripts.revisions(id).then(v=>{if(live)setRevisions(v.items)}).catch(e=>{if(live)setError(message(e))});return()=>{live=false}},[tab,id]);

 function put(snippet:string){
  const area=editor.current;if(!area||!input)return;
  const {text,cursor}=insertText(input.body,area.selectionStart,area.selectionEnd,snippet);
  change({body:text});setInsert("");
  requestAnimationFrame(()=>{area.focus();area.setSelectionRange(cursor,cursor)});
 }
 function jump(line:number){
  const area=editor.current;if(!area||!input||line<1)return;
  const offset=input.body.split("\n").slice(0,line-1).reduce((n,l)=>n+l.length+1,0);
  area.focus();area.setSelectionRange(offset,offset);
  area.scrollTop=Math.max(0,(line-4)*parseFloat(getComputedStyle(area).lineHeight||"20"));
 }
 async function changeStatus(status:string){
  if(!article)return;setBusy(true);setError("");
  try{await flush();const a=await manuscripts.state(articleRef.current!,"status",status,crypto.randomUUID());setArticle(a)}catch(e){setError(message(e))}finally{setBusy(false)}
 }
 async function archive(){
  if(!article)return;setBusy(true);
  try{await flush();const a=await manuscripts.state(articleRef.current!,article.archived_at?"restore":"archive","",crypto.randomUUID());setArticle(a);setInput(inputOf({...a,body:inputRef.current?.body}))}catch(e){setError(message(e))}finally{setBusy(false)}
 }
 async function revise(form:FormData){
  setBusy(true);setError("");
  try{await flush();if(dirty.current)throw new Error("The draft is not saved yet; try again in a moment.");const r=await manuscripts.revise(articleRef.current!,String(form.get("message")??""),crypto.randomUUID());setRevising(false);setArticle(a=>a&&{...a,revision:r.number});await refreshRevisions();setTab("revisions")}catch(e){setError(message(e))}finally{setBusy(false)}
 }
 async function build(revision=0){
  setBuilding(true);setError("");
  try{await flush();const b=await manuscripts.build(id,revision);await refreshBuilds();if(b.status==="failed"){setTab("builds");setError("The PDF build failed. The log shows the first error.")}else if(article?.format==="latex"&&revision===0)setTab("preview")}catch(e){setError(message(e))}finally{setBuilding(false)}
 }
 const latestPDF=builds.find(b=>b.revision===null&&b.has_pdf);
 const errors=doc?.diagnostics.filter(d=>d.severity==="error").length??0,warnings=(doc?.diagnostics.length??0)-errors;
 const citable=useMemo(()=>entries.filter(e=>!filter||(e.cite_key+e.short+(e.fields.title??"")).toLowerCase().includes(filter.toLowerCase())).slice(0,40),[entries,filter]);
 const figures=files.filter(f=>/\.(png|jpe?g|gif|webp|svg|pdf|eps)$/i.test(f.path));

 if(!article||!input)return <div className="empty">{error?<><p role="alert">{error}</p><Link href="/articles">Back to articles</Link></>:<p>Loading article…</p>}</div>;
 const studies=board.records.filter(r=>r.kind==="study"&&!r.archived_at),outputs=board.records.filter(r=>r.kind==="publication"&&!r.archived_at);
 return <div className="article-workspace">
  <div className="article-head">
   <Link href="/articles" className="plain-link"><ArrowLeft size={14}/>Articles</Link>
   <div className="article-title-row"><span className="mono">{article.ref}</span><input aria-label="Article title" className="article-title" value={input.title} maxLength={300} readOnly={readOnly} onChange={e=>change({title:e.target.value})}/></div>
   <div className="article-toolbar">
    <span className={`save-state ${save}`} role="status">{save==="saving"?<><Loader2 size={13} className="spin"/>Saving…</>:save==="saved"?<><CheckCircle2 size={13}/>Saved · v{article.version}</>:save==="dirty"?"Unsaved changes":save==="conflict"?<><AlertTriangle size={13}/>Changed elsewhere</>:<><AlertTriangle size={13}/>Not saved</>}</span>
    <select aria-label="Article status" value={article.status} disabled={readOnly||busy} onChange={e=>void changeStatus(e.target.value)}>{ARTICLE_STATUSES.map(s=><option key={s} value={s}>{human(s)}</option>)}</select>
    <button disabled={readOnly||busy} onClick={()=>setRevising(true)}><GitCommitVertical size={14}/>Save revision{article.revision?` (r${article.revision})`:""}</button>
    <button disabled={building||!builder?.available} title={builder?.available?`Build with ${builder.kind}`:"No LaTeX builder on the Rori host"} onClick={()=>void build(0)}>{building?<Loader2 size={14} className="spin"/>:<FileCode2 size={14}/>}Build PDF</button>
    <details className="menu"><summary><Download size={14}/>Export</summary><div>{article.format==="markdown"&&<a href={links.export(id,"markdown")} onClick={()=>void flush()}>Markdown + BibTeX (draft)</a>}<a href={links.export(id,"latex")} onClick={()=>void flush()}>LaTeX project (draft)</a>{article.format==="markdown"&&<button className="plain-link" onClick={()=>{setTab("preview");setTimeout(()=>window.print(),50)}}><Printer size={13}/>Print preview to PDF</button>}<p className="fine-print">Exports use the last saved draft. Export a revision from the Revisions tab for a permanent, hashed bundle.</p></div></details>
   </div>
  </div>
  {save==="conflict"&&<div className="error" role="alert"><AlertTriangle size={16}/><span>{error} Your text is still in the editor. <button className="plain-link" onClick={()=>void navigator.clipboard.writeText(input.body)}>Copy my text</button> · <button className="plain-link" onClick={()=>void load()}>Load the saved version</button></span></div>}
  {error&&save!=="conflict"&&<p role="alert" className="error">{error}</p>}
  {revising&&<form className="panel revision-form" onSubmit={e=>{e.preventDefault();void revise(new FormData(e.currentTarget))}}><label>What changed in this revision?<input name="message" maxLength={500} autoFocus placeholder="e.g. Added the replication results and limitations"/></label><div className="inline"><button className="primary" disabled={busy}><Save size={14}/>Save revision {article.revision+1}</button><button type="button" onClick={()=>setRevising(false)}>Cancel</button></div><p className="fine-print">A revision is permanent. It records this text, the BibTeX of every cited entry and the version and SHA-256 of every file used.</p></form>}
  <div className="article-split">
   <section className="article-editor">
    <div className="insert-bar" role="toolbar" aria-label="Insert">
     <button disabled={readOnly} onClick={()=>setInsert(insert==="cite"?"":"cite")}><BookMarked size={14}/>Cite</button>
     <button disabled={readOnly} onClick={()=>setInsert(insert==="figure"?"":"figure")}><ImagePlus size={14}/>Figure</button>
     <button disabled={readOnly} onClick={()=>put(equationSnippet(article.format))}><Sigma size={14}/>Equation</button>
     <button disabled={readOnly} onClick={()=>put(tableSnippet(article.format))}><Table2 size={14}/>Table</button>
     <span className="fine-print">{doc?`${doc.words.toLocaleString()} words`:""}</span>
    </div>
    {insert==="cite"&&<div className="insert-panel"><input autoFocus placeholder="Filter the bibliography…" value={filter} onChange={e=>setFilter(e.target.value)}/>{citable.length?citable.map(e=><button key={e.id} className="insert-option" onClick={()=>put(citeSnippet(article.format,[e.cite_key]))}><span className="mono">@{e.cite_key}</span><span>{e.short} · {e.fields.title?.replace(/[{}]/g,"")}</span></button>):<p className="fine-print">No entries. Add them on the <Link href="/bibliography">Bibliography</Link> page.</p>}</div>}
    {insert==="figure"&&<div className="insert-panel">{figures.length?figures.map(f=><button key={f.id} className="insert-option" onClick={()=>put(figureSnippet(article.format,f.path))}><span className="mono">{f.path}</span><span>v{f.version} · {formatBytes(f.bytes)}</span></button>):<p className="fine-print">No images yet. Upload figures on the <Link href="/files">Files</Link> page.</p>}</div>}
    <textarea ref={editor} className="source-editor" aria-label="Article source" spellCheck={article.format==="markdown"} value={input.body} readOnly={readOnly} onChange={e=>change({body:e.target.value})} onBlur={()=>void flush()}/>
   </section>
   <section className="article-side">
    <nav className="tabs" aria-label="Article views">{([["preview","Preview",FileText],["checks",`Checks${errors?` · ${errors}`:warnings?` · ${warnings}`:""}`,ListTree],["revisions","Revisions",History],["builds","PDF builds",FileCode2],["details","Details",FunctionSquare]] as const).map(([value,label,Icon])=><button key={value} className={tab===value?"active":""} aria-pressed={tab===value} onClick={()=>setTab(value)}><Icon size={14}/>{label}</button>)}</nav>
    <div className="tab-body">
     {tab==="preview"&&(article.format==="markdown"?(doc?<ManuscriptPreview title={input.title} authors={input.authors} abstract={input.abstract} document={doc} entries={entries} files={files}/>:<p className="fine-print">Rendering…</p>):
      latestPDF?<iframe className="pdf-frame" title="PDF preview" src={links.pdf(id,latestPDF.id)}/>:<div className="empty small"><FileCode2 size={22}/><p>{builder?.available?"Build the PDF to preview a LaTeX article.":"No LaTeX builder is installed on the Rori host. Export the LaTeX project and build it with latexmk or Overleaf, or install TeX Live, MacTeX or tectonic."}</p></div>)}
     {tab==="checks"&&<Checks document={doc} onJump={jump}/>}
     {tab==="revisions"&&<Revisions article={article} draft={input.body} revisions={revisions} builder={builder} building={building} onBuild={n=>void build(n)} onRestore={async n=>{const r=await manuscripts.revision(id,n);change({body:r.body??"",title:r.title,abstract:r.abstract,authors:r.authors,keywords:r.keywords,attachments:r.attachments,engine:r.engine as ArticleInput["engine"]});setTab("preview")}} readOnly={readOnly}/>}
     {tab==="builds"&&<Builds article={article} builds={builds} builder={builder}/>}
     {tab==="details"&&<Details input={input} article={article} files={files} studies={studies.map(r=>({id:r.id,label:`${r.ref} · ${r.title}`}))} outputs={outputs.map(r=>({id:r.id,label:`${r.ref} · ${r.title}`}))} readOnly={readOnly} canMutate={canMutate} onChange={change} busy={busy} onArchive={()=>void archive()}/>}
    </div>
   </section>
  </div>
 </div>;
}

function Checks({document,onJump}:{document:ManuscriptDocument|null;onJump:(line:number)=>void}){
 if(!document)return <p className="fine-print">Checking…</p>;
 const sorted=[...document.diagnostics].sort((a,b)=>(a.severity===b.severity?0:a.severity==="error"?-1:1)||a.line-b.line);
 return <div className="checks">
  <h3>{sorted.length?`${sorted.filter(d=>d.severity==="error").length} problems · ${sorted.filter(d=>d.severity==="warning").length} warnings`:"No problems found"}</h3>
  {sorted.map((d:Diagnostic,i)=><button key={i} className={`diagnostic ${d.severity}`} onClick={()=>onJump(d.line)}><span className="mono">{d.line?`line ${d.line}`:"article"}</span><span>{d.message}</span></button>)}
  <h3>Outline</h3>{document.outline.length?<ol className="outline">{document.outline.map((h,i)=><li key={i} style={{paddingLeft:(h.level-1)*14}}><button className="plain-link" onClick={()=>onJump(h.line)}>{h.number&&<span className="mono">{h.number}</span>} {h.text}</button></li>)}</ol>:<p className="fine-print">No headings yet.</p>}
  <h3>Uses</h3><p className="fine-print">{document.citations.length} cited entries · {document.files.length} project files · {document.words.toLocaleString()} words</p>
  {document.files.length>0&&<ul className="mono-list">{document.files.map(f=><li key={f}>{f}</li>)}</ul>}
 </div>;
}

function Revisions({article,draft,revisions,builder,building,onBuild,onRestore,readOnly}:{article:Article;draft:string;revisions:Revision[];builder:Builder|null;building:boolean;onBuild:(n:number)=>void;onRestore:(n:number)=>Promise<void>;readOnly:boolean}){
 const [open,setOpen]=useState<Revision|null>(null);const [error,setError]=useState("");
 async function show(r:Revision){try{setOpen(open?.number===r.number?null:await manuscripts.revision(article.id,r.number));setError("")}catch(e){setError(message(e))}}
 if(!revisions.length)return <div className="empty small"><History size={22}/><p>No revisions yet. <b>Save revision</b> freezes the current draft permanently.</p></div>;
 return <div className="revisions">{error&&<p className="error">{error}</p>}
  {revisions.map(r=><section key={r.id} className={`revision ${open?.number===r.number?"open":""}`}>
   <div className="revision-row"><b>r{r.number}</b><span>{r.message||"No message"}</span><span className="fine-print">{when(r.created_at)}</span></div>
   <p className="mono break">content {shortHash(r.content_sha256)} · {r.bibliography.length} refs · {r.files.length} files{r.diagnostics.some(d=>d.severity==="error")?" · has problems":""}</p>
   <div className="inline wrap"><button onClick={()=>void show(r)}>{open?.number===r.number?"Hide changes":"Changes vs draft"}</button>{article.format==="markdown"&&<a className="button-link" href={links.export(article.id,"markdown",r.number)}><Download size={13}/>Markdown</a>}<a className="button-link" href={links.export(article.id,"latex",r.number)}><Download size={13}/>LaTeX</a><button disabled={!builder?.available||building} onClick={()=>onBuild(r.number)}><FileCode2 size={13}/>Build PDF</button><button disabled={readOnly} onClick={()=>void onRestore(r.number).catch(e=>setError(message(e)))}><RotateCcw size={13}/>Restore into draft</button></div>
   {open?.number===r.number&&<Diff from={open.body??""} to={draft}/>}
  </section>)}
 </div>;
}

function Diff({from,to}:{from:string;to:string}){
 const lines=useMemo(()=>lineDiff(from,to),[from,to]);
 const changed=lines.filter(l=>l.kind!=="same").length;
 if(!changed)return <p className="fine-print">The draft text equals this revision.</p>;
 // Show changes with three lines of context around each.
 const keep=new Set<number>();lines.forEach((l,i)=>{if(l.kind!=="same")for(let k=i-3;k<=i+3;k++)keep.add(k)});
 const out:Array<{l:typeof lines[number];i:number}|null>=[];let gap=false;
 lines.forEach((l,i)=>{if(keep.has(i)){out.push({l,i});gap=false}else if(!gap){out.push(null);gap=true}});
 return <pre className="diff" aria-label="Changes from the revision to the draft">{out.map((x,k)=>x?<span key={k} className={x.l.kind}>{x.l.kind==="add"?"+ ":x.l.kind==="del"?"- ":"  "}{x.l.text}{"\n"}</span>:<span key={k} className="gap">⋯{"\n"}</span>)}</pre>;
}

function Builds({article,builds,builder}:{article:Article;builds:Build[];builder:Builder|null}){
 return <div className="builds">
  <p className="fine-print">{builder?.available?`Builder: ${builder.kind}${builder.offline?" (offline)":""}. TeX runs with shell escape off, no access outside the build folder, a 90-second limit and a fixed timestamp, so a revision always builds to the same PDF.`:"No LaTeX builder on the Rori host. Install TeX Live, MacTeX or tectonic, or set RORI_SCIENCE_LATEX."}</p>
  {!builds.length?<p className="fine-print">No builds yet.</p>:builds.map(b=><section key={b.id} className={`build ${b.status}`}>
   <div className="revision-row"><b>{b.revision?`r${b.revision}`:"draft"}</b><span className={`status ${b.status==="succeeded"?"reviewed":"failed"}`}>{b.status}</span><span className="fine-print">{when(b.created_at)} · {(b.duration_ms/1000).toFixed(1)} s · {b.builder}/{b.engine}</span></div>
   {b.status==="succeeded"&&<p className="mono break">PDF {shortHash(b.pdf_sha256)} · {formatBytes(b.pdf_bytes??0)} · source {shortHash(b.source_sha256)}</p>}
   {b.has_pdf?<a className="button-link" href={links.pdf(article.id,b.id)} target="_blank" rel="noopener"><FileText size={13}/>Open PDF</a>:b.status==="succeeded"&&<p className="fine-print">Older draft previews are released; revision PDFs are kept.</p>}
   {b.status==="failed"&&<pre className="build-log">{b.log.split("\n").filter(l=>/^!|error|Error|:\d+:/.test(l)).slice(0,20).join("\n")||b.log.slice(-3000)}</pre>}
   {b.status==="failed"&&<details><summary>Full log</summary><pre className="build-log">{b.log}</pre></details>}
  </section>)}
 </div>;
}

function Details({input,article,files,studies,outputs,readOnly,canMutate,onChange,busy,onArchive}:{input:ArticleInput;article:Article;files:ScienceFile[];studies:Array<{id:string;label:string}>;outputs:Array<{id:string;label:string}>;readOnly:boolean;canMutate:boolean;onChange:(p:Partial<ArticleInput>)=>void;busy:boolean;onArchive:()=>void}){
 const authors=input.authors;
 const setAuthor=(i:number,patch:Partial<ArticleInput["authors"][number]>)=>onChange({authors:authors.map((a,j)=>j===i?{...a,...patch}:a)});
 return <div className="details-form">
  <label>Abstract<textarea rows={6} maxLength={10000} value={input.abstract} readOnly={readOnly} onChange={e=>onChange({abstract:e.target.value})}/></label>
  <fieldset><legend>Authors</legend>{authors.map((a,i)=><div key={i} className="author-row"><input aria-label="Name" placeholder="Name" value={a.name} readOnly={readOnly} onChange={e=>setAuthor(i,{name:e.target.value})}/><input aria-label="Affiliation" placeholder="Affiliation" value={a.affiliation??""} readOnly={readOnly} onChange={e=>setAuthor(i,{affiliation:e.target.value})}/><input aria-label="ORCID" placeholder="ORCID 0000-0000-0000-0000" value={a.orcid??""} readOnly={readOnly} onChange={e=>setAuthor(i,{orcid:e.target.value})}/><button className="icon-button" aria-label="Remove author" disabled={readOnly} onClick={()=>onChange({authors:authors.filter((_,j)=>j!==i)})}><X size={14}/></button></div>)}<button disabled={readOnly} onClick={()=>onChange({authors:[...authors,{name:""}]})}><Plus size={13}/>Add author</button></fieldset>
  <label>Keywords<input placeholder="Separate with commas" defaultValue={input.keywords.join(", ")} readOnly={readOnly} onBlur={e=>onChange({keywords:e.target.value.split(",").map(k=>k.trim()).filter(Boolean)})}/></label>
  <label>LaTeX engine<select value={input.engine} disabled={readOnly} onChange={e=>onChange({engine:e.target.value as ArticleInput["engine"]})}><option value="pdflatex">pdfLaTeX</option><option value="xelatex">XeLaTeX (system fonts, Unicode)</option></select></label>
  <label>Study<select value={input.study_id} disabled={readOnly} onChange={e=>onChange({study_id:e.target.value})}><option value="">Not linked</option>{studies.map(s=><option key={s.id} value={s.id}>{s.label}</option>)}</select></label>
  <label>Research output (records the DOI or URL when published)<select value={input.publication_id} disabled={readOnly} onChange={e=>onChange({publication_id:e.target.value})}><option value="">Not linked</option>{outputs.map(s=><option key={s.id} value={s.id}>{s.label}</option>)}</select></label>
  <fieldset><legend>Extra files to include in exports and builds</legend><p className="fine-print">Files the text refers to are included automatically. Add class files, data or code here.</p>{files.length?<div className="attachment-list">{files.map(f=><label key={f.id} className="inline"><input type="checkbox" disabled={readOnly} checked={input.attachments.includes(f.path)} onChange={e=>onChange({attachments:e.target.checked?[...input.attachments,f.path]:input.attachments.filter(p=>p!==f.path)})}/><span className="mono">{f.path}</span></label>)}</div>:<p className="fine-print">No project files yet.</p>}</fieldset>
  <div className="inline"><button disabled={!canMutate||busy} onClick={onArchive}>{article.archived_at?<RotateCcw size={14}/>:<Archive size={14}/>}{article.archived_at?"Restore article":"Archive article"}</button><span className="fine-print">Created {when(article.created_at)} · {article.actor}</span></div>
 </div>;
}
