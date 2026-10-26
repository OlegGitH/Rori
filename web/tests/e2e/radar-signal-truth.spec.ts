import {test,expect} from "./fixtures/paced";
test.beforeEach(async({page})=>{
 const response=await page.request.post("/api/auth/login",{data:{token:process.env.JARVIS_E2E_TOKEN}});expect(response.ok()).toBe(true);
});
test("overview clearly separates the demonstration catalog from publisher sources",async({page})=>{
 const prefetches:string[]=[];
 page.on("request",request=>{if(request.headers()["next-router-prefetch"]||request.headers()["purpose"]==="prefetch")prefetches.push(request.url());});
 await page.goto("/radar");const notice=page.getByRole("note").filter({hasText:"Demonstration analytical catalog"});await expect(notice).toBeVisible();
 await expect(notice).toContainText("not current news");await expect(notice).toContainText("not calibrated probabilities");await expect(notice).toContainText("domain templates");
 await expect(page.getByRole("heading",{name:"Catalog · saved developments",exact:true})).toBeVisible();expect(await page.locator('#live-developments-title').locator('..').locator('.animate-ping').count()).toBe(0);
 await expect(page.getByText("Not measured",{exact:true})).toBeVisible();await expect(page.getByText(/does not measure global stability/)).toBeVisible();
 await expect(page.getByRole("heading",{name:"Source news line",exact:true})).toBeVisible();
 await page.getByRole("link",{name:"Predictions",exact:true}).hover();expect(prefetches).toEqual([]);
});
test("mobile catalog limitations remain readable on overview and forecast detail",async({page})=>{
 await page.setViewportSize({width:390,height:844});await page.goto("/radar");await expect(page.getByText("Demonstration analytical catalog",{exact:true})).toBeVisible();
 expect(await page.locator("main").evaluate(n=>n.scrollWidth<=n.clientWidth)).toBe(true);
 await page.goto("/predictions/enterprise-agent-control");await expect(page.getByRole("note").filter({hasText:"Demonstration analytical catalog"})).toContainText("Source counts do not establish independence");
});
