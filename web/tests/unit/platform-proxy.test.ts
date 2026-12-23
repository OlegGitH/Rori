import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("server-only", () => ({}));
vi.mock("next/headers", () => ({ cookies: vi.fn(async () => ({ get: () => ({ value: "session-token" }) })) }));
vi.mock("@workos-inc/authkit-nextjs", () => ({ withAuth: vi.fn() }));

import { GET, POST, PUT } from "@/app/api/control-plane/platform/[...path]/route";

const context = (...path: string[]) => ({ params: Promise.resolve({ path }) });

describe("platform proxy", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("refuses paths and methods outside the allowlist without contacting the API", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    expect((await GET(new Request("http://console/api/control-plane/platform/users"), context("users"))).status).toBe(404);
    expect((await GET(new Request("http://console/x"), context("..", "vault", "credentials"))).status).toBe(404);
    expect((await PUT(new Request("http://console/x", { method: "PUT", body: "{}" }), context("findings", "f1"))).status).toBe(404);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("refuses endpoints outside its allowlist", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    for (const path of [["unknown"], ["unknown", "overview"], ["projects", "p1", "unknown"], ["device", "jobs"]]) {
      expect((await GET(new Request("http://console/x"), context(...path))).status).toBe(404);
      expect((await POST(new Request("http://console/x", { method: "POST", body: "{}" }), context(...path))).status).toBe(404);
    }
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("forwards allowed calls with only known query keys", async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify([]), { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    const response = await GET(new Request("http://console/x?kind=threat&token=steal"), context("findings"));
    expect(response.status).toBe(200);
    expect(String(fetchMock.mock.calls[0][0])).toMatch(/\/v1\/findings\?kind=threat$/);
    expect(fetchMock.mock.calls[0][1].headers).toMatchObject({ Authorization: "Bearer session-token" });
  });

  it("encodes path segments and passes the body through", async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify({ ok: true }), { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    await POST(new Request("http://console/x", { method: "POST", body: JSON.stringify({ ruling: "upheld" }) }), context("court", "job-1", "ruling"));
    expect(String(fetchMock.mock.calls[0][0])).toMatch(/\/v1\/court\/job-1\/ruling$/);
    expect(fetchMock.mock.calls[0][1]).toMatchObject({ method: "POST", body: JSON.stringify({ ruling: "upheld" }) });
  });
});
it("requires same-origin APINex feature changes and forwards account reads",async()=>{const fetcher=vi.fn().mockResolvedValue(new Response(JSON.stringify({data:[]})));vi.stubGlobal("fetch",fetcher);expect((await PUT(new Request("http://console/x",{method:"PUT",body:"{}"}),context("integrations","apinex"))).status).toBe(403);expect(fetcher).not.toHaveBeenCalled();expect((await GET(new Request("http://console/x"),context("integrations","apinex","models"))).status).toBe(200);expect(String(fetcher.mock.calls[0][0])).toMatch(/\/v1\/integrations\/apinex\/models$/);vi.unstubAllGlobals()});
it("scopes APINex routing updates to the session and requires same-origin",async()=>{const fetcher=vi.fn().mockResolvedValue(new Response(JSON.stringify({version:1})));vi.stubGlobal("fetch",fetcher);const path=context("integrations","apinex","routing");expect((await PUT(new Request("http://console/x",{method:"PUT",body:"{}"}),path)).status).toBe(403);expect(fetcher).not.toHaveBeenCalled();const response=await PUT(new Request("http://console/x?organization_id=foreign",{method:"PUT",headers:{Origin:"http://console"},body:JSON.stringify({enabled:false,version:1,slots:{}})}),path);expect(response.status).toBe(200);expect(String(fetcher.mock.calls[0][0])).toMatch(/\/v1\/integrations\/apinex\/routing$/);vi.unstubAllGlobals()});
