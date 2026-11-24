// Articles, project files and the bibliography: types, API calls and the
// small text helpers the editor uses. The server parses and renders; this
// module never interprets article text beyond line diffs and insertions.
import {ResearchAPIError} from "./service";

export type ArticleFormat="markdown"|"latex";
export type ArticleStatus="draft"|"review"|"ready"|"submitted"|"published"|"withdrawn";
export const ARTICLE_STATUSES:ArticleStatus[]=["draft","review","ready","submitted","published","withdrawn"];
export interface Author{name:string;affiliation?:string;orcid?:string}
export interface Article{id:string;project_id:string;ref:string;title:string;format:ArticleFormat;status:ArticleStatus;abstract:string;authors:Author[];keywords:string[];attachments:string[];body?:string;engine:"pdflatex"|"xelatex";study_id:string|null;publication_id:string|null;version:number;revision:number;body_bytes:number;actor:string;created_at:string;updated_at:string;archived_at:string|null}
export interface MdNode{t:string;line?:number;level?:number;ordered?:boolean;tight?:boolean;start?:number;task?:string;header?:boolean;display?:boolean;text?:string;lang?:string;url?:string;title?:string;label?:string;number?:string;width?:string;keys?:string[];prefix?:string;suffix?:string;align?:string[];caption?:MdNode[];c?:MdNode[]}
export interface Diagnostic{line:number;severity:"error"|"warning";message:string}
export interface OutlineItem{level:number;text:string;number:string;label?:string;line:number}
export interface ManuscriptDocument{blocks:MdNode[];footnotes:Array<{label:string;number:number;c:MdNode[]}>;outline:OutlineItem[];citations:string[];files:string[];diagnostics:Diagnostic[];words:number}
export interface ArticleView{article:Article;document:ManuscriptDocument}
export interface Revision{id:string;article_id:string;number:number;title:string;format:ArticleFormat;abstract:string;authors:Author[];keywords:string[];attachments:string[];engine:string;body?:string;body_sha256:string;bibliography:Array<{cite_key:string;bibtex:string}>;files:Array<{path:string;version:number;sha256:string;bytes:number}>;diagnostics:Diagnostic[];content_sha256:string;message:string;actor:string;created_at:string}
export interface Build{id:string;article_id:string;revision:number|null;status:"succeeded"|"failed";builder:string;engine:string;source_sha256:string;pdf_sha256:string|null;pdf_bytes:number|null;has_pdf:boolean;log:string;duration_ms:number;actor:string;created_at:string}
export interface Builder{available:boolean;kind:string;offline:boolean}
export interface ScienceFile{id:string;project_id:string;path:string;description:string;version:number;sha256:string;bytes:number;media_type:string;actor:string;created_at:string;updated_at:string;archived_at:string|null}
export interface FileVersion{id:string;file_id:string;number:number;sha256:string;bytes:number;media_type:string;note:string;actor:string;created_at:string}
export interface Usage{bytes:number;quota:number;files:number}
export type DOIStatus="unchecked"|"verified"|"mismatch"|"not_found";
export interface BibEntry{id:string;project_id:string;cite_key:string;entry_type:string;fields:Record<string,string>;paper_id:string|null;doi_status:DOIStatus;doi_checked_at:string|null;doi_record:Record<string,unknown>|null;version:number;short:string;bibtex:string;actor:string;created_at:string;updated_at:string;archived_at:string|null}
export interface BibInput{cite_key:string;entry_type:string;fields:Record<string,string>;paper_id:string;version:number}
export interface ImportResult{created:BibEntry[];existing:string[];problems:Array<{line:number;cite_key?:string;message:string}>}
export type ArticleInput={version:number;title:string;abstract:string;authors:Author[];keywords:string[];attachments:string[];body:string;engine:"pdflatex"|"xelatex";study_id:string;publication_id:string};

async function request<T>(path:string,init:RequestInit={}):Promise<T>{
 const response=await fetch(`/api/science${path}`,{...init,cache:"no-store",headers:{"Content-Type":"application/json",...init.headers}});
 if(!response.ok){const body=await response.json().catch(()=>({}));throw new ResearchAPIError(response.status,body.error??"Request failed")}
 return response.status===204?undefined as T:response.json();
}
const post=(body:unknown,key?:string,method="POST"):RequestInit=>({method,body:JSON.stringify(body),headers:key?{"Idempotency-Key":key}:{}});

