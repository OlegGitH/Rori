import {describe,it,expect,vi,afterEach} from "vitest";
import {score,editable,implementationLabel,iso} from "@studio/lib/model";
import {sameOrigin} from "@studio/lib/origin";
import {boundedText} from "@studio/lib/body";
import {studioService} from "@studio/services/studio";
import type {Idea,Ranking,Worker} from "@studio/types";
afterEach(()=>vi.unstubAllGlobals());
describe("proposal and release truth",()=>{
it("scores uncertainty separately from priority and penalizes risk",()=>{const r={demand:50,feasibility:80,differentiation:30,value:70,risk:20,confidence:40} as Ranking;expect(score(r)).toBe(60.5);expect(score({...r,confidence:100})).toBe(60.5);expect(score({...r,risk:100})).toBe(52.5);});
it("requires both requested and granted write authority",()=>{expect(editable({requested_mode:"workspace-write",allowed_mode:"read-only"} as Worker)).toBe(false);expect(editable({requested_mode:"workspace-write",allowed_mode:"workspace-write"} as Worker)).toBe(true);});
it("does not equate an agent handoff with a release",()=>{expect(implementationLabel({implementation_status:"awaiting_review"} as Idea)).toContain("review required");expect(implementationLabel({implementation_status:"accepted"} as Idea)).toContain("build unverified");expect(implementationLabel({status:"approved"} as Idea)).toContain("waiting for implementation");});
it("uses deterministic UTC display",()=>expect(iso("2026-10-20T12:00:00+02:00")).toBe("2026-10-20 10:00:00 UTC"));
});
describe("browser boundary",()=>{
it("rejects missing and foreign origins",()=>{expect(sameOrigin(new Request("http://localhost:3700/api/actions/ideas",{method:"POST"}))).toBe(false);expect(sameOrigin(new Request("http://localhost:3700/api/actions/ideas",{headers:{host:"localhost:3700",origin:"https://evil.example"}}))).toBe(false);expect(sameOrigin(new Request("http://localhost:3700/api/actions/ideas",{headers:{host:"localhost:3700",origin:"http://localhost:3700"}}))).toBe(true);});
it("bounds streamed request bodies even without Content-Length",async()=>{await expect(boundedText(new Request("http://local",{method:"POST",body:"123456789"}),4)).rejects.toBeInstanceOf(RangeError);});
it("propagates errors without a false success",async()=>{vi.stubGlobal("fetch",vi.fn().mockResolvedValue(Response.json({error:"worker admission budget exhausted"},{status:409})));await expect(studioService.action("scans",{})).rejects.toThrow("worker admission budget exhausted");});
it("handles empty successful decisions",async()=>{vi.stubGlobal("fetch",vi.fn().mockResolvedValue(new Response(null,{status:204})));await expect(studioService.action("ideas/id/decision",{})).resolves.toBeUndefined();});
it("requests fresh board state",async()=>{const fetchMock=vi.fn().mockResolvedValue(Response.json({project_id:"saved"}));vi.stubGlobal("fetch",fetchMock);expect((await studioService.board()).project_id).toBe("saved");expect(fetchMock).toHaveBeenCalledWith("/api/board",{cache:"no-store"});});
});
