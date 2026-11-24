import {test,expect,type Page} from "./fixtures/paced";
const about=async(page:Page,path:string)=>{await page.goto(path);await page.locator("summary").filter({hasText:"About this data"}).click();return page.getByRole("note");};
test.beforeEach(async({page})=>{
 await page.addInitScript(()=>localStorage.setItem("jarvis:onboarding:v1","complete"));
 const response=await page.request.post("/api/auth/login",{data:{token:process.env.RORI_E2E_TOKEN}});expect(response.ok()).toBe(true);
});
test("heuristic and certificate limitations stay visible on real routes",async({page})=>{
 await expect(await about(page,"/agents")).toContainText("not calibrated probabilities");
 await page.goto("/agents/agent-jarvis");await expect(page.getByText("Not attested",{exact:true})).toBeVisible();
 await expect(await about(page,"/decisions")).toContainText("not signed decision certificates");
 await expect(await about(page,"/costs")).toContainText("saved spending cap, not prepaid credit");
});
test("security and audit scopes cannot inherit a certification claim",async({page})=>{
 await page.setViewportSize({width:390,height:844});await expect(await about(page,"/security")).toContainText("No finding does not mean no threat");
 await expect(await about(page,"/audit")).toContainText("not a signed tamper-proof hash chain");
 expect(await page.locator("main").evaluate(n=>n.scrollWidth<=n.clientWidth)).toBe(true);
});
test("the user guide explains actual budget and data windows",async({page})=>{
 await page.goto("/docs/understanding-signals");await expect(page.getByRole("heading",{name:"Understand signals, scores and limits",exact:true})).toBeVisible();
 await expect(page.getByText(/not prepaid balances/)).toBeVisible();await expect(page.getByText(/at most 100 records per collection/)).toBeVisible();
});
