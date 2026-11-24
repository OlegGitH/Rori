// Browser behavior fixture only: no database, model calls or scientific evidence.
import http from "node:http";
import { readFileSync } from "node:fs";
import { spawn } from "node:child_process";
import { createHash } from "node:crypto";
const schema = JSON.parse(readFileSync("../../internal/science/schema.json", "utf8"));
const protocolID = "11111111-1111-4111-8111-111111111111";
const studyID = "22222222-2222-4222-8222-222222222222";
const hypothesisID = "33333333-3333-4333-8333-333333333333";
const runID = "44444444-4444-4444-8444-444444444444";
const record = (id,kind,title,data={}) => ({id,project_id:"fixture",ref:kind==="experiment"?"E-001":"SCI-001",kind,title,status:"ready",origin:"user",data,version:1,method_locked_at:null,method_hash:null,actor:"fixture",created_at:"2026-10-19T00:00:00Z",updated_at:"2026-10-19T00:00:00Z",archived_at:null});
// Articles, files and bibliography (0.3). The preview is the real Go parse
// of article.md, kept current by TestPreviewFixtureMatchesParser.
const articleID = "55555555-5555-4555-8555-555555555555";
const fileID = "66666666-6666-4666-8666-666666666666";
const entryID = "77777777-7777-4777-8777-777777777777";
const articleSource = readFileSync("tests/fixture/article.md", "utf8");
const articleDocument = JSON.parse(readFileSync("tests/fixture/article.document.json", "utf8"));
const png = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==", "base64");
const sha = (value) => createHash("sha256").update(value).digest("hex");
const stamp = "2026-11-23T10:00:00Z";
const entry = {id:entryID,project_id:"fixture",cite_key:"smith2020",entry_type:"article",fields:{author:"Smith, John and Doe, Jane and Roe, Richard",title:"Delegated authority in agent systems",journal:"Journal of Fixtures",year:"2020",doi:"10.1000/fixture.1"},paper_id:null,doi_status:"unchecked",doi_checked_at:null,doi_record:null,version:1,short:"Smith et al., 2020",bibtex:"@article{smith2020,\n  title = {Delegated authority in agent systems},\n}\n",actor:"fixture",created_at:stamp,updated_at:stamp,archived_at:null};
const file = {id:fileID,project_id:"fixture",path:"figures/result.png",description:"",version:1,sha256:sha(png),bytes:png.length,media_type:"image/png",actor:"fixture",created_at:stamp,updated_at:stamp,archived_at:null};
let article, revisions;
const resetManuscripts = () => {
  article = {id:articleID,project_id:"fixture",ref:"ART-0001",title:"Origin-bound authority",format:"markdown",status:"draft",abstract:"We test whether binding effects to their origin removes unauthorized effects.",authors:[{name:"Fixture Author",affiliation:"Fixture Lab",orcid:"0000-0002-1825-0097"}],keywords:["agents"],attachments:[],body:articleSource,engine:"pdflatex",study_id:null,publication_id:null,version:1,revision:0,body_bytes:articleSource.length,actor:"fixture",created_at:stamp,updated_at:stamp,archived_at:null};
  revisions = [];
};
const manuscriptRoute = (req, raw, send, base) => {
  const a = `${base}/articles/${articleID}`, url = req.url.split("?")[0], m = req.method;
  const json = () => JSON.parse(raw.toString() || "{}");
  const view = () => ({article, document: articleDocument});
  if (url === `${base}/articles` && m === "GET") return send({items: [{...article, body: undefined}]});
  if (url === a && m === "GET") return send(view());
  if (url === a && m === "PUT") {
    const body = json();
    if (body.version !== article.version) return send({error: `the article changed elsewhere (now version ${article.version}); reload to continue`}, 409);
    Object.assign(article, {title: body.title, abstract: body.abstract, authors: body.authors, keywords: body.keywords, attachments: body.attachments, body: body.body, engine: body.engine, version: article.version + 1, body_bytes: Buffer.byteLength(body.body)});
    return send(view());
  }
  if (url === `${base}/manuscripts/render` && m === "POST") return send({...articleDocument, words: json().body.split(/\s+/).filter(Boolean).length});
  if (url === `${a}/builds` && m === "GET") return send({items: [], builder: {available: false, kind: "", offline: false}});
  if (url === `${a}/revisions` && m === "GET") return send({items: revisions.map(r => ({...r, body: undefined}))});
  if (url === `${a}/revisions` && m === "POST") {
    const body = json();
    if (body.version !== article.version) return send({error: "the article changed elsewhere"}, 409);
    if (revisions[0]?.body === article.body) return send({error: `nothing changed since revision ${article.revision}`}, 409);
    article.revision++;
    const r = {id: `rev-${article.revision}`, article_id: articleID, number: article.revision, title: article.title, format: "markdown", abstract: article.abstract, authors: article.authors, keywords: article.keywords, attachments: [], engine: "pdflatex", body: article.body, body_sha256: sha(article.body), bibliography: [{cite_key: "smith2020", bibtex: entry.bibtex}], files: [{path: file.path, version: 1, sha256: file.sha256, bytes: file.bytes}], diagnostics: [], content_sha256: sha(JSON.stringify(article)), message: body.message, actor: "fixture", created_at: stamp};
    revisions.unshift(r);
    return send({...r, body: undefined}, 201);
  }
  if (url.startsWith(`${a}/revisions/`) && m === "GET") return send(revisions.find(r => String(r.number) === url.split("/").pop()) ?? {error: "record not found"}, revisions.length ? 200 : 404);
  if (url === `${base}/bibliography` && m === "GET") return send({items: [entry]});
  if (url === `${base}/files` && m === "GET") return send({items: [file], usage: {bytes: file.bytes, quota: 1 << 30, files: 1}});
  if (url === `${base}/files/${fileID}/versions` && m === "GET") return send({items: [{id: "v1", file_id: fileID, number: 1, sha256: file.sha256, bytes: file.bytes, media_type: "image/png", note: "", actor: "fixture", created_at: stamp}]});
  if (url === `${base}/files/${fileID}/content` && m === "GET") return "png";
  return null;
};
let protocol, records;
const reset = () => {
  protocol = record(protocolID,"experiment","Versioned reference protocol",{
    study:studyID,hypothesis:hypothesisID,mode:"confirmatory",fixture:"reliability-v1",seed:23,fixture_failure:"agent_crash",
    ...Object.fromEntries(["question","independent_variables","dependent_variables","controls","confounders","randomization","sample_size","models","prompts","environment","tools","failure_conditions","analysis","exclusion_rules","stop_conditions","expected_outcome","falsification"].map(key=>[key,"UI fixture method description"])),
  });
  records = [protocol,record(studyID,"study","Fixture study"),record(hypothesisID,"hypothesis","Fixture hypothesis")];
  resetManuscripts();
};
reset();
const api = http.createServer(async(req,res)=>{
  res.setHeader("Content-Type","application/json");
  const send=(body,status=200)=>res.writeHead(status).end(JSON.stringify(body));
  if(req.headers.authorization!=="Bearer fixture")return send({error:"Unauthenticated"},401);
  if(req.url==="/fixture/reset"&&req.method==="POST"){reset();return send({ok:true});}
  if(req.url==="/v1/auth/me")return send({id:"fixture-owner",role:"admin"});
  const base="/v1/projects/fixture/science";
  if(req.url===base)return send({schema,records,relations:[],counts:{experiment:{ready:1}},capabilities:{local_fixtures:true,external_agent_runner:false}});
  if(req.url===`${base}/records/${runID}/trials`)return send({items:[]});
  if(req.url===`${base}/records/${protocolID}`&&req.method==="GET")return send(protocol);
  const chunks=[];for await(const chunk of req)chunks.push(chunk);
  const handled=manuscriptRoute(req,Buffer.concat(chunks),send,base);
  if(handled==="png"){res.setHeader("Content-Type","image/png");return res.writeHead(200).end(png);}
  if(handled!==null)return;
  const body=JSON.parse(Buffer.concat(chunks).toString()||"{}");
  if(req.url===`${base}/records/${protocolID}`&&req.method==="PUT"){
    if(body.base_version!==protocol.version)return send({error:"record changed"},409);
    Object.assign(protocol,{title:body.title,status:body.status,data:body.data,version:protocol.version+1});
    return send(protocol);
  }
  if(req.url===`${base}/records/${protocolID}/state`&&req.method==="POST"){
    if(body.version!==protocol.version||body.action!=="lock")return send({error:"record changed"},409);
    protocol.version++;protocol.method_locked_at="2026-10-19T00:00:01Z";protocol.method_hash="fixture-only-hash";
    return send(protocol);
  }
  if(req.url===`${base}/records/${protocolID}/fixture`&&req.method==="POST"){
    if(body.version!==protocol.version||protocol.method_locked_at&&body.failure!==protocol.data.fixture_failure)return send({error:"failure setting differs from locked method"},409);
    const run=record(runID,"experiment_run","Completed local fixture",{experiment:protocolID,failure:body.failure});
    records.push(run);return send(run,201);
  }
  return send({error:"Fixture route not found"},404);
});
api.listen(3611,"127.0.0.1");
const child=spawn("../node_modules/.bin/next",["dev","--hostname","127.0.0.1","--port","3610"],{env:{...process.env,RORI_API_URL:"http://127.0.0.1:3611",SCIENCE_PROJECT_ID:"fixture",SCIENCE_E2E:"1"},stdio:"inherit"});
const stop=()=>{child.kill("SIGTERM");api.close();};
process.on("SIGTERM",stop);process.on("SIGINT",stop);
child.on("exit",code=>{api.close();process.exit(code??0)});
