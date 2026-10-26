// Optional browser check: uses the existing workspace Playwright, no package installation.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {once} from 'node:events';
import {existsSync} from 'node:fs';
import {homedir} from 'node:os';
import {createServer} from './server.mjs';
const {chromium}=await import('../node_modules/playwright/index.mjs');
const fallback=homedir()+'/Library/Caches/ms-playwright/chromium_headless_shell-1193/chrome-mac/headless_shell';
const executablePath=process.env.INBOX_BROWSER_EXECUTABLE??(existsSync(chromium.executablePath())?chromium.executablePath():fallback);
test('browser fixture: auth, empty state, setup, exact import bytes, details, mobile and role controls',async t=>{
 let origin='',connection=null,item=null,receivedBody='',disabled=false;
 const server=createServer({projectID:'browser-test',publicURL:'http://127.0.0.1:3309',fetcher:async(url,options)=>{
  if(url.endsWith('/v1/auth/me'))return Response.json({user:{id:'owner',name:'Test owner'},role:options.headers.Authorization.endsWith('viewer-fixture-token')?'viewer':'admin'});
  if(url.endsWith('/connections')&&options.method==='POST'){connection={id:'source-one',name:'Browser test source',status:'enabled',policy:JSON.parse(options.body).policy,received_count:0};return Response.json({connection,webhook_secret:'fixture-secret-not-a-real-webhook-secret'},{status:201});}
  if(url.endsWith('/connections/source-one')&&options.method==='PATCH'){disabled=true;connection.status='disabled';return new Response(null,{status:204});}
  if(url.endsWith('/import')){receivedBody=options.body;item={id:'item-one',connection_id:'source-one',chat_id:'-1009223372036854770',message_id:'9223372036854775806',text:'<img src=x onerror=alert(1)>\nBrowser fixture content',source_url:'javascript:alert(1)',status:'pending_classification',origin:'manual_import',kind:'message',created_at:'2026-10-19T09:00:00Z',updated_at:'2026-10-19T09:00:00Z',latest_version_id:'v1',version_count:1};return Response.json({item_id:item.id,receipt_id:'receipt-one',origin:'manual_import',duplicate:false,conflict:false});}
  if(url.endsWith('/items/item-one'))return Response.json({item,events:[{id:'event-one',operation:'receive',actor:'user:fixture',outcome:'stored',created_at:item.created_at}],versions:[{id:'v1',kind:'original',raw_hash:'a'.repeat(64),content_hash:'b'.repeat(64),text:item.text,created_at:item.created_at}]});
  return Response.json({connections:connection?[connection]:[],items:item?[item]:[],pending_count:item?1:0,classification_status:'not_implemented',transport_status:'unverified'});
 }});server.listen(3309,'127.0.0.1');await once(server,'listening');origin='http://127.0.0.1:3309';t.after(()=>{server.closeAllConnections();server.close();});
 const browser=await chromium.launch({headless:true,executablePath});t.after(()=>browser.close());const page=await browser.newPage({viewport:{width:1440,height:1000}});page.setDefaultTimeout(5000);const errors=[];page.on('pageerror',e=>errors.push(e.message));
 await page.goto(origin);await page.locator('input[name=token]').fill('admin-fixture-token');await page.getByRole('button',{name:'Open Inbox'}).click();await page.getByRole('heading',{name:'Your collection begins here'}).waitFor();assert.equal(await page.evaluate(()=>document.cookie),'');
 await page.getByRole('button',{name:'Add connection'}).click();await page.locator('input[name=name]').fill('Browser test source');await page.locator('textarea[name=allowed_users]').fill('42');await page.locator('#create-connection').click();await page.locator('#webhook-secret').filter({hasText:'fixture-secret'}).waitFor();await page.getByRole('button',{name:'I have saved it'}).click();assert.equal(await page.locator('#webhook-secret').textContent(),'');
 await page.getByText('Developer fixture import',{exact:true}).click();const raw='{\n "update_id":42, "message":{"chat":{"id":-1009223372036854770},"message_id":9223372036854775806,"text":"fixture"}\n}';await page.getByRole('textbox',{name:'Raw Telegram update JSON'}).fill(raw);await page.getByRole('button',{name:'Import local fixture',exact:true}).click();await page.locator('#notice').filter({hasText:'Manual fixture imported'}).waitFor();assert.equal(receivedBody,raw);
 await page.locator('#latest-tab').click();await page.locator('.item-card').waitFor();assert.equal(await page.locator('.item-card img').count(),0);await page.locator('#search').fill('no-match');await page.getByRole('heading',{name:'No matching items'}).waitFor();await page.locator('#search').fill('');await page.locator('.item-card').click();await page.getByRole('heading',{name:'Processing history'}).waitFor();assert.match(await page.locator('#detail-content').textContent(),/9223372036854775806/);assert.equal(await page.locator('#detail-content a').count(),0);await page.getByRole('button',{name:'Close item details'}).click();
 await page.setViewportSize({width:390,height:844});assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
 await page.locator('#connections-tab').click();await page.getByRole('button',{name:'Disable connection',exact:true}).click();await page.getByRole('button',{name:'Enable connection',exact:true}).waitFor();assert.equal(disabled,true);
 await page.getByRole('button',{name:'Sign out',exact:true}).evaluate(el=>el.click());await page.locator('input[name=token]').waitFor();await page.locator('input[name=token]').fill('viewer-fixture-token');await page.getByRole('button',{name:'Open Inbox'}).click();await page.locator('#connections-tab').click();await page.getByRole('button',{name:'Administrator access required'}).waitFor();assert.equal(await page.getByText('Developer fixture import',{exact:true}).count(),0);assert.deepEqual(errors,[]);
});
