import { afterEach, describe, expect, it, vi } from "vitest";
vi.mock("server-only", () => ({}));
vi.mock("next/headers", () => ({ cookies: vi.fn() }));
import { radarAPIWithToken } from "@radar/services/server-api";
describe("Radar proxy deadlines", () => {
  afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); });
  it("allows the bounded refresh search to finish while keeping reads short", async () => {
    const timeout = vi.spyOn(AbortSignal, "timeout");
    vi.stubGlobal("fetch", vi.fn().mockImplementation(async () => Response.json({ ok: true })));
    await radarAPIWithToken("test-token", "/v1/radar/refresh", { method: "POST", body: "{}" });
    await radarAPIWithToken("test-token", "/v1/radar/refresh");
    expect(timeout.mock.calls.map(([ms]) => ms)).toEqual([30000, 5000]);
  });
});
