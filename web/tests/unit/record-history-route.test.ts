import {afterEach,describe,expect,it,vi} from "vitest";
vi.mock("@/services/server-api",()=>({roriAPI:vi.fn(),RoriAPIError:class extends Error{constructor(public status:number,message:string){super(message)}}}));
import {roriAPI,RoriAPIError} from "@/services/server-api";
import {GET} from "@/app/api/control-plane/record-history/[resource]/route";
const params={params:Promise.resolve({resource:"projects"})};
afterEach(()=>vi.resetAllMocks());
describe("history BFF authorization and paging",()=>{
 it("forwards only the named read endpoint and request cancellation",async()=>{vi.mocked(roriAPI).mockResolvedValue({resource:"projects",items:[]});const request=new Request("http://local/api?limit=50&cursor=opaque");const response=await GET(request,params);expect(response.status).toBe(200);expect(response.headers.get("Cache-Control")).toBe("no-store");expect(roriAPI).toHaveBeenCalledWith("/v1/record-history/projects?limit=50&cursor=opaque",{signal:request.signal});});
 it.each([401,403,429])("preserves authorization/rate response %s",async status=>{vi.mocked(roriAPI).mockRejectedValue(new RoriAPIError(status,"Denied"));const response=await GET(new Request("http://local/api"),params);expect(response.status).toBe(status);expect(response.headers.get("Cache-Control")).toBe("no-store");});
 it("does not allow arbitrary table queries",async()=>{expect((await GET(new Request("http://local/api"),{params:Promise.resolve({resource:"provider_credentials"})})).status).toBe(404);expect(roriAPI).not.toHaveBeenCalled();});
});
