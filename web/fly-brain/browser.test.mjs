// Local browser fixtures use the installed Playwright and a mock API; no external services.
import {test} from "node:test";
import assert from "node:assert/strict";
import {existsSync} from "node:fs";
import {homedir} from "node:os";
import {createProjectApp} from "./server.mjs";
const {chromium}=await import("../node_modules/playwright/index.mjs");
const fallback=homedir()+"/Library/Caches/ms-playwright/chromium_headless_shell-1193/chrome-mac/headless_shell";
const executablePath=process.env.FLY_BROWSER_EXECUTABLE??(existsSync(chromium.executablePath())?chromium.executablePath():fallback);
test("browser mock: empty server, migration, second browser, conflict/export/reload, uncertain retry, viewer and public privacy",async t=>{
 let required=true,version=0,ideas=[],lose=false;const receipts=new Map(),writes=[];
 const server=createProjectApp({projectID:"fixture",fetcher:async(url,init)=>{
  if(url.endsWith("/policy"))return Response.json({require_auth:required});
  if(url.endsWith("/site-access"))return new Response(null,{status:["Bearer editor","Bearer viewer"].includes(init.headers.Authorization)?200:403});
  if(url.endsWith("/auth/me"))return Response.json({id:init.headers.Authorization==="Bearer viewer"?"viewer":"editor",active_organization_id:"org",role:init.headers.Authorization==="Bearer viewer"?"viewer":"operator",permissions:init.headers.Authorization==="Bearer viewer"?["read"]:["read","write"]});
  if(init.method==="PUT"){
   writes.push(init.body);const input=JSON.parse(init.body);
   if(receipts.has(input.operation_key))return Response.json(receipts.get(input.operation_key));
   if(input.base_version!==version)return Response.json({error:"conflict"},{status:409});
   version++;ideas=input.ideas;const result={project_id:"fixture",version,ideas,updated_at:null,updated_by:"editor"};receipts.set(input.operation_key,result);if(lose){lose=false;throw Error("Fixture lost response after commit")};return Response.json(result);
  }
  return Response.json({project_id:"fixture",version,ideas,updated_at:null,updated_by:""});
 }});await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));const origin=`http://127.0.0.1:${server.address().port}`;t.after(()=>{server.closeAllConnections();server.close()});
 const browser=await chromium.launch({headless:true,executablePath});t.after(()=>browser.close());const errors=[];
 async function page(token){const context=await browser.newContext({viewport:{width:1440,height:1000}});if(token)await context.addCookies([{name:"flybrain_access",value:token,url:origin}]);const p=await context.newPage();p.setDefaultTimeout(7000);p.on("pageerror",e=>errors.push(e.message));return p}
 async function add(p,title){await p.locator("#add-idea").click();await p.locator('[name="title"]').fill(title);await p.locator('[name="shortDescription"]').fill("Browser fixture research branch");await p.getByRole("button",{name:"Add branch",exact:true}).click();await p.locator("#close-drawer").click()}
 const first=await page("editor");await first.goto(origin);await first.locator("#workspace-status").filter({hasText:"version 0"}).waitFor();assert.equal(await first.locator(".idea-node").count(),0);assert.equal(await first.locator("#copy-examples").isVisible(),true);
 await first.evaluate(()=>localStorage.setItem("alienbrain.ideas.v2",JSON.stringify([{id:"legacy",title:"Private legacy fixture",shortDescription:"Old local research"}])));await first.reload();await first.locator("#migrate-legacy").waitFor();assert.equal(await first.locator(".idea-node").count(),0);first.once("dialog",d=>d.accept());await first.locator("#migrate-legacy").click();await first.locator("#workspace-status").filter({hasText:"saved version 1"}).waitFor();assert.equal(ideas[0].title,"Private legacy fixture");
 const second=await page("editor");await second.goto(origin);await second.locator(".idea-node").filter({hasText:"Private legacy fixture"}).waitFor();await add(first,"Browser one saved");await first.locator("#workspace-status").filter({hasText:"saved version 2"}).waitFor();
 await add(second,"Browser two unsaved");await second.locator("#workspace-status").filter({hasText:"Another browser changed"}).waitFor();assert.equal(ideas.length,2);assert.equal(await second.locator(".idea-node").filter({hasText:"Browser two unsaved"}).count(),1);const [download]=await Promise.all([second.waitForEvent("download"),second.locator("#export").click()]);assert.match(download.suggestedFilename(),/ideas-.*\.json/);assert.equal(await second.evaluate(()=>Object.keys(sessionStorage).length),1);
 second.once("dialog",d=>d.accept());await second.locator("#reload-workspace").click();await second.locator("#workspace-status").filter({hasText:"version 2"}).waitFor();assert.equal(await second.locator(".idea-node").filter({hasText:"Browser two unsaved"}).count(),0);assert.equal(await second.evaluate(()=>Object.keys(sessionStorage).length),0);
 lose=true;await add(first,"Lost response branch");await first.locator("#retry-save").waitFor();const uncertain=writes.at(-1);await first.locator("#retry-save").click();await first.locator("#workspace-status").filter({hasText:"saved version 3"}).waitFor();assert.equal(writes.at(-1),uncertain);assert.equal(version,3);
 const viewer=await page("viewer");await viewer.goto(origin);await viewer.locator("#workspace-badge").filter({hasText:"READ ONLY"}).waitFor();assert.equal(await viewer.locator("#add-idea").isDisabled(),true);assert.equal(await viewer.locator("#import").isDisabled(),true);
 required=false;const publicPage=await page();await publicPage.addInitScript(()=>{localStorage.setItem("alienbrain.ideas.v2",JSON.stringify([{id:"secret",title:"DO NOT PUBLISH PRIVATE LEGACY",shortDescription:"Secret"}]));window.storageReads=0;const original=Storage.prototype.getItem;Storage.prototype.getItem=function(...args){window.storageReads++;return original.apply(this,args)}});await publicPage.goto(origin);await publicPage.locator("#workspace-badge").filter({hasText:"BUNDLED DEMO"}).waitFor();assert.doesNotMatch(await publicPage.locator("body").textContent(),/DO NOT PUBLISH PRIVATE LEGACY|Private legacy fixture|Lost response branch/);assert.equal(await publicPage.evaluate(()=>window.storageReads),0);assert.equal(await publicPage.locator("#add-idea").isDisabled(),true);
 await publicPage.setViewportSize({width:390,height:844});assert.equal(await publicPage.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);assert.deepEqual(errors,[]);
});
