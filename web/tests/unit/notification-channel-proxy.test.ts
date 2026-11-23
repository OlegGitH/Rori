import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("server-only", () => ({}));
vi.mock("next/headers", () => ({ cookies: vi.fn(async () => ({ get: () => ({ value: "session-token" }) })) }));
vi.mock("@workos-inc/authkit-nextjs", () => ({ withAuth: vi.fn() }));

import { GET, POST } from "@/app/api/control-plane/projects/[id]/notification-channels/route";
import { DELETE, PATCH } from "@/app/api/control-plane/projects/[id]/notification-channels/[channel]/route";
import { POST as TEST } from "@/app/api/control-plane/projects/[id]/notification-channels/[channel]/test/route";
import { channelErrorMessage } from "@/lib/notification-channel-proxy";

const project = (id = "p 1") => ({ params: Promise.resolve({ id }) });
const channel = (id = "c/1") => ({ params: Promise.resolve({ id: "p1", channel: id }) });
const write = (method: string, origin: string | null, body = "{}") => new Request("https://console.test/api", { method, body, headers: origin ? { Origin: origin, Host: "console.test" } : { Host: "console.test" } });

describe("notification channel proxy", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("forwards reads and writes to the project-scoped backend routes with the session token", async () => {
    const fetchMock = vi.fn().mockImplementation(async () => Response.json({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    expect((await GET(new Request("https://console.test/api"), project())).status).toBe(200);
    expect(String(fetchMock.mock.calls[0][0])).toMatch(/\/v1\/projects\/p%201\/notification-channels$/);
    expect(fetchMock.mock.calls[0][1].headers).toMatchObject({ Authorization: "Bearer session-token" });
    expect((await POST(write("POST", "https://console.test", '{"kind":"webhook"}'), project())).status).toBe(201);
    expect(fetchMock.mock.calls[1][1]).toMatchObject({ method: "POST", body: '{"kind":"webhook"}' });
    expect((await PATCH(write("PATCH", "https://console.test", '{"status":"paused"}'), channel())).status).toBe(200);
    expect(String(fetchMock.mock.calls[2][0])).toMatch(/\/notification-channels\/c%2F1$/);
    expect((await DELETE(write("DELETE", "https://console.test", ""), channel())).status).toBe(200);
    expect(fetchMock.mock.calls[3][1]).toMatchObject({ method: "DELETE" });
    expect(fetchMock.mock.calls[3][1].body).toBeUndefined();
    expect((await TEST(write("POST", "https://console.test", ""), channel())).status).toBe(200);
    expect(String(fetchMock.mock.calls[4][0])).toMatch(/\/notification-channels\/c%2F1\/test$/);
  });

  it("blocks cross-origin and oversized writes before contacting the backend", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    for (const handler of [() => POST(write("POST", "https://evil.test"), project()), () => PATCH(write("PATCH", null), channel()), () => DELETE(write("DELETE", "https://evil.test", ""), channel()), () => TEST(write("POST", "https://evil.test", ""), channel())]) {
      expect((await handler()).status).toBe(403);
    }
    expect((await POST(write("POST", "https://console.test", "x".repeat(9000)), project())).status).toBe(413);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("passes the backend's reason and status through without exposing its status line", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response('{"error":"invalid input: url must use https"}', { status: 400 })));
    const response = await POST(write("POST", "https://console.test"), project());
    expect(response.status).toBe(400);
    expect(await response.json()).toEqual({ error: "invalid input: url must use https" });
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("connect ECONNREFUSED 10.0.0.5:8080")));
    const down = await GET(new Request("https://console.test/api"), project());
    expect(down.status).toBe(503);
    expect(JSON.stringify(await down.json())).not.toContain("10.0.0.5");
  });

  it("falls back to a generic message when the backend sends no readable reason", () => {
    expect(channelErrorMessage(new Error("plain"))).toBe("Notification channels are unavailable");
    expect(channelErrorMessage("nope")).toBe("Notification channels are unavailable");
  });
});
