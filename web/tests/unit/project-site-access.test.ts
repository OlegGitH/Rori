import { describe,it,expect,vi,afterEach } from "vitest";
import { sameOrigin } from "../../src/lib/same-origin";
import { projectSiteAccessService } from "../../src/services/project-site-access";
afterEach(()=>vi.unstubAllGlobals());
describe("website access requests",()=>{
 it("rejects cross-origin and missing origins",()=>{expect(sameOrigin(new Request("https://control.test/api",{headers:{Origin:"https://control.test"}}))).toBe(true);expect(sameOrigin(new Request("https://control.test/api",{headers:{Origin:"https://evil.test"}}))).toBe(false);expect(sameOrigin(new Request("https://control.test/api"))).toBe(false)});
 it("checks the browser Host when Next uses an internal request URL",()=>{expect(sameOrigin(new Request("http://localhost:3000/api",{headers:{Host:"127.0.0.1:3000",Origin:"http://127.0.0.1:3000"}}))).toBe(true);expect(sameOrigin(new Request("http://localhost:3000/api",{headers:{Host:"control.test",Origin:"https://evil.test","X-Forwarded-Host":"evil.test"}}))).toBe(false)});
 it("updates through the BFF with an optimistic version and operation key",async()=>{const f=vi.fn().mockResolvedValue(Response.json({version:2,require_auth:false}));vi.stubGlobal("fetch",f);expect((await projectSiteAccessService.set("p",false,1,"op")).version).toBe(2);expect(JSON.parse(f.mock.calls[0][1].body)).toEqual({require_auth:false,version:1,operation_key:"op"})});
 it("preserves backend conflict errors",async()=>{vi.stubGlobal("fetch",vi.fn().mockResolvedValue(Response.json({error:"Conflict"},{status:409})));await expect(projectSiteAccessService.set("p",false,1,"op")).rejects.toThrow("Conflict")});
});
