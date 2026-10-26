import {test,expect} from "./fixtures/paced";

test("coding credential failures show billing guidance without inventing a workspace requirement",async({page})=>{
 test.setTimeout(90000);
 await page.addInitScript(()=>localStorage.setItem("jarvis:onboarding:v1","complete"));
 const origin=process.env.JARVIS_E2E_BASE_URL??"http://127.0.0.1:3000";
 expect((await page.request.post("/api/auth/login",{headers:{Origin:origin},data:{token:process.env.JARVIS_E2E_TOKEN??"1234"}})).ok()).toBe(true);
 const credential={id:"coding-fixture",provider:"anthropic",label:"Coding test fixture",base_url:"",workspace_id:"",last_four:"test",status:"active",key_version:1,created_at:"2026-10-18T10:00:00Z",updated_at:"2026-10-18T10:00:00Z",last_used_at:null,last_tested_at:null,last_test_status:null,last_test_model:"",last_test_latency_ms:null};
 await page.route("**/api/control-plane/vault/credentials",route=>route.fulfill({contentType:"application/json",body:JSON.stringify([credential])}));
 let requested:Record<string,string>|undefined;
 await page.route("**/api/control-plane/vault/credentials/coding-fixture/test",async route=>{requested=route.request().postDataJSON();await route.fulfill({contentType:"application/json",body:JSON.stringify({provider:"anthropic",model:"claude-sonnet-4-6",status:"failed",latency_ms:100,checked_at:"2026-10-18T10:00:00Z",error_category:"billing",http_status:400,retryable:false,error:"Provider credit or billing allowance is exhausted. Check this account's API billing and model access; retrying the same key will not restore credit."})})});
 await page.goto("/settings/vault");const row=page.getByRole("row").filter({hasText:"Coding test fixture"});await row.getByRole("button",{name:"Test",exact:true}).click();await row.getByLabel("Test model for Coding test fixture").fill("claude-sonnet-4-6");await row.getByRole("button",{name:"Run test",exact:true}).click();
 const result=row.getByRole("status");await expect(result).toContainText("billing allowance is exhausted");await expect(result).not.toContainText("workspace ID is required");expect(requested?.model).toBe("claude-sonnet-4-6");expect(requested?.workspace_id).toBe("");
 await page.screenshot({path:"../artifacts/task-recovery-20261018/credential-diagnostic-fixture.png",fullPage:true});
});
