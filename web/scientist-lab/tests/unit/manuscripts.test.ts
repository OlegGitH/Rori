import {describe,it,expect,vi,afterEach} from "vitest";
import {createElement} from "react";
import {renderToStaticMarkup} from "react-dom/server";
import {citeSnippet,figureSnippet,insertText,lineDiff,manuscripts,pathFor,saveRetryDelay,type ManuscriptDocument} from "../../src/lib/manuscripts";
import {ResearchAPIError} from "../../src/lib/service";
import {binaryRule,jsonRule} from "../../src/lib/routes";
import {ManuscriptPreview} from "../../src/components/manuscript-preview";

afterEach(()=>vi.unstubAllGlobals());
const id="12345678-1234-1234-1234-123456789abc";

describe("proxy allow-list",()=>{
 it("forwards article, file and bibliography JSON calls with fitting limits",()=>{
  // The proxy must pass whatever the API accepts: 1 MiB of LaTeX doubles when JSON escapes its backslashes.
  const escaped=JSON.stringify({title:"t",body:"\\".repeat(1<<20),abstract:"a".repeat(10_000)}).length;
  expect(jsonRule("PUT",`articles/${id}`)?.limit).toBeGreaterThan(escaped);
  expect(jsonRule("POST","manuscripts/render")?.limit).toBeGreaterThan(escaped);
  expect(jsonRule("POST","bibliography/import")?.limit).toBeGreaterThan(JSON.stringify({bibtex:"\\".repeat(2<<20)}).length);
  expect(jsonRule("PUT",`articles/${id}`)?.limit).toBeGreaterThan(1_000_000);
  expect(jsonRule("POST","manuscripts/render")?.limit).toBeGreaterThan(1_000_000);
  expect(jsonRule("POST",`articles/${id}/builds`)?.timeout).toBeGreaterThan(90_000);
  expect(jsonRule("GET",`articles/${id}/revisions/12`)).not.toBeNull();
  expect(jsonRule("POST","bibliography/import")?.limit).toBeGreaterThan(2_000_000);
  expect(jsonRule("POST",`bibliography/${id}/verify`)).not.toBeNull();
  expect(jsonRule("GET","")).not.toBeNull();
 });
 it("keeps uploads and downloads off the JSON route and rejects other paths",()=>{
  expect(jsonRule("POST","files")).toBeNull();
  expect(jsonRule("GET",`files/${id}/content`)).toBeNull();
  expect(jsonRule("DELETE",`articles/${id}`)).toBeNull();
  expect(jsonRule("GET","articles/../../v1/users")).toBeNull();
  expect(jsonRule("GET",`articles/${id}/revisions/x`)).toBeNull();
  expect(binaryRule("POST","files")?.limit).toBe(25*1024*1024);
  expect(binaryRule("GET",`articles/${id}/builds/${id}/pdf`)).not.toBeNull();
  expect(binaryRule("GET",`articles/${id}/export`)).not.toBeNull();
  expect(binaryRule("POST",`files/${id}/content`)).toBeNull();
  expect(binaryRule("GET","files")).toBeNull();
 });
});

describe("article service",()=>{
 it("saves drafts with PUT and a stable operation key",async()=>{
  const fetcher=vi.fn().mockResolvedValue(new Response(JSON.stringify({article:{},document:{}})));vi.stubGlobal("fetch",fetcher);
  await manuscripts.save(id,{version:4,title:"T",abstract:"",authors:[],keywords:[],attachments:[],body:"x",engine:"pdflatex",study_id:"",publication_id:""},"key-1");
  const [url,init]=fetcher.mock.calls[0];
  expect(url).toBe(`/api/science/articles/${id}`);expect(init.method).toBe("PUT");expect(init.headers["Idempotency-Key"]).toBe("key-1");expect(JSON.parse(init.body).version).toBe(4);
 });
 it("uploads raw bytes through the binary route",async()=>{
  const fetcher=vi.fn().mockResolvedValue(new Response(JSON.stringify({file:{},version:{}}),{status:201}));vi.stubGlobal("fetch",fetcher);
  await manuscripts.upload("figures/a.png",new Blob(["png"],{type:"image/png"}),"first",  "key-2");
  const [url,init]=fetcher.mock.calls[0];
  expect(url).toBe("/api/science-files/files?path=figures%2Fa.png&note=first");expect(init.headers["Content-Type"]).toBe("image/png");expect(init.headers["Idempotency-Key"]).toBe("key-2");
 });
 it("surfaces conflicts with their status",async()=>{
  vi.stubGlobal("fetch",vi.fn().mockResolvedValue(new Response(JSON.stringify({error:"the article changed elsewhere"}),{status:409})));
  await expect(manuscripts.article(id)).rejects.toMatchObject({status:409,message:"the article changed elsewhere"});
 });
});

