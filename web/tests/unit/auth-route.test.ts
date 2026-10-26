import { afterEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";

const mocks = vi.hoisted(() => {
  class APIError extends Error { constructor(public readonly status: number, message: string) { super(message); } }
  return { api: vi.fn(), APIError };
});

vi.mock("server-only", () => ({}));
vi.mock("@/services/server-api", () => ({ jarvisAPIWithToken: mocks.api, JarvisAPIError: mocks.APIError }));

import { POST } from "@/app/api/auth/login/route";

const request = (body: string, headers?: Record<string, string>) => new NextRequest("http://console.test/api/auth/login", { method: "POST", body, headers: { "Content-Type": "application/json", ...headers } });

describe("login route", () => {
  afterEach(() => { mocks.api.mockReset(); vi.unstubAllEnvs(); });

  it("rejects malformed, short, and oversized credentials before the backend", async () => {
    vi.stubEnv("JARVIS_ALLOW_SHORT_BOOTSTRAP_TOKEN", "false");
    expect((await POST(request("{"))).status).toBe(400);
    expect((await POST(request(JSON.stringify({ token: "short" })))).status).toBe(401);
    expect((await POST(request(JSON.stringify({ token: "x".repeat(257) })))).status).toBe(401);
    expect(mocks.api).not.toHaveBeenCalled();
  });

  it("sets a secure HTTP-only strict cookie after authentication", async () => {
    mocks.api.mockResolvedValue({ id: "owner", role: "admin", status: "active" });
    const token = "x".repeat(32);
    const response = await POST(request(JSON.stringify({ token: `  ${token}  ` }), { "x-forwarded-proto": "https" }));
    expect(response.status).toBe(200);
    expect(mocks.api).toHaveBeenCalledWith(token, "/v1/auth/me");
    const cookie = response.headers.get("set-cookie") ?? "";
    expect(cookie).toContain("jarvis_access=");
    expect(cookie).toContain("HttpOnly");
    expect(cookie).toContain("SameSite=strict");
    expect(cookie).toContain("Secure");
    expect(cookie).toContain("Max-Age=43200");
  });

  it("distinguishes invalid credentials, forbidden access, and backend outages", async () => {
    const token = "x".repeat(32);
    mocks.api.mockRejectedValueOnce(new mocks.APIError(403, "forbidden"));
    expect((await POST(request(JSON.stringify({ token })))).status).toBe(403);
    mocks.api.mockRejectedValueOnce(new mocks.APIError(401, "invalid"));
    expect((await POST(request(JSON.stringify({ token })))).status).toBe(401);
    mocks.api.mockRejectedValueOnce(new mocks.APIError(503, "offline"));
    const offlineResponse = await POST(request(JSON.stringify({ token })));
    expect(offlineResponse.status).toBe(503);
    await expect(offlineResponse.json()).resolves.toEqual({ error: "Rori cannot verify sign-in right now. Check that the backend and database are running, then try again." });
    mocks.api.mockRejectedValueOnce(new TypeError("fetch failed"));
    expect((await POST(request(JSON.stringify({ token })))).status).toBe(503);
  });

  it("does not describe a wrong temporary password as expired", async () => {
    vi.stubEnv("JARVIS_ALLOW_SHORT_BOOTSTRAP_TOKEN", "true");
    mocks.api.mockRejectedValueOnce(new mocks.APIError(401, "unauthorized"));
    const response = await POST(request(JSON.stringify({ token: "4321" })));
    expect(response.status).toBe(401);
    expect(response.headers.get("set-cookie")).toBeNull();
    await expect(response.json()).resolves.toEqual({ error: "Incorrect local password. Use the password configured for this machine." });
  });
});
