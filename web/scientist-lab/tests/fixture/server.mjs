// Browser behavior fixture only: no database, model calls or scientific evidence.
import http from "node:http";
import { readFileSync } from "node:fs";
import { spawn } from "node:child_process";
const schema = JSON.parse(readFileSync("../../internal/science/schema.json", "utf8"));
const protocolID = "11111111-1111-4111-8111-111111111111";
const studyID = "22222222-2222-4222-8222-222222222222";
const hypothesisID = "33333333-3333-4333-8333-333333333333";
const runID = "44444444-4444-4444-8444-444444444444";
const record = (id,kind,title,data={}) => ({id,project_id:"fixture",ref:kind==="experiment"?"E-001":"SCI-001",kind,title,status:"ready",origin:"user",data,version:1,method_locked_at:null,method_hash:null,actor:"fixture",created_at:"2026-10-19T00:00:00Z",updated_at:"2026-10-19T00:00:00Z",archived_at:null});
let protocol, records;
const reset = () => {
  protocol = record(protocolID,"experiment","Versioned reference protocol",{
    study:studyID,hypothesis:hypothesisID,mode:"confirmatory",fixture:"reliability-v1",seed:23,fixture_failure:"agent_crash",
    ...Object.fromEntries(["question","independent_variables","dependent_variables","controls","confounders","randomization","sample_size","models","prompts","environment","tools","failure_conditions","analysis","exclusion_rules","stop_conditions","expected_outcome","falsification"].map(key=>[key,"UI fixture method description"])),
  });
  records = [protocol,record(studyID,"study","Fixture study"),record(hypothesisID,"hypothesis","Fixture hypothesis")];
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
const child=spawn("../node_modules/.bin/next",["dev","--hostname","127.0.0.1","--port","3610"],{env:{...process.env,JARVIS_API_URL:"http://127.0.0.1:3611",SCIENCE_PROJECT_ID:"fixture",SCIENCE_E2E:"1"},stdio:"inherit"});
const stop=()=>{child.kill("SIGTERM");api.close();};
process.on("SIGTERM",stop);process.on("SIGINT",stop);
child.on("exit",code=>{api.close();process.exit(code??0)});
