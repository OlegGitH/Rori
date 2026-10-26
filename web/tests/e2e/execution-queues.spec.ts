import type { ExecutionBatch } from "@/types/execution-batches";
import {expect,test} from "./fixtures/paced";

test.use({serviceWorkers:"block"});

test.beforeEach(async({page})=>{
 test.setTimeout(120000);
 page.setDefaultTimeout(15000);
 await page.addInitScript(()=>localStorage.setItem("jarvis:onboarding:v1","complete"));
 const response=await page.request.post("/api/auth/login",{headers:{Origin:process.env.JARVIS_E2E_BASE_URL??"http://127.0.0.1:3000"},data:{token:process.env.JARVIS_E2E_TOKEN??"1234"}});
 expect(response.ok()).toBeTruthy();
});
test("operator saves a seven-hour queue, controls admission and inspects real run links",async({page})=>{
 let saved:ExecutionBatch|null=null;
 const task={id:"a".repeat(32),ref:"WRK-TEST",title:"Fixture research brief",project_id:"p",project_title:"Fixture project"};
 await page.route(/\/api\/control-plane\/execution-batches(?:\/.*)?$/,async route=>{
  const url=new URL(route.request().url());const path=url.pathname.split("/execution-batches")[1];
  if(route.request().method()==="GET")return route.fulfill({json:path==="/eligible"?(saved?[]:[task]):(saved?[saved]:[])});
  if(!path){const body=route.request().postDataJSON();expect(body.hours).toBe(7);expect(body.work_ids).toEqual([task.id]);expect(body.concurrency).toBe(1);saved={...body,id:"b".repeat(32),status:"paused",created_by:"owner",started_at:null,deadline_at:null,last_error:"",created_at:"2026-10-19T00:00:00Z",recorded_tokens:0,recorded_cost_usd:0,unpriced_attempts:0,items:[{work_id:task.id,ref:task.ref,title:task.title,run_id:null,status:"pending"}]};return route.fulfill({status:201,json:saved});}
  if(!saved) throw new Error("Missing queue fixture");
  const action=path.split("/").at(-1);saved.status=action==="pause"?"paused":action==="stop"?"stopped":"running";saved.started_at="2026-10-19T00:00:00Z";saved.deadline_at="2026-10-19T07:00:00Z";
  if(action==="resume"){saved.items[0].run_id="c".repeat(32);saved.items[0].status="waiting_provider";saved.recorded_tokens=1234;}
  return route.fulfill({json:saved});
 });
 await page.goto("/execution-queues");
 await expect(page.getByRole("heading",{name:"Execution queues",exact:true})).toBeVisible();
 await page.getByLabel("Queue name").fill("Seven-hour fixture window");
 await page.getByLabel("Policy",{exact:true}).selectOption("window");
 await page.getByLabel("Admission window",{exact:true}).selectOption("7");
 await page.getByRole("checkbox",{name:"Select WRK-TEST"}).click();
 await page.getByRole("button",{name:/Save paused queue/}).click();
 const queue=page.getByRole("article",{name:"Seven-hour fixture window"});
 await expect(queue.getByText("7-hour window · up to 1 active")).toBeVisible();
 await queue.getByRole("button",{name:"Start queue",exact:true}).click();
 await expect(queue.getByText(/pauses do not extend it/)).toBeVisible();
 await queue.getByRole("button",{name:"Pause queue",exact:true}).click();
 await queue.getByRole("button",{name:"Resume",exact:true}).click();
 await expect(queue.getByRole("link",{name:"waiting_provider → run"})).toHaveAttribute("href",`/missions?run=${"c".repeat(32)}`);
 await expect(queue.getByText("1,234 recorded tokens")).toBeVisible();
 await queue.getByRole("button",{name:"Stop new tasks",exact:true}).click();
 await expect(queue.getByText("stopped",{exact:true})).toBeVisible();
 await expect(queue.getByRole("link",{name:"waiting_provider → run"})).toBeVisible();
 await page.evaluate(()=>window.scrollTo(0,0));
 await page.screenshot({path:"../artifacts/execution-batches-20261019/queues-desktop.png",fullPage:true});
 await page.setViewportSize({width:390,height:844});
 await expect(page.getByRole("heading",{name:"Execution queues",exact:true})).toBeVisible();
 expect(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth)).toBeTruthy();
 await page.screenshot({path:"../artifacts/execution-batches-20261019/queues-mobile.png",fullPage:true});
});
test("live backend reads are authenticated and cross-origin queue writes are rejected",async({page})=>{
 const response=await page.request.get("/api/control-plane/execution-batches");expect(response.status()).toBe(200);expect(Array.isArray(await response.json())).toBe(true);
 const rejected=await page.request.post("/api/control-plane/execution-batches",{headers:{Origin:"https://unrelated.invalid"},data:{}});expect(rejected.status()).toBe(403);
 await page.goto("/docs/execution-queues");
 await expect(page.getByRole("heading",{name:"Execution queues: task chunks and time windows"}).first()).toBeVisible();
 await expect(page.getByText(/This release does not offer a hard kill/)).toBeVisible();
});
