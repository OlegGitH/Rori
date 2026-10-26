import {expect,test} from "@playwright/test";
import type {StrategySetup} from "../../src/types/market";
test.beforeEach(async({page})=>{
 if(!process.env.JARVIS_E2E_TOKEN)throw new Error("JARVIS_E2E_TOKEN required");
 await page.goto("/login");await page.getByLabel("Personal access token").fill(process.env.JARVIS_E2E_TOKEN);await page.getByRole("button",{name:"Open workspace"}).click();await expect(page.getByRole("heading",{name:"See the market. Understand the signals."})).toBeVisible();
});
test("persists complete user strategy rules, rejects partial forms and restores the modal after reload",async({page})=>{
 await page.getByLabel("Search strategies").fill("Monaco");const card=page.locator(".strategy-card");await expect(card).toHaveCount(1);await card.getByRole("button",{name:"Configure agents & rules"}).click();const dialog=page.getByRole("dialog");await expect(dialog).toBeVisible();
 await page.getByLabel("Save my complete strategy rules").check();await page.getByRole("button",{name:"Save strategy setup"}).click();expect(await dialog.locator("textarea:invalid").count()).toBeGreaterThan(0);await expect(dialog).toBeVisible();
 const values={"Rule source":"E2E hypothesis only", "Instruments & market":"Paper US/European ETF study", "Timeframe & session":"Daily closed bars", "Entry conditions":"Close above prior 20-day high", "Exit conditions":"Close below entry range", "Position size & limits":"Paper simulation; no orders", "Invalidation":"Fails held-out comparison after costs"};
 for(const [label,value] of Object.entries(values))await page.getByLabel(label,{exact:true}).fill(value);
 await page.getByRole("button",{name:"Save strategy setup"}).click();await expect(dialog).not.toBeVisible();await expect(page.getByRole("status")).toContainText("Strategy team and rules saved");await expect(card).toContainText("User rules saved");
 await page.reload();await page.getByLabel("Search strategies").fill("Monaco");await page.locator(".strategy-card").getByRole("button",{name:"Configure agents & rules"}).click();await expect(page.getByLabel("Entry conditions",{exact:true})).toHaveValue(values["Entry conditions"]);await expect(page.getByLabel("Independent critic")).toHaveValue("");await page.keyboard.press("Escape");await expect(page.getByRole("dialog")).not.toBeVisible();
 // Leave the shared isolated fixture with the same undefined custom rules.
 await page.locator(".strategy-card").getByRole("button",{name:"Configure agents & rules"}).click();await page.getByLabel("Save my complete strategy rules").uncheck();await page.getByRole("button",{name:"Save strategy setup"}).click();await expect(page.getByRole("dialog")).not.toBeVisible();
});
test("offers per-role providers and independent strategy teams without granting trading authority",async({page})=>{
 const data=await (await page.request.get("/api/market")).json();
 const model=(provider:string,model:string,connected=true)=>({provider,model,reference:`${provider}::${model}`,function_tools:true,mode:"auto",status:"unknown",connected,status_reason:""});
 const profiles=[model("openai","coordinator-test"),model("anthropic","research-test"),model("google-gemini","critic-test"),model("openai","disconnected-test",false)];
 // Browser-only fixture. Real provider eligibility and frozen run routes have PostgreSQL API tests.
 await page.route("**/api/market",route=>route.fulfill({json:{...data,agent_models:profiles}}));
 let payload:StrategySetup|undefined;await page.route("**/api/market/strategies",async route=>{payload=route.request().postDataJSON();await route.fulfill({status:201,json:{...payload,id:"fixture-setup",ref:"TEST-SETUP",created_at:"2026-10-10T10:00:00Z"}})});
 await page.route("**/api/market/market",route=>route.fulfill({json:{snapshot:null}}));
 await page.getByRole("button",{name:"Refresh daily data"}).click();await expect(page.getByRole("status")).toContainText("Daily observations saved");await page.getByLabel("Search strategies").fill("MACD");await page.locator(".strategy-card").getByRole("button",{name:"Configure agents & rules"}).click();
 await expect(page.getByLabel("Rori coordinator").locator("option[value='anthropic::research-test']")).toHaveCount(0);await expect(page.getByLabel("Rori coordinator").locator("option[value='openai::disconnected-test']")).toHaveAttribute("disabled", "");
 await page.getByLabel("Rori coordinator").selectOption("openai::coordinator-test");await page.getByLabel("Research agent",{exact:true}).selectOption("anthropic::research-test");await page.getByLabel("Independent critic").selectOption("google-gemini::critic-test");await page.getByRole("button",{name:"Save strategy setup"}).click();await expect(page.getByRole("dialog")).not.toBeVisible();
 expect(payload?.models).toEqual({jarvis:"openai::coordinator-test",research:"anthropic::research-test",critic:"google-gemini::critic-test"});await expect(page.locator(".strategy-card")).toContainText("anthropic::research-test");
 await page.getByLabel("Search strategies").fill("Bollinger");await page.locator(".strategy-card").getByRole("button",{name:"Configure agents & rules"}).click();await expect(page.getByLabel("Research agent",{exact:true})).toHaveValue("");await expect(page.getByRole("dialog")).toContainText("Changing a model grants no new tools or trading permissions");
});
test("mobile strategy setup stays readable, keyboard accessible and rejects cross-origin writes",async({page})=>{
 await page.setViewportSize({width:390,height:844});await page.getByLabel("Search strategies").fill("ATR");await page.locator(".strategy-card").getByRole("button",{name:"Configure agents & rules"}).click();await expect(page.getByRole("dialog")).toBeVisible();await page.getByLabel("Independent critic").focus();await expect(page.getByLabel("Independent critic")).toBeFocused();expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);const bounds=await page.getByRole("dialog").boundingBox();expect(bounds!.width).toBeLessThanOrEqual(390);await page.keyboard.press("Escape");await expect(page.getByRole("dialog")).not.toBeVisible();
 const denied=await page.request.post("/api/market/strategies",{headers:{Origin:"https://untrusted.example"},data:{strategy_id:"atr",models:{},rules:null}});expect(denied.status()).toBe(403);
});