export const manuscripts={
 articles:(archived=false)=>request<{items:Article[]}>(`/articles${archived?"?archived=true":""}`),
 create:(title:string,format:ArticleFormat,key:string)=>request<ArticleView>("/articles",post({title,format},key)),
 article:(id:string)=>request<ArticleView>(`/articles/${id}`),
 save:(id:string,input:ArticleInput,key:string,signal?:AbortSignal)=>request<ArticleView>(`/articles/${id}`,{...post(input,key,"PUT"),signal}),
 render:(format:ArticleFormat,body:string,signal?:AbortSignal)=>request<ManuscriptDocument>("/manuscripts/render",{...post({format,body}),signal}),
 state:(article:Article,action:"archive"|"restore"|"status",status:string,key:string)=>request<Article>(`/articles/${article.id}/state`,post({version:article.version,action,status},key)),
 revisions:(id:string)=>request<{items:Revision[]}>(`/articles/${id}/revisions`),
 revise:(article:Article,message:string,key:string)=>request<Revision>(`/articles/${article.id}/revisions`,post({version:article.version,message},key)),
 revision:(id:string,number:number)=>request<Revision>(`/articles/${id}/revisions/${number}`),
 builds:(id:string)=>request<{items:Build[];builder:Builder}>(`/articles/${id}/builds`),
 build:(id:string,revision:number)=>request<Build>(`/articles/${id}/builds`,post({revision})),
 files:(archived=false)=>request<{items:ScienceFile[];usage:Usage}>(`/files${archived?"?archived=true":""}`),
 fileVersions:(id:string)=>request<{items:FileVersion[]}>(`/files/${id}/versions`),
 fileState:(id:string,action:"archive"|"restore")=>request<ScienceFile>(`/files/${id}/state`,post({action})),
 async upload(path:string,file:Blob,note:string,key:string):Promise<{file:ScienceFile;version:FileVersion}>{
  const query=new URLSearchParams({path,note});
  const response=await fetch(`/api/science-files/files?${query}`,{method:"POST",body:file,cache:"no-store",headers:{"Content-Type":file.type||"application/octet-stream","Idempotency-Key":key}});
  if(!response.ok){const body=await response.json().catch(()=>({}));throw new ResearchAPIError(response.status,body.error??"Upload failed")}
  return response.json();
 },
 bibliography:(archived=false)=>request<{items:BibEntry[]}>(`/bibliography${archived?"?archived=true":""}`),
 saveEntry:(input:BibInput,id?:string)=>request<BibEntry>(`/bibliography${id?"/"+id:""}`,post(input,undefined,id?"PUT":"POST")),
 entryState:(entry:BibEntry,action:"archive"|"restore")=>request<BibEntry>(`/bibliography/${entry.id}/state`,post({action,version:entry.version})),
 importBibTeX:(bibtex:string)=>request<ImportResult>("/bibliography/import",post({bibtex})),
 lookup:(doi:string)=>request<{entry:{cite_key:string;entry_type:string;fields:Record<string,string>};short:string;bibtex:string;source:string}>("/bibliography/lookup",post({doi})),
 verify:(id:string)=>request<BibEntry>(`/bibliography/${id}/verify`,post({})),
};

export const links={
 file:(id:string,version?:number)=>`/api/science-files/files/${id}/content${version?`?version=${version}`:""}`,
 export:(id:string,format:ArticleFormat,revision?:number)=>`/api/science-files/articles/${id}/export?${new URLSearchParams({format,revision:revision?String(revision):"draft"})}`,
 pdf:(article:string,build:string)=>`/api/science-files/articles/${article}/builds/${build}/pdf`,
 bibtex:()=>"/api/science-files/bibliography/export",
};

export function inputOf(a:Article):ArticleInput{
 return {version:a.version,title:a.title,abstract:a.abstract,authors:a.authors,keywords:a.keywords,attachments:a.attachments,body:a.body??"",engine:a.engine,study_id:a.study_id??"",publication_id:a.publication_id??""};
}

// ---- text helpers ----

export function citeSnippet(format:ArticleFormat,keys:string[]){return format==="latex"?`\\citep{${keys.join(",")}}`:`[${keys.map(k=>"@"+k).join("; ")}]`}

export function labelFor(path:string){return (path.split("/").pop()??"figure").replace(/\.[^.]+$/,"").toLowerCase().replace(/[^a-z0-9]+/g,"-").replace(/^-+|-+$/g,"")||"figure"}

export function figureSnippet(format:ArticleFormat,path:string){
 const label=labelFor(path);
 if(format==="latex")return `\\begin{figure}[htbp]\n  \\centering\n  \\includegraphics[width=0.7\\linewidth]{${path}}\n  \\caption{Describe what the figure shows.}\\label{fig:${label}}\n\\end{figure}\n`;
 return `![Describe what the figure shows.](${path}){#fig:${label} width=70%}\n`;
}

