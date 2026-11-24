"use client";
// Renders the server's parse of a Markdown article. Text always goes through
// React (never raw HTML); math goes through KaTeX with trust disabled, so
// \href, \url and HTML extensions cannot run.
import katex from "katex";
import "katex/dist/katex.min.css";
import {Fragment,memo,type CSSProperties,type ReactNode} from "react";
import {ImageOff} from "lucide-react";
import type {Author,BibEntry,ManuscriptDocument,MdNode,ScienceFile} from "../lib/manuscripts";
import {links} from "../lib/manuscripts";

export const MathTeX=memo(function MathTeX({tex,display}:{tex:string;display?:boolean}){
 const html=katex.renderToString(tex,{displayMode:!!display,throwOnError:false,trust:false,strict:"ignore",maxSize:50,maxExpand:1000,output:"htmlAndMathml"});
 return display?<span className="math-display" dangerouslySetInnerHTML={{__html:html}}/>:<span className="math-inline" dangerouslySetInnerHTML={{__html:html}}/>;
});

interface Ctx{entries:Map<string,BibEntry>;files:Map<string,ScienceFile>}

const plainBib=(value="")=>value.replace(/\\[a-zA-Z]+\s*/g,"").replace(/[{}]/g,"").replace(/~/g," ").replace(/--/g,"–");

