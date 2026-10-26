import {chromium} from '../web/node_modules/playwright/index.mjs';
import {createProjectApp} from '../web/fly-brain/server.mjs';
import {writeFile} from 'node:fs/promises';
const token=process.env.JARVIS_E2E_TOKEN,project=process.env.FLY_E2E_PROJECT_ID;
if(!token||!project)throw Error('Configure an isolated saved project and test token privately.');
const server=createProjectApp({projectID:project,apiOrigin:'http://127.0.0.1:8080',publicURL:'http://127.0.0.1:3201'});
await new Promise(r=>server.listen(3201,'127.0.0.1',r));
const browser=await chromium.launch({headless:true});
try{
 const contexts=[];
 for(let n=0;n<2;n++){
  const context=await browser.newContext({baseURL:'http://127.0.0.1:3201',serviceWorkers:'block'});contexts.push(context);
  const page=await context.newPage();page.setDefaultTimeout(15000);await page.goto('/login');await page.getByLabel('Personal access token').fill(token);await page.getByRole('button',{name:'Sign in',exact:true}).click();await page.waitForURL('http://127.0.0.1:3201/');
 }
 const get=async c=>{const r=await c.request.get('http://127.0.0.1:3201/api/workspace');if(!r.ok())throw Error('Workspace read failed.');return r.json();};
 const first=await get(contexts[0]);if(first.version!==0||first.ideas.length)throw Error('Private workspace was seeded without authority.');
 const idea={id:'explicit-acceptance',title:'Explicit persistence acceptance fixture',shortDescription:'A test of saved ideas, not a neuroscience result.',status:'Not started',phase:'Learn',category:'Research',tags:['fixture'],dependencies:[]};
 const body={base_version:0,operation_key:'live-acceptance-once',ideas:[idea]};
 const put=async(c,data)=>c.request.put('http://127.0.0.1:3201/api/workspace',{headers:{Origin:'http://127.0.0.1:3201','Content-Type':'application/json'},data});
 const saved=await put(contexts[0],body);if(!saved.ok())throw Error('Explicit workspace save failed.');
 const second=await get(contexts[1]);if(second.version!==1||second.ideas[0].title!==idea.title)throw Error('Second browser did not recover PostgreSQL data.');
 const repeat=await put(contexts[0],body);if(!repeat.ok()||(await repeat.json()).version!==1)throw Error('Lost-ack replay duplicated version.');
 const conflict=await put(contexts[1],{...body,operation_key:'stale-second-browser'});if(conflict.status()!==409)throw Error('Lost update not denied.');
 const csrf=await contexts[0].request.put('http://127.0.0.1:3201/api/workspace',{headers:{Origin:'https://untrusted.example'},data:body});if(csrf.status()!==403)throw Error('Cross-origin save admitted.');
 await writeFile(new URL('../artifacts/portfolio-execution-20261019/fly-live.json',import.meta.url),JSON.stringify({passed:true,project_id:project,isolated_fixture:true,two_independent_browsers:true,server_version:second.version,idempotent_replay:true,stale_write_denied:true,cross_origin_denied:true,model_calls:0},null,2));
 console.log('Real Fly PostgreSQL/BFF acceptance passed: two browsers, replay, stale-write and CSRF denial.');
 for(const c of contexts)await c.close();
}finally{await browser.close();server.closeAllConnections();await new Promise(r=>server.close(r));}