export function equationSnippet(format:ArticleFormat){return format==="latex"?"\\begin{equation}\\label{eq:name}\n  y = f(x)\n\\end{equation}\n":"$$\ny = f(x)\n$$ {#eq:name}\n"}

export function tableSnippet(format:ArticleFormat){return format==="latex"?"\\begin{table}[htbp]\n  \\centering\n  \\caption{Caption.}\\label{tbl:name}\n  \\begin{tabular}{lr}\n    \\toprule\n    Condition & Value \\\\\n    \\midrule\n    A & 0 \\\\\n    \\bottomrule\n  \\end{tabular}\n\\end{table}\n":"| Condition | Value |\n|-----------|------:|\n| A         | 0     |\n\nTable: Caption. {#tbl:name}\n"}

/** How long autosave waits before resending a draft that failed to save, or
 * null when resending the same text cannot succeed (the server refused it as
 * invalid, too large or forbidden). Network failures, timeouts, rate limits,
 * server errors and an expired session (401: the person may sign in again in
 * another tab) back off: 2 s, 4 s, 8 s … at most 30 s. */
export function saveRetryDelay(error:unknown,failures:number):number|null{
 if(error instanceof ResearchAPIError&&error.status>=400&&error.status<500&&![401,408,429].includes(error.status))return null;
 return Math.min(30_000,2_000*2**Math.max(0,failures-1));
}

/** Insert snippet over the selection, on its own lines when it is a block. */
export function insertText(text:string,start:number,end:number,snippet:string){
 const block=snippet.endsWith("\n");
 const before=text.slice(0,start),after=text.slice(end);let insert=snippet;
 if(block){if(before&&!before.endsWith("\n\n"))insert=(before.endsWith("\n")?"\n":"\n\n")+insert;if(after&&!after.startsWith("\n"))insert+="\n"}
 return {text:before+insert+after,cursor:before.length+insert.length};
}

export type DiffLine={kind:"same"|"add"|"del";text:string};

/** Line diff by longest common subsequence after trimming the shared ends. */
export function lineDiff(from:string,to:string,maxLines=2000):DiffLine[]{
 const a=from.split("\n"),b=to.split("\n");
 let head=0;while(head<a.length&&head<b.length&&a[head]===b[head])head++;
 let tail=0;while(tail<a.length-head&&tail<b.length-head&&a[a.length-1-tail]===b[b.length-1-tail])tail++;
 const x=a.slice(head,a.length-tail),y=b.slice(head,b.length-tail);
 const out:DiffLine[]=a.slice(0,head).map(text=>({kind:"same",text}));
 if(x.length>maxLines||y.length>maxLines){out.push(...x.map(text=>({kind:"del" as const,text})),...y.map(text=>({kind:"add" as const,text})))}
 else{
  const n=x.length,m=y.length,w=m+1,table=new Uint32Array((n+1)*w);
  for(let i=n-1;i>=0;i--)for(let j=m-1;j>=0;j--)table[i*w+j]=x[i]===y[j]?table[(i+1)*w+j+1]+1:Math.max(table[(i+1)*w+j],table[i*w+j+1]);
  let i=0,j=0;
  while(i<n||j<m){
   if(i<n&&j<m&&x[i]===y[j]){out.push({kind:"same",text:x[i]});i++;j++}
   else if(j<m&&(i===n||table[i*w+j+1]>=table[(i+1)*w+j])){out.push({kind:"add",text:y[j]});j++}
   else{out.push({kind:"del",text:x[i]});i++}
  }
 }
 out.push(...a.slice(a.length-tail).map(text=>({kind:"same" as const,text})));
 return out;
}

export function formatBytes(n:number){if(n<1024)return `${n} B`;if(n<1<<20)return `${(n/1024).toFixed(1)} KiB`;if(n<1<<30)return `${(n/(1<<20)).toFixed(1)} MiB`;return `${(n/(1<<30)).toFixed(2)} GiB`}
export const shortHash=(hash?:string|null)=>hash?hash.slice(0,12):"—";
export function pathFor(name:string,folder:string){
 const clean=name.normalize("NFKD").replace(/[\u0300-\u036f]/g,"").replace(/[^A-Za-z0-9._-]+/g,"-").replace(/^[-.]+/,"").slice(0,100)||"file";
 const dir=folder.split("/").map(s=>s.replace(/[^A-Za-z0-9._-]+/g,"-").replace(/^[-.]+/,"")).filter(Boolean).join("/");
 return dir?`${dir}/${clean}`:clean;
}
