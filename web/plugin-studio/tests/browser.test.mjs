import {test} from 'node:test';
import assert from 'node:assert/strict';
import {once} from 'node:events';
import {writeFile,mkdir} from 'node:fs/promises';
import {createApp} from '../build/server.mjs';
import {starterIdeas} from '../build/starters.mjs';
import {chromium} from '../../node_modules/playwright/index.mjs';
const output=process.env.PLUGIN_REPORT_DIR??'../../artifacts/agent-plugin-studio-20261021';

test('browser fixture: ideas, frozen task prompt, native proposal import, viewer permissions and mobile',async t=>{
 const project='fixture-project';const records=starterIdeas.map((idea,index)=>({id:'idea-'+index,ref:'WRK-'+index,kind:'input',title:idea.title,project_id:project,run_id:null,status:'saved',created_at:'2026-10-21T10:00:00Z',brief:{source:'agent-plugin-studio/idea/v1',content:JSON.stringify(idea.spec),context:''}}));const runs=[],aliens=[];const agents=[{id:'fixture-codex',name:'Signed-in fixture Codex',status:'active',project_ids:[project],runtime:'codex',model:''}];const keys=new Map();let modelSubmissions=0,failBoard=false;
 const fetcher=async(input,options={})=>{
  const url=new URL(String(input));const path=url.pathname;const body=options.body?JSON.parse(options.body):null;const token=options.headers?.Authorization??'';
  if(path==='/v1/auth/me')return Response.json({id:'owner',name:'Fixture operator',role:token.includes('viewer')?'viewer':'admin',organization_id:'fixture-org'});
  if(path.endsWith('/site-access'))return Response.json({allowed:true});
  if(path==='/v1/projects/'+project)return failBoard?Response.json({error:'Unavailable'},{status:503}):Response.json({id:project,ref:'PRJ-FIXTURE',title:'Agent Plugin Studio',version:'0.1.0'});
  if(path.endsWith('/usage'))return Response.json({totals:{total_tokens:0,estimated_cost_usd:0}});
  if(path==='/v1/alien-agents')return Response.json(agents);
  if(path==='/v1/alien-tasks'&&options.method==='POST'){const task={...body,id:'alien-'+aliens.length,ref:'ALT-'+aliens.length,status:'queued'};aliens.push(task);return Response.json({id:task.id},{status:201});}
  if(path==='/v1/alien-tasks')return Response.json(aliens);
  if(path==='/v1/runs'&&options.method==='POST'){modelSubmissions++;const work=records.find(record=>record.id===body.work_id);const previous=runs.find(run=>run.id===work.run_id);if(previous)return Response.json(previous);const run={id:'run-'+work.id,project_id:project,status:'completed',answer:JSON.stringify({ideas:[starterIdeas[0]]}),error:''};runs.push(run);work.run_id=run.id;work.status='completed';return Response.json(run,{status:202});}
  if(path==='/v1/runs')return Response.json(runs);
  if(path.startsWith('/v1/runs/'))return Response.json(runs.find(run=>run.id===path.split('/').at(-1)));
  if(path==='/v1/work-items'&&options.method==='POST'){const key=options.headers['Idempotency-Key'];if(keys.has(key))return Response.json(keys.get(key));const row={...body,id:'work-'+records.length,ref:'WRK-'+records.length,run_id:null,status:'saved',created_at:'2026-10-21T10:00:00Z'};records.push(row);keys.set(key,row);return Response.json(row,{status:201});}
  if(path==='/v1/work-items')return Response.json(records);
  if(path.startsWith('/v1/work-items/'))return Response.json(records.find(record=>record.id===path.split('/').at(-1)));
  return Response.json({error:'Not found'},{status:404});
 };
 const server=createApp({projectID:project,fetcher,publicURL:'http://127.0.0.1:3811',directory:new URL('../build/public/',import.meta.url).pathname});server.listen(3811,'127.0.0.1');await once(server,'listening');t.after(()=>{server.closeAllConnections();server.close()});
 const browser=await chromium.launch({headless:true});t.after(()=>browser.close());const context=await browser.newContext({viewport:{width:1500,height:1050}});const page=await context.newPage();const errors=[];page.on('pageerror',error=>errors.push(error.message));page.setDefaultTimeout(10000);
 await page.goto('http://127.0.0.1:3811');await page.getByLabel('Personal access token').fill('owner-fixture-token');await page.getByRole('button',{name:'Open Plugin Studio'}).click();await page.locator('.idea-card').first().waitFor();assert.equal(await page.locator('.idea-card').count(),6);assert.equal(await page.evaluate(()=>document.cookie),'');
 await page.locator('.idea-card').first().getByRole('button',{name:'Implement',exact:true}).click();const modal=page.getByRole('dialog');await modal.getByLabel('Implementation prompt').fill('Build only the scoped read-only health checker. Preserve my exact prompt.');await modal.getByRole('button',{name:'Create implementation task'}).click();await page.getByRole('button',{name:/^Agent work/}).click();await page.locator('.work-card').waitFor();assert.equal(modelSubmissions,0);assert.match(records.at(-1).brief.context,/Preserve my exact prompt/);await page.getByText('saved',{exact:true}).waitFor();
 await page.getByRole('button',{name:'Research opportunities',exact:true}).click();assert.equal(await page.getByLabel('Research execution').inputValue(),'alien');await page.getByLabel('Research execution').selectOption('rori_plan');await page.getByRole('dialog').getByRole('button',{name:'Start research'}).click();await page.getByText('plan ready',{exact:true}).waitFor();assert.equal(modelSubmissions,1);await page.getByRole('button',{name:'Save proposal as idea'}).click();assert.equal(JSON.parse(records.at(-1).brief.content).origin,'ai_proposal');assert.equal(JSON.parse(records.at(-1).brief.content).source_run_id,runs[0].id);
 await page.getByRole('button',{name:'Research opportunities',exact:true}).click();await page.getByRole('dialog').getByLabel('Research collaborator').selectOption('fixture-codex');await page.getByRole('dialog').getByRole('button',{name:'Start research'}).click();await page.getByText('queued',{exact:true}).waitFor();assert.equal(aliens.length,1);assert.equal(modelSubmissions,1);assert.equal(JSON.parse(records.at(-1).brief.content).lane,'alien');assert.equal(await page.locator('.work-card small').filter({hasText:/ · alien$/}).count()>0,true);
 await page.getByRole('button',{name:'New plugin idea',exact:true}).click();await page.getByRole('dialog').getByLabel('Plugin name').fill('Never save this canceled draft');await page.keyboard.press('Escape');assert.equal(await page.getByRole('dialog').count(),0);
 await page.getByRole('button',{name:'Ideas & opportunities'}).click();await page.locator('.idea-card').first().waitFor();assert.equal(await page.locator('.idea-card').count(),7);
 failBoard=true;await page.getByRole('button',{name:'Refresh saved board'}).click();await page.getByRole('alert').filter({hasText:'last saved board'}).waitFor();assert.equal(await page.locator('.idea-card').count(),7);failBoard=false;
 await page.setViewportSize({width:390,height:844});assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),true);await mkdir(output,{recursive:true});await page.screenshot({path:output+'/fixture-mobile.png',fullPage:true});
 const denied=await context.request.post('http://127.0.0.1:3811/api/research',{headers:{Origin:'https://other.invalid'},data:{goal:'Do not run',operation_key:'bad-origin'}});assert.equal(denied.status(),403);assert.equal(modelSubmissions,1);
 const viewer=await browser.newContext();const viewerPage=await viewer.newPage();await viewerPage.goto('http://127.0.0.1:3811');await viewerPage.getByLabel('Personal access token').fill('viewer-fixture-token');await viewerPage.getByRole('button',{name:'Open Plugin Studio'}).click();await viewerPage.locator('.idea-card').first().waitFor();assert.equal(await viewerPage.getByRole('button',{name:'New plugin idea',exact:true}).isDisabled(),true);assert.equal(await viewerPage.locator('.idea-card').first().getByRole('button',{name:'Implement',exact:true}).isDisabled(),true);await viewer.close();assert.deepEqual(errors,[]);
 await writeFile(output+'/fixture-browser.json',JSON.stringify({passed:true,fixture_only:true,initial_ideas:6,task_only_model_submissions:0,explicit_research_submissions:1,proposal_import:true,alien_research_without_api:true,default_research_lane:'alien',frozen_prompt:true,viewer_controls:true,stale_data_notice:true,mobile_overflow:false,page_errors:errors},null,2));
});