function fileSource(url:string|undefined,ctx:Ctx){
 const file=url?ctx.files.get(url.replace(/^\.\//,"")):undefined;
 return file?links.file(file.id,file.version):undefined;
}

function inline(nodes:MdNode[]|undefined,ctx:Ctx):ReactNode[]{
 return (nodes??[]).map((n,i)=>{
  switch(n.t){
   case "text":return <Fragment key={i}>{n.text}</Fragment>;
   case "em":return <em key={i}>{inline(n.c,ctx)}</em>;
   case "strong":return <strong key={i}>{inline(n.c,ctx)}</strong>;
   case "del":return <del key={i}>{inline(n.c,ctx)}</del>;
   case "code":return <code key={i}>{n.text}</code>;
   case "math":return <MathTeX key={i} tex={n.text??""} display={n.display}/>;
   case "br":return <br key={i}/>;
   case "link":{
    const url=n.url??"";
    if(/^(https?:|mailto:)/i.test(url))return <a key={i} href={url} target="_blank" rel="noopener noreferrer nofollow">{inline(n.c,ctx)}</a>;
    if(url.startsWith("#"))return <a key={i} href={url}>{inline(n.c,ctx)}</a>;
    const src=fileSource(url,ctx);
    return src?<a key={i} href={src} target="_blank" rel="noopener">{inline(n.c,ctx)}</a>:<span key={i} className="broken-link">{inline(n.c,ctx)}</span>;
   }
   case "image":{const src=fileSource(n.url,ctx);return src?<img key={i} className="inline-image" src={src} alt={plainText(n.c)}/>:<span key={i} className="broken-link">[image: {n.url}]</span>}
   case "cite":{
    const labels=(n.keys??[]).map(k=>ctx.entries.get(k)?.short??`?${k}`);
    const missing=(n.keys??[]).some(k=>!ctx.entries.has(k));
    return <span key={i} className={`cite ${missing?"missing":""}`} title={(n.keys??[]).map(k=>"@"+k).join("; ")}>({n.prefix?n.prefix+" ":""}{labels.join("; ")}{n.suffix?", "+n.suffix:""})</span>;
   }
   case "ref":return <a key={i} className={`xref ${n.number?"":"missing"}`} href={`#${n.label}`}>{n.text??"?"}&nbsp;{n.number||"??"}</a>;
   case "fnref":return <sup key={i} className="fnref"><a href={`#fn-${n.label}`} id={`fnref-${n.label}`}>{n.number||"?"}</a></sup>;
   case "span":return <Fragment key={i}>{(n.c??[]).map((c,j)=><Fragment key={j}>{j>0&&"; "}{inline([c],ctx)}</Fragment>)}</Fragment>;
   default:return null;
  }
 });
}

export function plainText(nodes?:MdNode[]):string{return (nodes??[]).map(n=>n.t==="text"||n.t==="code"||n.t==="math"?n.text??"":plainText(n.c)).join("")}

function blocks(nodes:MdNode[]|undefined,ctx:Ctx,tight=false):ReactNode[]{
 return (nodes??[]).map((n,i)=>{
  const line={"data-line":n.line};
  switch(n.t){
   case "heading":{const level=Math.min((n.level??1)+1,6);const Tag=`h${level}` as "h2";return <Tag key={i} id={n.label} {...line}>{n.number&&<span className="section-number">{n.number}</span>}{inline(n.c,ctx)}</Tag>}
   case "paragraph":return tight?<Fragment key={i}>{inline(n.c,ctx)}</Fragment>:<p key={i} {...line}>{inline(n.c,ctx)}</p>;
   case "quote":return <blockquote key={i} {...line}>{blocks(n.c,ctx)}</blockquote>;
   case "list":{
    const items=(n.c??[]).map((item,j)=><li key={j} className={item.task?"task":undefined}>{item.task&&<input type="checkbox" checked={item.task==="done"} readOnly aria-label={item.task==="done"?"Done":"Open"}/>}{blocks(item.c,ctx,n.tight)}</li>);
    return n.ordered?<ol key={i} start={n.start} {...line}>{items}</ol>:<ul key={i} {...line}>{items}</ul>;
   }
   case "code":return <pre key={i} className="code-block" {...line}><code>{n.text}</code></pre>;
   case "math":return <div key={i} className="equation" id={n.label} {...line}><MathTeX tex={n.text??""} display/>{n.number&&<span className="equation-number">({n.number})</span>}</div>;
   case "figure":{
    const src=fileSource(n.url,ctx);const style:CSSProperties={width:n.width||"80%"};
    return <figure key={i} id={n.label} {...line}>{src?<img src={src} alt={plainText(n.caption)} style={style}/>:<div className="figure-missing" style={style}><ImageOff size={20}/><span>{/^https?:/i.test(n.url??"")?"Remote images are not loaded. Upload the image on the Files page.":`${n.url} is not in the project files.`}</span></div>}{(n.caption?.length??0)>0&&<figcaption>{n.number&&<b>Figure {n.number}. </b>}{inline(n.caption,ctx)}</figcaption>}</figure>;
   }
   case "table":{
    const [head,...rows]=n.c??[];const align=(c:number)=>({textAlign:(n.align?.[c]||undefined) as CSSProperties["textAlign"]});
    return <div key={i} className="table-scroll article-table" id={n.label} {...line}><table>{(n.caption?.length??0)>0&&<caption>{n.number&&<b>Table {n.number}. </b>}{inline(n.caption,ctx)}</caption>}{head&&<thead><tr>{(head.c??[]).map((cell,c)=><th key={c} style={align(c)}>{inline(cell.c,ctx)}</th>)}</tr></thead>}<tbody>{rows.map((row,r)=><tr key={r}>{(row.c??[]).map((cell,c)=><td key={c} style={align(c)}>{inline(cell.c,ctx)}</td>)}</tr>)}</tbody></table></div>;
   }
   case "hr":return <hr key={i}/>;
   default:return null;
  }
 });
}

export function ManuscriptPreview({title,authors,abstract,document,entries,files}:{title:string;authors:Author[];abstract:string;document:ManuscriptDocument;entries:BibEntry[];files:ScienceFile[]}){
 const ctx:Ctx={entries:new Map(entries.map(e=>[e.cite_key,e])),files:new Map(files.map(f=>[f.path,f]))};
 const cited=document.citations.map(k=>ctx.entries.get(k)).filter((e):e is BibEntry=>!!e).sort((a,b)=>a.short.localeCompare(b.short));
 return <article className="manuscript">
  <header><h1>{title}</h1>{authors.length>0&&<p className="manuscript-authors">{authors.map((a,i)=><span key={i}>{a.name}{a.affiliation&&<small> · {a.affiliation}</small>}{a.orcid&&<a href={`https://orcid.org/${a.orcid}`} target="_blank" rel="noopener noreferrer" className="orcid">ORCID</a>}</span>)}</p>}
  {abstract.trim()&&<section className="manuscript-abstract"><b>Abstract</b><p>{abstract}</p></section>}</header>
  {blocks(document.blocks,ctx)}
  {document.footnotes.length>0&&<section className="footnotes"><ol>{document.footnotes.map(f=><li key={f.label} id={`fn-${f.label}`}>{inline(f.c,ctx)} <a href={`#fnref-${f.label}`} aria-label="Back to text">↩</a></li>)}</ol></section>}
  {cited.length>0&&<section className="references"><h2>References</h2><ol>{cited.map(e=><li key={e.id}><b>{e.short}.</b> {plainBib(e.fields.title)}. {plainBib(e.fields.journal||e.fields.booktitle||e.fields.publisher)}{e.fields.doi&&<> <a href={`https://doi.org/${e.fields.doi}`} target="_blank" rel="noopener noreferrer">doi:{e.fields.doi}</a></>}</li>)}</ol></section>}
 </article>;
}
