import test from 'node:test';
import assert from 'node:assert/strict';
import net from 'node:net';
import {chromium} from '@playwright/test';
import {createServer} from '../server.mjs';

async function fixture({role='admin',publicSite=false,failuresUnavailable=false}={}) {
 const probe=net.createServer();await new Promise(resolve=>probe.listen(0,'127.0.0.1',resolve));const port=probe.address().port;await new Promise(resolve=>probe.close(resolve));const origin=`http://127.0.0.1:${port}`;
 const state={decoys:[],writes:0,decisions:[]};
 const fetcher=async(url,init={})=>{
  const path=new URL(url).pathname,method=init.method??'GET';let status=200,data;
  if(path.endsWith('/policy'))data={require_auth:!publicSite};
  else if(path.endsWith('/cyberguard-coverage'))data={techniques:[]};
  else if(path==='/v1/auth/me')data={id:'fixture',name:'Fixture',role};
  else if(path==='/v1/cyberguard/overview')data={assets:[],hypotheses:[],techniques:[],telemetry_kinds:[],hypothesis_fields:['support'],honeytokens:state.decoys,findings:{identity:{high:2},authority:{medium:3},honeytoken:{critical:1}},auth_failures_24h:0,firewall_mode:'flag',egress_enforced:false,last_scan:null};
  else if(path==='/v1/cyberguard/investigations')data={tasks:[],agents:[{id:'fixture-agent',ref:'ALN-FIXTURE',name:'Fixture',runtime:'test'}]};
  else if(path==='/v1/cyberguard/collectors')data=[];
  else if(path==='/v1/cyberguard/cases')data=[{id:'case',ref:'CAS-FIXTURE',title:'Synthetic fixture',status:'open',observation_ids:['observation'],evidence_id:'evidence'}];
  else if(path==='/v1/cyberguard/receipts')data=[];
  else if(path==='/v1/cyberguard/responses')data=[{id:'response',ref:'RSP-FIXTURE',action:'block_ip',address:'192.0.2.10',status:'pending',synthetic:true,duration_seconds:60,approval_id:'approval',proposal_hash:'exact-fixture-hash',asset_id:'asset',created_at:null,expires_at:null,active_until:null}];
  else if(path==='/v1/cyberguard/responses/response/decision'){state.decisions.push(JSON.parse(init.body));data={status:'approved'};}
  else if(path==='/v1/cyberguard/auth-failures'){data=failuresUnavailable?{error:'source unavailable'}:[];status=failuresUnavailable?503:200;}
  else if(path==='/v1/cyberguard/honeytokens'&&method==='POST'){state.writes++;const row={id:'fixture-decoy',ref:'HNY-FIXTURE',label:'Fixture',placement:'test',trips:0,revoked_at:null};state.decoys=[row];status=201;data={...row,token:'jv_pat_fixture_not_a_real_credential'};}
  else{status=404;data={error:'fixture route absent'};}
  return new Response(JSON.stringify(data),{status,headers:{'Content-Type':'application/json'}});
 };
 const server=createServer({projectID:'fixture-project',apiOrigin:'http://api.fixture.test',publicURL:origin,fetcher});await new Promise(resolve=>server.listen(port,'127.0.0.1',resolve));const browser=await chromium.launch({headless:true});const context=await browser.newContext(),page=await context.newPage();
 return {origin,state,page,context,async login(){const r=await context.request.post(origin+'/login',{headers:{Origin:origin},form:{token:'fixture-token-not-a-real-credential'},maxRedirects:0});assert.equal(r.status(),303);},async close(){await browser.close();await new Promise(resolve=>server.close(resolve));}};
}

test('tabs show one panel and nonzero severity totals render correctly',async()=>{const f=await fixture();try{await f.login();await f.page.goto(f.origin);await f.page.locator('#overview .cards').waitFor();assert.equal(await f.page.locator('#overview .card').nth(2).locator('.big').innerText(),'6');await f.page.locator('[data-tab=hypotheses]').click();assert.equal(await f.page.locator('.panel:visible').count(),1);assert.equal(await f.page.locator('.panel:visible').getAttribute('id'),'hypotheses');}finally{await f.close();}});

test('a public site stays public after optional session discovery',async()=>{const f=await fixture({publicSite:true});try{await f.page.goto(f.origin);await f.page.getByText('Members only',{exact:true}).waitFor();assert.equal(new URL(f.page.url()).pathname,'/');assert.equal(await f.page.locator('.tabs a').count(),1);}finally{await f.close();}});

test('one-time decoy stays available through refresh until explicit dismissal',async()=>{const f=await fixture();try{await f.login();await f.page.goto(f.origin);await f.page.locator('[data-tab=honeytokens]').click();await f.page.locator('#honeytokens input[name=label]').fill('Fixture');await f.page.getByRole('button',{name:'Plant decoy',exact:true}).click();await f.page.getByText('jv_pat_fixture_not_a_real_credential',{exact:true}).waitFor();await f.page.getByRole('button',{name:'Refresh',exact:true}).click();await f.page.getByText('jv_pat_fixture_not_a_real_credential',{exact:true}).waitFor();assert.equal(f.state.writes,1);await f.page.getByRole('button',{name:'Done',exact:true}).click();assert.equal(await f.page.getByText('jv_pat_fixture_not_a_real_credential',{exact:true}).count(),0);}finally{await f.close();}});

test('viewers have no write controls and unavailable evidence is not a clean state',async()=>{const f=await fixture({role:'viewer',failuresUnavailable:true});try{await f.login();await f.page.goto(f.origin);await f.page.locator('#overview .cards').waitFor();assert.equal(await f.page.getByRole('button',{name:'Assign investigation',exact:true}).count(),0);await f.page.locator('[data-tab=assets]').click();assert.equal(await f.page.getByRole('button',{name:'Enroll asset',exact:true}).count(),0);await f.page.locator('[data-tab=hypotheses]').click();assert.equal(await f.page.getByRole('button',{name:'Save hypothesis',exact:true}).count(),0);await f.page.locator('[data-tab=signins]').click();await f.page.getByText('Refused sign-ins unavailable. This does not mean there were no attempts.',{exact:true}).waitFor();}finally{await f.close();}});


test('protection requires an explicit hash-bound action and labels synthetic evidence',async()=>{const f=await fixture();try{await f.login();await f.page.goto(f.origin);await f.page.locator('[data-tab=protection]').click();await f.page.getByText('RSP-FIXTURE · block_ip 192.0.2.10',{exact:true}).waitFor();assert.equal(f.state.decisions.length,0);await f.page.getByText('synthetic fixture',{exact:true}).waitFor();f.page.once('dialog',d=>d.accept());await f.page.getByRole('button',{name:'Approve exact proposal',exact:true}).click();await f.page.waitForTimeout(100);assert.deepEqual(f.state.decisions,[{action:'approve',proposal_hash:'exact-fixture-hash'}]);}finally{await f.close();}});

test('operational guide is readable on a phone and only the selected panel is visible',async()=>{const f=await fixture();try{await f.login();await f.page.setViewportSize({width:390,height:844});await f.page.goto(f.origin+'/#guide');await f.page.getByRole('heading',{name:'Operate CyberGuard inside Rori',exact:true}).waitFor();assert.equal(await f.page.locator('.panel:visible').count(),1);assert.ok(await f.page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth));}finally{await f.close();}});
