import {test,expect} from "./fixtures/paced";

test("APINex routing editor saves role preferences and reports a conflicting edit",async({page})=>{
 test.setTimeout(120000);
 await page.addInitScript(()=>localStorage.setItem("jarvis:onboarding:v1","complete"));
 const origin=process.env.JARVIS_E2E_BASE_URL??"http://127.0.0.1:3000";
 expect((await page.request.post("/api/auth/login",{headers:{Origin:origin},data:{token:process.env.JARVIS_E2E_TOKEN??"1234"}})).ok()).toBe(true);
 const rule={enabled:false,version:0,slots:{"research/quick":["apinex::free/gemini-3.8-flash","apinex::free/gpt-6-luna"],"critic/quick":["apinex::free/gpt-6-luna","apinex::free/gemini-3.8-flash"]},catalog_checked_at:null,updated_at:null,updated_by:""};
 let posted:typeof rule|undefined,conflict=false;
 await page.route("**/api/control-plane/platform/integrations/apinex/routing",async route=>{
  if(route.request().method()==="PUT") {posted=route.request().postDataJSON();await route.fulfill({status:conflict?409:200,contentType:"application/json",body:JSON.stringify(conflict?{error:"conflict"}:{...posted,version:1,catalog_checked_at:"2026-10-18T10:00:00Z"})})}
  else await route.fulfill({contentType:"application/json",body:JSON.stringify(rule)});
 });
 await page.goto("/models");
 const panel=page.getByTestId("apinex-routing");await expect(panel.getByText("Suggested rule · not saved")).toBeVisible({timeout:45000});
 await panel.getByRole("switch",{name:"Use APINex routing rule"}).click();
 await expect(panel).toContainText("Unsaved changes · not applied");
 // Swap safely through a slot without a fallback, preserving distinct routes.
 await panel.getByLabel("research/quick fallback").selectOption("");
 await panel.getByLabel("research/quick primary").selectOption("apinex::free/gpt-6-luna");
 await panel.getByLabel("research/quick fallback").selectOption("apinex::free/gemini-3.8-flash");
 await panel.getByRole("button",{name:"Save APINex rule",exact:true}).click();
 await expect.poll(()=>posted?.enabled).toBe(true);
 expect(posted?.slots["research/quick"]).toEqual(["apinex::free/gpt-6-luna","apinex::free/gemini-3.8-flash"]);
 await expect(panel.getByRole("status")).toContainText("Rule v1 saved");
 await expect(panel).toContainText("engineering and the executive");
 conflict=true;await panel.getByRole("button",{name:"Save APINex rule",exact:true}).click();await expect(panel.getByRole("alert")).toContainText("conflict");
 await page.setViewportSize({width:390,height:844});await expect(panel.getByRole("button",{name:"Save APINex rule",exact:true})).toBeVisible();
 await page.screenshot({path:"../artifacts/apinex-routing-20261018/editor-fixture.png",fullPage:true});
});

test("saved APINex routing is served by the live backend and rendered on Models",async({page})=>{
 test.setTimeout(120000);await page.addInitScript(()=>localStorage.setItem("jarvis:onboarding:v1","complete"));
 const origin=process.env.JARVIS_E2E_BASE_URL??"http://127.0.0.1:3000";
 expect((await page.request.post("/api/auth/login",{headers:{Origin:origin},data:{token:process.env.JARVIS_E2E_TOKEN??"1234"}})).ok()).toBe(true);
 const response=await page.request.get("/api/control-plane/platform/integrations/apinex/routing");expect(response.ok()).toBe(true);
 const rule=await response.json();test.skip(rule.version===0,"No persisted rule configured in this environment");
 await page.goto("/models#apinex-routing");const panel=page.getByTestId("apinex-routing");await expect(panel.getByText(`Saved rule v${rule.version}`)).toBeVisible({timeout:45000});
 for(const [slot,chain]of Object.entries(rule.slots)as [string,string[]][]){await expect(panel.getByLabel(`${slot} primary`)).toHaveValue(chain[0]);if(chain[1])await expect(panel.getByLabel(`${slot} fallback`)).toHaveValue(chain[1])}
 await expect(panel.getByRole("switch",{name:"Use APINex routing rule"})).toHaveJSProperty("checked",rule.enabled);
 await page.screenshot({path:"../artifacts/apinex-routing-20261018/models-live.png",fullPage:true});
 await page.goto("/docs/apinex");await expect(page.getByRole("heading",{name:"Automatic model selection",exact:true})).toBeVisible();
});
