import {test,expect} from "./fixtures/paced";
const token=process.env.JARVIS_E2E_TOKEN;
test.describe("Project website access",()=>{
 test.skip(!token,"JARVIS_E2E_TOKEN required for authenticated backend tests");
 test("admin can publish, restore private mode, and reject cross-origin changes",async({page})=>{
  test.setTimeout(90000);
  await page.addInitScript(()=>localStorage.setItem("jarvis:onboarding:v1","complete"));
  const login=await page.request.post("/api/auth/login",{data:{token}});expect(login.ok()).toBeTruthy();
  const targetProject=process.env.JARVIS_E2E_PROJECT_ID;
  const created=targetProject?await page.request.get(`/api/control-plane/projects/${targetProject}/site-access`):await page.request.post("/api/control-plane/projects",{data:{title:`Website access E2E ${Date.now()}`,description:"Isolated policy fixture",project_type:"software_delivery"}});expect(created.ok()).toBeTruthy();const saved=await created.json();const project={id:targetProject??saved.id};
  try{
   await page.goto(`/projects/${project.id}`);const area=page.getByRole("region",{name:"Website access"});const toggle=area.getByRole("switch",{name:"Require sign-in"});await expect(toggle).toBeEnabled({timeout:25000});await expect(toggle).toHaveAttribute("aria-checked","true");
   await toggle.click();await expect(area.getByRole("button",{name:"Make website public"})).toBeVisible();await area.getByRole("button",{name:"Keep private"}).click();await expect(toggle).toHaveAttribute("aria-checked","true");
   await toggle.click();await area.getByRole("button",{name:"Make website public"}).click();await expect(toggle).toHaveAttribute("aria-checked","false");await page.reload();await expect(page.getByRole("switch",{name:"Require sign-in"})).toHaveAttribute("aria-checked","false");
   const rejected=await page.request.put(`/api/control-plane/projects/${project.id}/site-access`,{headers:{Origin:"https://attacker.test"},data:{require_auth:true,version:1,operation_key:"cross-origin-test"}});expect(rejected.status()).toBe(403);
   await page.getByRole("switch",{name:"Require sign-in"}).click();await expect(page.getByRole("switch",{name:"Require sign-in"})).toHaveAttribute("aria-checked","true");
   await page.setViewportSize({width:390,height:844});await page.goto(`/portfolio?project=${project.id}`);await expect(page.getByRole("switch",{name:"Require sign-in"})).toBeVisible();expect(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth)).toBeTruthy();
  }finally{const current=await page.request.get(`/api/control-plane/projects/${project.id}/site-access`);if(current.ok()){const p=await current.json();if(!p.require_auth)await page.request.put(`/api/control-plane/projects/${project.id}/site-access`,{headers:{Origin:new URL(page.url()).origin},data:{require_auth:true,version:p.version,operation_key:crypto.randomUUID()}})}if(!targetProject)await page.request.patch(`/api/control-plane/projects/${project.id}`,{data:{status:"archived"}})}
 });
});
