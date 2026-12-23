import {test,expect} from "./fixtures/paced";
test.beforeEach(async({page})=>{
 await page.addInitScript(()=>localStorage.setItem("jarvis:onboarding:v1","complete"));
 const response=await page.request.post("/api/auth/login",{data:{token:process.env.RORI_E2E_TOKEN}});expect(response.ok()).toBe(true);
});
test("real audit history traverses beyond100 and preserves its boundary when returning",async({page})=>{
 await page.goto("/records?resource=events");await page.getByLabel("Page size").selectOption("100");
 const firstResponse=page.waitForResponse(r=>r.url().includes("/api/control-plane/record-history/events?")&&new URL(r.url()).searchParams.get("limit")==="100"&&!new URL(r.url()).searchParams.has("cursor"));
 await page.getByRole("button",{name:"Apply filters"}).click();const first=await(await firstResponse).json();test.skip(first.items.length<100,"needs a database with more than 100 events");expect(first.has_more).toBe(true);
 await expect(page.locator("li[data-record-id]")).toHaveCount(100);
 const nextResponse=page.waitForResponse(r=>r.url().includes("/record-history/events?")&&new URL(r.url()).searchParams.get("cursor")===first.next_cursor);
 await page.getByRole("button",{name:"Older records"}).click();const second=await(await nextResponse).json();expect(second.items.length).toBeGreaterThan(0);expect(second.as_of).toBe(first.as_of);
 const ids=[...first.items,...second.items].map((r:{id:string})=>r.id);expect(new Set(ids).size).toBe(ids.length);expect(ids.every(id=>typeof id==="string")).toBe(true);
 const backResponse=page.waitForResponse(r=>r.url().includes("/record-history/events?")&&new URL(r.url()).searchParams.get("cursor")===first.start_cursor);
 await page.getByRole("button",{name:"Previous"}).click();const back=await(await backResponse).json();expect(back.as_of).toBe(first.as_of);expect(back.items.map((r:{id:string})=>r.id)).toEqual(first.items.map((r:{id:string})=>r.id));
});
test("project search and record inspection work on mobile",async({page})=>{
 const created=await page.request.post("/api/control-plane/projects",{data:{title:"Atlas Website",description:"History search fixture",project_type:"general"}});expect(created.ok()).toBe(true);const saved=await created.json();
 await page.setViewportSize({width:390,height:844});await page.goto("/records?resource=projects&query=Atlas%20Website");
 await expect(page.getByRole("heading",{name:"Atlas Website",exact:true}).first()).toBeVisible();await page.getByText("Inspect saved record",{exact:true}).first().click();
 await expect(page.locator("pre").first()).toContainText('"id"');expect(await page.locator("main").evaluate(n=>n.scrollWidth<=n.clientWidth)).toBe(true);
 await expect(page.getByRole("link",{name:"Related view"}).first()).toHaveAttribute("href",/^\/projects\//);
 await page.request.patch(`/api/control-plane/projects/${saved.id}`,{data:{status:"archived"}});
});
test("history rejects private tables and arbitrary organization filters",async({page})=>{
 expect((await page.request.get("/api/control-plane/record-history/provider_credentials")).status()).toBe(404);
 expect((await page.request.get("/api/control-plane/record-history/projects?organization_id=other")).status()).toBe(400);
});
test("a throttled read is an error with a real retry, not empty history",async({page})=>{
 await page.route("**/api/control-plane/record-history/projects?*",route=>route.fulfill({status:429,json:{error:"Fixture history quota reached"}}));
 await page.goto("/records");await expect(page.getByRole("region",{name:"Saved history results"}).getByRole("alert")).toContainText("Fixture history quota reached");await expect(page.getByText("No saved records match these filters.")).toHaveCount(0);
 await page.unroute("**/api/control-plane/record-history/projects?*");await page.getByRole("button",{name:"Retry from first page"}).click();await expect(page.locator("li[data-record-id]").first()).toBeVisible();
});
test("Alien task history shows saved metadata without guest lease secrets",async({page})=>{
 await page.setViewportSize({width:390,height:844});
 const response=page.waitForResponse(r=>r.url().includes("/api/control-plane/record-history/alien_tasks?"));
 await page.goto("/records?resource=alien_tasks");
 const result=await(await response).json();expect(result.resource).toBe("alien_tasks");test.skip(!result.items.length,"needs a saved Alien task");
 await expect(page.getByLabel("Record collection")).toHaveValue("alien_tasks");
 for(const item of result.items){for(const field of ["lease_token","credential_id","operation_key","request_hash","context"]){expect(item).not.toHaveProperty(field);}}
 await expect(page.locator("li[data-record-id]")).toHaveCount(result.items.length);
 await expect(page.getByRole("link",{name:"Related view"}).first()).toHaveAttribute("href",/^\/alien-agents#task=/);
 await page.getByText("Inspect saved record",{exact:true}).first().click();await expect(page.locator("pre").first()).toContainText('"agent_id"');
 expect(await page.locator("main").evaluate(n=>n.scrollWidth<=n.clientWidth)).toBe(true);
});
