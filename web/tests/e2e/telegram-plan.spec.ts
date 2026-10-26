import {test,expect} from "./fixtures/paced";
test("Telegram guide distinguishes implemented local intake from planned bot and AI stages",async({page})=>{
 test.setTimeout(90000);await page.addInitScript(()=>localStorage.setItem("jarvis:onboarding:v1","complete"));const origin=process.env.JARVIS_E2E_BASE_URL??"http://127.0.0.1:3000";
 expect((await page.request.post("/api/auth/login",{headers:{Origin:origin},data:{token:process.env.JARVIS_E2E_TOKEN??"1234"}})).ok()).toBe(true);
 await page.goto("/docs/telegram-intelligence-inbox");await expect(page.getByRole("heading",{name:"Telegram Intelligence Inbox — implementation plan",exact:true})).toBeVisible({timeout:30000});
 await expect(page.getByText("Status: first intake slice implemented locally",{exact:false})).toBeVisible();
 const architecture=page.getByRole("img",{name:"Proposed Telegram Inbox architecture"});await expect(architecture).toBeVisible();expect((await page.request.get("/architecture/telegram-inbox-plan.svg")).ok()).toBe(true);
 await architecture.scrollIntoViewIfNeeded();await page.screenshot({path:"../artifacts/inbox-build-20261019/documentation-desktop.png"});
 await page.setViewportSize({width:390,height:844});await page.getByRole("heading",{name:"What is missing before use",exact:true}).scrollIntoViewIfNeeded();await expect(page.getByText("The classifier, Temporal ingestion dispatcher, folder engine",{exact:false})).toBeVisible();await page.screenshot({path:"../artifacts/inbox-build-20261019/documentation-mobile.png"});
});
