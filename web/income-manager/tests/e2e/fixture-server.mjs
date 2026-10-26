// Explicit browser fixture. Real PostgreSQL isolation and idempotency are tested in Go.
import http from 'node:http';
import {spawn} from 'node:child_process';
const opportunity={id:'idea-1',ref:'INP-001',project_id:'fixture',title:'Original educational Reels',created_at:'2026-10-17T00:00:00Z',content:{category:'content',description:'An original content pilot for a small business niche.',audience:'Local businesses',monetization:'Original video package',units_low:0,units_high:4,price_pln:300,monthly_cost_pln:50,startup_cost_pln:100,weekly_hours:5,first_income:'1–3 months, uncertain',assumptions:'Four paying clients is an untested hypothesis.',risks:'No buyers, rights restrictions, high delivery effort.',agents:['Research','Drafting','Critic'],steps:['Validate demand','Prepare original assets','Request publication approval'],requirements:['Owner account and approval'],sources:['https://support.google.com/youtube/answer/72851'],origin:'starter'}};
const board={opportunities:[opportunity],work:[],usage:{totals:{total_tokens:0,estimated_cost_usd:0,unpriced_input_tokens:0,unpriced_output_tokens:0},orchestration:{orchestrator:'Rori',workflow_engine:'Temporal'}},actual_revenue_pln:null,execution_mode:'validation_and_drafts'};
const api=http.createServer(async(req,res)=>{
 res.setHeader('Content-Type','application/json');
 if(req.headers.authorization!=='Bearer fixture'){res.writeHead(401).end(JSON.stringify({error:'Unauthenticated'}));return;}
 const send=(body,status=200)=>res.writeHead(status).end(JSON.stringify(body));
 if(req.url==='/v1/auth/me')return send({id:'fixture-owner',role:'admin'});
 if(req.url==='/v1/projects/fixture/site-access')return send({project_id:'fixture',require_auth:true});
 if(req.url==='/v1/projects/fixture/income')return send(board);
 if(req.url==='/v1/projects/fixture/income/research'){
  if(!board.work.some(work=>work.id==='research-1'))board.work.push({id:'research-1',ref:'TSK-002',title:'Saved opportunity research',kind:'research',opportunity_id:'',run_id:'',status:'not_started',answer:'',error:'',created_at:'2026-10-19T00:00:00Z'});
  return send({error:'Fixture admission unavailable; research task saved'},503);
 }
 if(req.url==='/v1/projects/fixture/income/work/research-1/start'){
  const work=board.work.find(work=>work.id==='research-1');
  if(!work)return send({error:'Not found'},404);
  work.run_id='research-run-1';work.status='queued';
  return send({work_id:work.id,run_id:work.run_id,status:work.status},202);
 }
 if(req.url==='/v1/projects/fixture/income/opportunities/idea-1/implement'){
  if(!board.work.length)board.work.push({id:'work-1',ref:'TSK-001',title:'Validate original Reels',kind:'implementation',opportunity_id:'idea-1',run_id:'run-1',status:'queued',answer:'',error:'',created_at:'2026-10-17T00:00:00Z'});
  return send({work_id:'work-1',run_id:'run-1',status:'queued'},202);
 }
 send({error:'Fixture route not found'},404);
});
api.listen(3601,'127.0.0.1');
const child=spawn('../node_modules/.bin/next',['dev','--hostname','127.0.0.1','--port','3502'],{env:{...process.env,JARVIS_API_URL:'http://127.0.0.1:3601',INCOME_PROJECT_ID:'fixture',INCOME_E2E:'1'},stdio:'inherit'});
const stop=()=>{child.kill('SIGTERM');api.close();};process.on('SIGTERM',stop);process.on('SIGINT',stop);child.on('exit',code=>{api.close();process.exit(code??0)});
