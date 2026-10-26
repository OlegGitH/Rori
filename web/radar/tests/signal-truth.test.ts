import {describe,expect,it} from "vitest";
import {catalogNotice,assessmentSummary,analyticalLimits} from "@radar/features/radar/signal-truth";
describe("Radar signal truth",()=>{
 it("identifies the actual seed dataset as demonstration",()=>{expect(catalogNotice("seeded_milestone_1").title).toBe("Demonstration analytical catalog");expect(catalogNotice("seeded_milestone_1").detail).toContain("not current news");});
 it.each([null,undefined,"other_catalog"])("does not invent a verified origin for %s",dataset=>expect(catalogNotice(dataset).title).toContain("not verified"));
 it.each([[0,0],[5,1],[1,8]])("summarizes only recorded revisions (%s,%s)",(up,down)=>{const text=assessmentSummary(up,down);expect(text).toContain(`${up} strengthened and ${down} weakened`);expect(text).toContain("does not measure global stability");expect(text).not.toContain("globally stable");});
 it("separates editorial assessments from calibrated probabilities",()=>{expect(analyticalLimits).toContain("not calibrated probabilities");expect(analyticalLimits).toContain("domain templates");expect(analyticalLimits).toContain("independence");});
});

import {NextRequest} from "next/server";
import {proxy} from "@radar/proxy";
import {vi,afterEach} from "vitest";
import {authenticatedWebsiteAccess,SiteAccessUnavailable} from "../../shared/project-site-access";
afterEach(()=>{vi.unstubAllGlobals();vi.unstubAllEnvs();});
it("preserves a throttled access check without changing identity or exposing details",async()=>{
 const fetcher=vi.fn().mockResolvedValue(new Response("private upstream detail",{status:429,headers:{"Retry-After":"17"}}));
 await expect(authenticatedWebsiteAccess("http://api","project","token",fetcher)).rejects.toMatchObject({status:429,retryAfter:"17"});
 vi.stubGlobal("fetch",fetcher);vi.stubEnv("RADAR_PROJECT_ID","project");
 const response=await proxy(new NextRequest("http://127.0.0.1:3102/radar",{headers:{Cookie:"radar_access=token"}}));
 expect(response.status).toBe(429);expect(response.headers.get("Retry-After")).toBe("17");expect(await response.text()).not.toContain("private upstream");
 expect(response.headers.get("set-cookie")).toBeNull();
});
it("keeps transport outages separate and rejects unsafe retry metadata",async()=>{
 const fetcher=vi.fn().mockResolvedValue(new Response(null,{status:429,headers:{"Retry-After":"not-a-delay"}}));
 await expect(authenticatedWebsiteAccess("http://api","project","token",fetcher)).rejects.toMatchObject({status:429,retryAfter:undefined});
 await expect(authenticatedWebsiteAccess("http://api","project","token",vi.fn().mockRejectedValue(Error("secret")))).rejects.toBeInstanceOf(SiteAccessUnavailable);
});
