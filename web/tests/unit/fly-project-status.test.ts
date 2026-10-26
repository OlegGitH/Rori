import {afterEach,describe,expect,it,vi} from "vitest";
const mocks=vi.hoisted(()=>({api:vi.fn(),APIError:class extends Error{constructor(public status:number,message:string){super(message)}}}));
vi.mock("@/services/server-api",()=>({jarvisAPI:mocks.api,JarvisAPIError:mocks.APIError}));
import {GET} from "@/app/api/control-plane/project-apps/fly-brain/route";
afterEach(()=>{vi.unstubAllGlobals();vi.resetAllMocks()});
describe("Fly project status",()=>{
 it("uses saved ideas and never invents active experiments",async()=>{
  mocks.api.mockResolvedValue({version:4,ideas:[{phase:"Learn",impactScore:95},{phase:"Learn",impactScore:20}]});vi.stubGlobal("fetch",vi.fn().mockResolvedValue(Response.json({version:"0.1.2"})));
  const r=await GET();expect(r.status).toBe(200);expect(await r.json()).toMatchObject({version:"0.1.2",workspace_version:4,data_source:"persisted_user_ideas",counts:{ideas:2,active_experiments:null,roadmap_phases:1,high_impact:1}});
 });
 it("does not publish demo totals when authentication fails",async()=>{
  mocks.api.mockRejectedValue(new mocks.APIError(401,"no session"));const fetch=vi.fn();vi.stubGlobal("fetch",fetch);const r=await GET();expect(r.status).toBe(401);expect(fetch).not.toHaveBeenCalled();
 });
 it("reports a backend failure instead of fabricated saved records",async()=>{mocks.api.mockRejectedValue(new Error("offline"));expect((await GET()).status).toBe(503)});
});
