import {test,expect} from "./fixtures/paced";
test.beforeEach(async({page})=>{
 await page.addInitScript(()=>localStorage.setItem("jarvis:onboarding:v1","complete"));
 const response=await page.request.post("/api/auth/login",{data:{token:process.env.JARVIS_E2E_TOKEN}});expect(response.ok()).toBe(true);
});
test("heuristic and certificate limitations stay visible on real routes",async({page})=>{
 await page.goto("/agents");await expect(page.locator('[data-module-status="derived"]')).toContainText("not calibrated probabilities");
 await page.goto("/agents/agent-jarvis");await expect(page.getByText("Not attested",{exact:true})).toBeVisible();
 await page.goto("/decisions");await expect(page.getByRole("note")).toContainText("not signed decision certificates");
 await page.goto("/costs");await expect(page.getByRole("note")).toContainText("saved spending cap, not prepaid credit");
});
test("security and audit scopes cannot inherit a certification claim",async({page})=>{
 await page.setViewportSize({width:390,height:844});await page.goto("/security");await expect(page.getByRole("note")).toContainText("No finding does not mean no threat");
 await page.goto("/audit");await expect(page.locator('[data-module-status="derived"]')).toContainText("not a signed tamper-proof hash chain");
 expect(await page.locator("main").evaluate(n=>n.scrollWidth<=n.clientWidth)).toBe(true);
});
test("the user guide explains actual budget and data windows",async({page})=>{
 await page.goto("/docs/understanding-signals");await expect(page.getByRole("heading",{name:"Understand signals, scores and limits",exact:true})).toBeVisible();
 await expect(page.getByText(/not prepaid balances/)).toBeVisible();await expect(page.getByText(/at most 100 records per collection/)).toBeVisible();
});
