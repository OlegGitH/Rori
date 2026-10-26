import {afterEach,expect,it,vi} from "vitest";
const api=vi.hoisted(()=>vi.fn());
vi.mock("@/services/server-api",()=>({jarvisAPI:api,JarvisAPIError:class extends Error{status:number;constructor(status:number,message:string){super(message);this.status=status}}}));
import {JarvisAPIError} from "@/services/server-api";
import {GET} from "@/app/api/control-plane/models/advisor/route";
afterEach(()=>api.mockReset());
it("bounds the query before contacting the backend",async()=>{for(const days of ["0","91","-5","a","1.1"]){expect((await GET(new Request(`http://console/x?days=${days}`))).status).toBe(400)}expect(api).not.toHaveBeenCalled()});
it("forwards only a bounded window, never arbitrary organization scope",async()=>{api.mockResolvedValue({ok:true});const response=await GET(new Request("http://console/x?days=7&organization_id=foreign"));expect(api).toHaveBeenCalledWith("/v1/models/advisor?days=7");expect(response.headers.get("Cache-Control")).toBe("private, no-store")});
it("sanitizes dependency error details",async()=>{api.mockRejectedValue(new Error("secret upstream detail"));const response=await GET(new Request("http://console/x"));expect(response.status).toBe(503);expect(JSON.stringify(await response.json())).not.toContain("secret")});

it("preserves authenticated authorization errors without leaking details",async()=>{for(const status of [401,403]){api.mockRejectedValue(new JarvisAPIError(status,"private detail"));const response=await GET(new Request("http://console/x"));expect(response.status).toBe(status);expect(JSON.stringify(await response.json())).not.toContain("private detail")}});
