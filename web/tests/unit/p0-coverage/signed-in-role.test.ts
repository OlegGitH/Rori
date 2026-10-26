import { afterEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => {
  class APIError extends Error { constructor(public readonly status: number, message: string) { super(message); } }
  return { api: vi.fn(), APIError };
});
vi.mock("server-only", () => ({}));
vi.mock("@/services/server-api", () => ({ jarvisAPI: mocks.api, JarvisAPIError: mocks.APIError }));

import { GET } from "@/app/api/auth/me/route";
import { loadSignedInRole } from "@/features/platform/shared";

afterEach(() => { mocks.api.mockReset(); vi.unstubAllGlobals(); });

describe("identity route", () => {
  it("returns the signed-in identity without caching", async () => {
    mocks.api.mockResolvedValue({ id: "u", role: "admin" });
    const response = await GET();
    expect(response.status).toBe(200);
    expect(response.headers.get("Cache-Control")).toBe("no-store");
    expect(await response.json()).toEqual({ id: "u", role: "admin" });
  });

  it.each([
    [new mocks.APIError(401, "expired"), 401, "Authentication is required"],
    [new mocks.APIError(429, "rate limit exceeded"), 429, "Identity check unavailable"],
    [new Error("socket hang up"), 503, "Identity check unavailable"],
  ])("keeps the upstream status and only claims missing authentication for a 401 (%#)", async (failure, status, error) => {
    mocks.api.mockRejectedValue(failure);
    const response = await GET();
    expect(response.status).toBe(status);
    expect(await response.json()).toEqual({ error });
  });
});

describe("signed-in role", () => {
  const respond = (status: number, body: unknown = {}) => vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify(body), { status })));

  it("returns the role from the session", async () => {
    respond(200, { role: "operator" });
    await expect(loadSignedInRole("Sign in.")).resolves.toBe("operator");
  });

  it("asks to sign in only when the session is missing", async () => {
    respond(401);
    await expect(loadSignedInRole("Sign in to view Alien Agents.")).rejects.toThrow("Sign in to view Alien Agents.");
    // Regression: a rate-limited identity check told a signed-in administrator to sign in.
    respond(429);
    await expect(loadSignedInRole("Sign in to view Alien Agents.")).rejects.toThrow("Too many requests: your access could not be confirmed. Wait a moment, then refresh.");
    respond(502);
    await expect(loadSignedInRole("Sign in to view Alien Agents.")).rejects.toThrow("Could not confirm your access (HTTP 502). Refresh to try again.");
  });
});