describe("editor helpers",()=>{
 it("diffs lines and keeps shared context",()=>{
  expect(lineDiff("a\nb\nc","a\nB\nc\nd")).toEqual([{kind:"same",text:"a"},{kind:"add",text:"B"},{kind:"del",text:"b"},{kind:"same",text:"c"},{kind:"add",text:"d"}]);
  expect(lineDiff("same","same").every(l=>l.kind==="same")).toBe(true);
 });
 it("places block snippets on their own lines",()=>{
  expect(insertText("Intro.\nMore.",6,6,"$$\nx\n$$\n").text).toBe("Intro.\n\n$$\nx\n$$\n\nMore.");
  expect(insertText("See  now",4,4,"[@a]")).toEqual({text:"See [@a] now",cursor:8});
 });
 it("writes citations and figures for each format",()=>{
  expect(citeSnippet("markdown",["a","b"])).toBe("[@a; @b]");expect(citeSnippet("latex",["a","b"])).toBe("\\citep{a,b}");
  expect(figureSnippet("markdown","figures/Main Plot.png")).toContain("{#fig:main-plot width=70%}");
  expect(figureSnippet("latex","figures/plot.png")).toContain("\\includegraphics[width=0.7\\linewidth]{figures/plot.png}");
 });
 it("turns file names into safe project paths",()=>{
  expect(pathFor("Résumé final (2).PDF","data/../figures")).toBe("data/figures/Resume-final-2-.PDF");
  expect(pathFor(".hidden","")).toBe("hidden");
 });
});

describe("preview safety",()=>{
 const doc:ManuscriptDocument={blocks:[
  {t:"heading",level:1,number:"1",label:"sec:a",c:[{t:"text",text:"Intro <script>alert(1)</script>"}]},
  {t:"paragraph",c:[{t:"link",url:"javascript:alert(1)",c:[{t:"text",text:"bad"}]},{t:"text",text:" "},{t:"math",text:"\\href{javascript:alert(1)}{x}"},{t:"cite",keys:["k"]},{t:"ref",label:"sec:a",text:"Section",number:"1"}]},
  {t:"figure",url:"https://tracker.example/pixel.png",caption:[{t:"text",text:"Remote"}]},
 ],footnotes:[],outline:[],citations:["k"],files:[],diagnostics:[],words:3};
 const html=renderToStaticMarkup(createElement(ManuscriptPreview,{title:"T",authors:[],abstract:"",document:doc,entries:[],files:[]}));
 it("escapes text and never links javascript:",()=>{
  expect(html).not.toContain("<script>");expect(html).toContain("&lt;script&gt;");
  expect(html).not.toMatch(/href="javascript:/i);
 });
 it("renders math without trusted commands",()=>{expect(html).toContain("katex");expect(html).not.toMatch(/<a[^>]+javascript/i)});
 it("does not load remote images and flags unknown citations",()=>{
  expect(html).not.toContain("tracker.example/pixel.png\"");expect(html).toContain("Remote images are not loaded");
  expect(html).toContain("cite missing");expect(html).toContain("?k");
 });
});

import {readFileSync} from "node:fs";
describe("preview of the parser's golden document",()=>{
 const golden=JSON.parse(readFileSync(new URL("../fixture/article.document.json",import.meta.url),"utf8")) as ManuscriptDocument;
 const entry={id:"e",project_id:"p",cite_key:"smith2020",entry_type:"article",fields:{title:"Delegated authority",journal:"J"},paper_id:null,doi_status:"unchecked" as const,doi_checked_at:null,doi_record:null,version:1,short:"Smith et al., 2020",bibtex:"",actor:"a",created_at:"",updated_at:"",archived_at:null};
 const file={id:"f",project_id:"p",path:"figures/result.png",description:"",version:2,sha256:"",bytes:1,media_type:"image/png",actor:"a",created_at:"",updated_at:"",archived_at:null};
 const html=renderToStaticMarkup(createElement(ManuscriptPreview,{title:"T",authors:[{name:"A",orcid:"0000-0002-1825-0097"}],abstract:"Short.",document:golden,entries:[entry],files:[file]}));
 it("renders every block the Go parser emits",()=>{
  for(const part of ["section-number","Figure 1. </b>","Table 1. </b>","(1)</span>","<ol","<blockquote","<pre class=\"code-block\"","type=\"checkbox\"","(Smith et al., 2020)","id=\"fn-scope\"","References"])expect(html).toContain(part);
 });
 it("pins figures to the file version",()=>expect(html).toContain("/api/science-files/files/f/content?version=2"));
 it("resolves cross-references to numbers",()=>{expect(html).toMatch(/Figure 1<\/a>/);expect(html).toMatch(/Equation 1<\/a>/)});
});

describe("autosave retry policy",()=>{
 it("backs off on network and server failures and stops on refusals",()=>{
  expect(saveRetryDelay(new TypeError("fetch failed"),1)).toBe(2000);
  expect(saveRetryDelay(new ResearchAPIError(503,"down"),3)).toBe(8000);
  expect(saveRetryDelay(new ResearchAPIError(429,"slow down"),10)).toBe(30_000);
  expect(saveRetryDelay(new ResearchAPIError(408,"timeout"),1)).toBe(2000);
  expect(saveRetryDelay(new ResearchAPIError(401,"signed out"),2)).toBe(4000);
  for(const status of [400,403,404,413])expect(saveRetryDelay(new ResearchAPIError(status,"no"),1)).toBeNull();
 });
});
