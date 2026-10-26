import { beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
vi.mock("@radar/services/server-api", () => ({
  RadarAPIError: class extends Error { constructor(public status: number, message: string) { super(message); } },
  radarAPIWithToken: vi.fn(),
}));
vi.mock("../../shared/project-site-access", async (original) => ({ ...await original<typeof import("../../shared/project-site-access")>(), authenticatedWebsiteAccess: vi.fn() }));
import { radarAPIWithToken, RadarAPIError } from "@radar/services/server-api";
import { authenticatedWebsiteAccess, SiteAccessUnavailable } from "../../shared/project-site-access";
import { POST } from "@radar/app/api/auth/login/route";
const request = () => new NextRequest("http://127.0.0.1:3100/api/auth/login", { method: "POST", body: JSON.stringify({ token: "local-fixture-token".repeat(3) }) });
beforeEach(() => { vi.mocked(radarAPIWithToken).mockReset(); vi.mocked(authenticatedWebsiteAccess).mockReset().mockResolvedValue(true); });
describe("Radar authentication failures", () => {
  it.each([500, 502, 503])("does not call an infrastructure error %s an expired token", async status => {
    vi.mocked(radarAPIWithToken).mockRejectedValueOnce(new RadarAPIError(status, "private upstream body"));
    const result = await POST(request());
    expect(result.status).toBe(503); expect(result.headers.get("set-cookie")).toBeNull();
    expect((await result.json()).error).toContain("authentication is unavailable");
  });
  it("keeps genuine invalid credentials distinct from permission denial", async () => {
    for (const [status, expected] of [[401, 401], [403, 403], [404, 403], [429, 429]]) {
      vi.mocked(radarAPIWithToken).mockRejectedValueOnce(new RadarAPIError(status, "not echoed"));
      const result = await POST(request()); expect(result.status).toBe(expected);
      expect(result.headers.get("set-cookie")).toBeNull();
    }
  });
  it("handles a failed project policy check as unavailable", async () => {
    vi.mocked(radarAPIWithToken).mockResolvedValueOnce({ id: "owner" });
    vi.mocked(authenticatedWebsiteAccess).mockRejectedValueOnce(Error("connection unavailable"));
    expect((await POST(request())).status).toBe(503);
  });
  it("handles transport errors without disclosing response details", async () => {
    vi.mocked(radarAPIWithToken).mockRejectedValueOnce(Error("private-key-do-not-echo"));
    const result = await POST(request()); expect(result.status).toBe(503);
    expect(await result.text()).not.toContain("private-key");
  });
  it("still creates a cookie for a successful scoped login", async () => {
    vi.mocked(radarAPIWithToken).mockResolvedValueOnce({ id: "owner" });
    const result = await POST(request()); expect(result.status).toBe(200);
    expect(result.headers.get("set-cookie")).toContain("HttpOnly");
  });
});

it("preserves rate limiting when identity passed but project access was throttled", async () => {
  vi.mocked(radarAPIWithToken).mockResolvedValueOnce({id:"owner"});
  vi.mocked(authenticatedWebsiteAccess).mockRejectedValueOnce(new SiteAccessUnavailable(429,"17"));
  const response=await POST(request());expect(response.status).toBe(429);expect(response.headers.get("set-cookie")).toBeNull();
});
