import {expect,test} from "./fixtures/paced";
import type {SessionWorker} from "@/types/session-workers";
test.use({serviceWorkers:"block"});
test.beforeEach(async({page})=>{test.setTimeout(120000);page.setDefaultTimeout(15000);await page.addInitScript(()=>localStorage.setItem("jarvis:onboarding:v1","complete"));const response=await page.request.post("/api/auth/login",{headers:{Origin:process.env.JARVIS_E2E_BASE_URL??"http://127.0.0.1:3000"},data:{token:process.env.JARVIS_E2E_TOKEN??"1234"}});expect(response.ok()).toBeTruthy();});
test("local worker controls distinguish mode grants, pauses and shared quota waits",async({page})=>{
 const worker:SessionWorker={id:"a".repeat(32),agent_id:"b".repeat(32),name:"Codex browser fixture",runtime:"codex",version:"fixture",account_ref:"personal-account",workspace_ref:"c".repeat(64),requested_mode:"workspace-write",allowed_mode:"read-only",hours:1,max_tasks:3,max_chunks:3,chunk_minutes:15,tasks_started:0,desired_state:"paused",observed_state:"ready",waiting_reason:"",policy_version:1,retry_version:0,last_seen:new Date().toISOString(),started_at:null,deadline_at:null,current_task_id:null,current_attempt_id:null,quota_until:null,quota_blocked:false};
 const actions:string[]=[];
 await page.route(/\/api\/control-plane\/platform\/alien-runtime-workers(?:\/.*)?$/,async route=>{
  if(route.request().method()==="GET")return route.fulfill({json:[worker]});const action=new URL(route.request().url()).pathname.split("/").at(-1)!;actions.push(action);
  if(action==="resume")worker.desired_state="running";if(action==="pause")worker.desired_state="paused";if(action==="stop")worker.desired_state="stopped";
  if(action==="allow-edits"){worker.allowed_mode="workspace-write";worker.policy_version++;}if(action==="read-only"){worker.allowed_mode="read-only";worker.policy_version++;}
  if(action==="retry"){worker.quota_blocked=false;worker.observed_state="ready";worker.retry_version++;}return route.fulfill({status:204});
 });
 await page.goto("/alien-agents");const panel=page.getByRole("region",{name:"Local session workers"});const card=panel.getByRole("article",{name:"codex worker Codex browser fixture"});
 await expect(card.getByText("Read only",{exact:true})).toBeVisible();await card.getByRole("button",{name:"Enable worker"}).click();await expect(card.getByText("running",{exact:true})).toBeVisible();
 page.once("dialog",dialog=>dialog.accept());await card.getByRole("button",{name:"Allow workspace edits",exact:true}).click();await expect(card.getByText("Workspace edits",{exact:true})).toBeVisible();
 await card.getByRole("button",{name:"Pause new chunks"}).click();await expect(card.getByText("paused",{exact:true})).toBeVisible();
 worker.quota_blocked=true;worker.observed_state="waiting_quota";worker.waiting_reason="quota";await page.reload();await expect(panel.getByText(/Shared account quota wait/)).toBeVisible();await panel.getByRole("button",{name:"Retry after fixing"}).click();await expect(panel.getByText(/Shared account quota wait/)).toHaveCount(0);
 await expect(actions).toEqual(["resume","allow-edits","pause","retry"]);await panel.screenshot({path:"../artifacts/subscription-workers-20261019/workers-desktop.png"});
 await page.setViewportSize({width:390,height:844});expect(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth)).toBeTruthy();await panel.screenshot({path:"../artifacts/subscription-workers-20261019/workers-mobile.png"});
});
test("live worker inventory and setup guide are authenticated, with cross-origin writes blocked",async({page})=>{
 const response=await page.request.get("/api/control-plane/platform/alien-runtime-workers");expect(response.status()).toBe(200);expect(Array.isArray(await response.json())).toBe(true);
 const denied=await page.request.post(`/api/control-plane/platform/alien-runtime-workers/${"a".repeat(32)}/resume`,{headers:{Origin:"https://unrelated.invalid"}});expect(denied.status()).toBe(403);
 await page.goto("/docs/subscription-workers");await expect(page.getByRole("heading",{name:"Local session workers: Codex, Claude Code and Gemini"}).first()).toBeVisible();await expect(page.getByText(/Provider-side extra credits are separate/)).toBeVisible();
});
