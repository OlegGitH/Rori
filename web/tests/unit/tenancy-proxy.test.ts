import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("server-only", () => ({}));
vi.mock("next/headers", () => ({ cookies: vi.fn(async () => ({ get: () => ({ value: "session-token" }) })) }));
vi.mock("@workos-inc/authkit-nextjs", () => ({ withAuth: vi.fn() }));

import { DELETE, GET, PATCH, POST } from "@/app/api/control-plane/tenancy/[...path]/route";
import { tenancyErrorMessage } from "@/app/api/control-plane/tenancy/[...path]/route";

const at = (...path: string[]) => ({ params: Promise.resolve({ path }) });
const write = (method: string, origin: string | null, body = "{}") => new Request("https://console.test/api", { method, body: method === "DELETE" ? undefined : body, headers: origin ? { Origin: origin, Host: "console.test" } : { Host: "console.test" } });

describe("tenancy proxy", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("forwards the allowed routes with the session token and never caches the answer", async () => {
    const fetchMock = vi.fn().mockImplementation(async () => Response.json({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    const read = await GET(new Request("https://console.test/api"), at("platform", "organizations"));
    expect(read.status).toBe(200);
    expect(read.headers.get("Cache-Control")).toBe("no-store");
    expect(String(fetchMock.mock.calls[0][0])).toMatch(/\/v1\/platform\/organizations$/);
    expect(fetchMock.mock.calls[0][1].headers).toMatchObject({ Authorization: "Bearer session-token" });
    expect((await POST(write("POST", "https://console.test", '{"name":"A"}'), at("platform", "organizations"))).status).toBe(201);
    expect(fetchMock.mock.calls[1][1]).toMatchObject({ method: "POST", body: '{"name":"A"}' });
    expect((await PATCH(write("PATCH", "https://console.test", '{"status":"suspended"}'), at("platform", "organizations", "org_1"))).status).toBe(200);
    expect(String(fetchMock.mock.calls[2][0])).toMatch(/\/v1\/platform\/organizations\/org_1$/);
    expect((await DELETE(write("DELETE", "https://console.test"), at("platform", "grants", "g1"))).status).toBe(200);
    expect(fetchMock.mock.calls[3][1].body).toBeUndefined();
    expect((await GET(new Request("https://console.test/api"), at("shared-projects"))).status).toBe(200);
    expect((await GET(new Request("https://console.test/api"), at("roles"))).status).toBe(200);
  });

  it("refuses anything that is not on the list, so it is not a general proxy", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    for (const path of [["users"], ["platform"], ["platform", "organizations", "a", "b"], ["platform", "organizations", "a/../b"], ["settings"], ["%E0%A4%A"]]) {
      expect((await GET(new Request("https://console.test/api"), at(...path))).status).toBe(404);
    }
    expect((await DELETE(write("DELETE", "https://console.test"), at("platform", "organizations", "o1"))).status).toBe(404);
    expect((await PATCH(write("PATCH", "https://console.test"), at("platform", "grants", "g1"))).status).toBe(404);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("blocks cross-origin and oversized writes before contacting the backend", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    expect((await POST(write("POST", "https://evil.test"), at("platform", "organizations"))).status).toBe(403);
    expect((await PATCH(write("PATCH", null), at("platform", "organizations", "o1"))).status).toBe(403);
    expect((await DELETE(write("DELETE", "https://evil.test"), at("platform", "admins", "u1"))).status).toBe(403);
    expect((await POST(write("POST", "https://console.test", "x".repeat(8_001)), at("platform", "grants"))).status).toBe(413);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("passes the backend's refusal through with its reason and status", async () => {
    vi.stubGlobal("fetch", vi.fn().mockImplementation(async () => Response.json({ error: "forbidden" }, { status: 403 })));
    const response = await GET(new Request("https://console.test/api"), at("platform", "organizations"));
    expect(response.status).toBe(403);
    expect(await response.json()).toEqual({ error: "forbidden" });
    expect(tenancyErrorMessage(new Error("plain"))).toBe("Tenant management is unavailable");
    expect(tenancyErrorMessage("x")).toBe("Tenant management is unavailable");
  });
});
