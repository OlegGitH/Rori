import { afterEach, describe, expect, it, vi } from "vitest";
import { platform } from "@/services/platform";
vi.mock("server-only", () => ({}));
vi.mock("next/headers", () => ({ cookies: vi.fn(async () => ({ get: () => ({ value: "session-token" }) })) }));
vi.mock("@workos-inc/authkit-nextjs", () => ({ withAuth: vi.fn() }));
import { GET, PUT, POST } from "@/app/api/control-plane/platform/[...path]/route";
const context = (...path: string[]) => ({ params: Promise.resolve({ path }) });

describe("working rules service and API boundary", () => {
  afterEach(() => vi.unstubAllGlobals());
  it("binds an edit to its revision and operation key", async () => {
    const fetch = vi.fn().mockResolvedValue(new Response('{"version":2}')); vi.stubGlobal("fetch", fetch);
    const input = { rules: "Run checks", bump_version: true, verify_deployment: true, base_version: 1, operation_key: "stable-rules-key" };
    await platform.saveWorkingRules(input);
    expect(fetch.mock.calls[0][0]).toBe("/api/control-plane/platform/settings/working-rules");
    expect(fetch.mock.calls[0][1].method).toBe("PUT");
    expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual(input);
  });
  it("preserves conflicts and never reports an unavailable save as success", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response('{"error":"Rules changed; reload"}', { status: 409 })));
    await expect(platform.saveWorkingRules({ rules: "", bump_version: false, verify_deployment: false, base_version: 0, operation_key: "key" })).rejects.toThrow("Rules changed; reload");
  });
  it("forwards only the typed rules path and excludes organization overrides", async () => {
    const fetch = vi.fn().mockImplementation(async () => new Response('{"version":1}')); vi.stubGlobal("fetch", fetch);
    expect((await GET(new Request("http://console/x?organization_id=other"), context("settings", "working-rules"))).status).toBe(200);
    expect(fetch.mock.calls[0][0]).toMatch(/\/v1\/settings\/working-rules$/);
    expect((await PUT(new Request("http://console/x", { method: "PUT", body: "{}" }), context("settings", "working-rules"))).status).toBe(200);
    expect((await POST(new Request("http://console/x", { method: "POST", body: "{}" }), context("settings", "working-rules"))).status).toBe(404);
  });
});
