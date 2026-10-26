import {expect,test} from "./fixtures/paced";
import type {RuntimeFallback,SessionWorker} from "@/types/session-workers";
test.use({serviceWorkers:"block"});
test.beforeEach(async({page})=>{
 test.setTimeout(120000);await page.addInitScript(()=>localStorage.setItem("jarvis:onboarding:v1","complete"));
 const r=await page.request.post("/api/auth/login",{headers:{Origin:process.env.JARVIS_E2E_BASE_URL??"http://127.0.0.1:3000"},data:{token:process.env.JARVIS_E2E_TOKEN??"1234"}});expect(r.ok()).toBeTruthy();
});
test("administrator configures a bounded standby and can disable it",async({page})=>{
 const source:SessionWorker={id:"primary",agent_id:"a",name:"Codex primary fixture",runtime:"codex",version:"fixture",model:"pinned-codex",host_ref:"host",project_id:"project",account_ref:"openai-account",workspace_ref:"workspace",requested_mode:"read-only",allowed_mode:"read-only",hours:1,max_tasks:3,max_chunks:3,chunk_minutes:15,tasks_started:1,desired_state:"running",observed_state:"waiting_quota",waiting_reason:"quota",policy_version:1,retry_version:0,last_seen:new Date().toISOString(),started_at:null,deadline_at:null,current_task_id:null,current_attempt_id:null,quota_until:null,quota_blocked:true};
 const target:SessionWorker={...source,id:"standby",agent_id:"b",name:"Claude standby fixture",runtime:"claude",model:"claude-opus-5-5",account_ref:"anthropic-account",observed_state:"ready",waiting_reason:"",quota_blocked:false};
 let policies:RuntimeFallback[]=[];const submissions:Record<string,unknown>[]=[];
 await page.route("**/api/control-plane/platform/alien-runtime-workers",r=>r.fulfill({json:[source,target]}));
 await page.route("**/api/control-plane/platform/alien-runtime-fallbacks",r=>r.fulfill({json:policies}));
 await page.route("**/api/control-plane/platform/alien-runtime-workers/primary/fallback",async r=>{const input=r.request().postDataJSON();submissions.push(input);policies=[{...input,source_worker_id:"primary",version:submissions.length,transfers:0,outcome:input.enabled?"waiting_target":"disabled",checked_at:null,expires_at:"2026-12-01T12:00:00Z"}];await r.fulfill({json:policies[0]});});
 await page.goto("/alien-agents");const panel=page.getByRole("region",{name:"Automatic worker fallback"});const editor=panel.getByRole("article",{name:"Fallback for Codex primary fixture"});
 await editor.getByLabel("Standby for Codex primary fixture").selectOption("standby");await editor.getByLabel("Maximum transfers for Codex primary fixture").fill("2");await editor.getByRole("button",{name:"Enable fallback"}).click();
 await expect(editor.getByText(/Enabled · waiting target/)).toBeVisible();expect(submissions[0]).toMatchObject({target_worker_id:"standby",hours:1,max_transfers:2,on_worker_loss:false,base_version:0});expect(submissions[0].operation_key).toBeTruthy();
 await editor.getByRole("button",{name:"Disable fallback"}).click();await expect(editor.getByText(/Disabled · disabled/)).toBeVisible();expect(submissions[1]).toMatchObject({enabled:false,base_version:1});
 await page.setViewportSize({width:390,height:844});expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBeTruthy();await panel.screenshot({path:"../artifacts/runtime-fallback-20261020/fallback-mobile.png"});
});
test("fallback endpoint refuses cross-origin writes",async({page})=>{
 const r=await page.request.put("/api/control-plane/platform/alien-runtime-workers/primary/fallback",{headers:{Origin:"https://unrelated.invalid"},data:{enabled:true}});expect(r.status()).toBe(403);
});
