import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("server-only", () => ({}));
vi.mock("next/headers", () => ({ cookies: vi.fn() }));
vi.mock("@workos-inc/authkit-nextjs", () => ({ withAuth: vi.fn() }));

import { forwardDeviceRequest } from "@/services/device-gateway";
import { JarvisAPIError, jarvisAPIWithToken } from "@/services/server-api";

describe("server-side API boundaries", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.unstubAllEnvs();
  });

  it("requires a token before contacting the Go API", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    await expect(jarvisAPIWithToken("", "/v1/runs")).rejects.toMatchObject({ status: 401 });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("adds bearer authentication and handles JSON and empty responses", async () => {
    vi.stubEnv("JARVIS_API_URL", "https://jarvis.test/");
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({ id: "run-1" }), { status: 200 }))
      .mockResolvedValueOnce(new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", fetchMock);
    await expect(jarvisAPIWithToken<{ id: string }>("personal-token", "/v1/runs/run-1")).resolves.toEqual({ id: "run-1" });
    await expect(jarvisAPIWithToken<void>("personal-token", "/v1/token", { method: "DELETE" })).resolves.toBeUndefined();
    expect(fetchMock.mock.calls[0][0]).toBe("https://jarvis.test/v1/runs/run-1");
    expect(fetchMock.mock.calls[0][1]).toEqual(expect.objectContaining({ cache: "no-store", headers: expect.objectContaining({ Authorization: "Bearer personal-token" }) }));
  });

  it("returns a typed, bounded upstream error", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("sensitive".repeat(100), { status: 503 })));
    const promise = jarvisAPIWithToken("token", "/v1/runs");
    await expect(promise).rejects.toBeInstanceOf(JarvisAPIError);
    await expect(promise).rejects.toMatchObject({ status: 503 });
    await promise.catch((error: JarvisAPIError) => expect(error.message.length).toBeLessThan(340));
  });

  it("forwards only signed device headers and selected response metadata", async () => {
    vi.stubEnv("JARVIS_API_URL", "https://jarvis.internal/");
    const fetchMock = vi.fn().mockResolvedValue(new Response("binary", {
      status: 202,
      headers: { "Content-Type": "application/octet-stream", "Content-Disposition": "attachment", "X-Internal-Secret": "hidden" },
    }));
    vi.stubGlobal("fetch", fetchMock);
    const request = new Request("https://console.test/v1/device/jobs/next", {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Jarvis-Device": "device-1", "X-Jarvis-Signature": "signed", Authorization: "must-not-forward", "X-Evil": "drop" },
      body: "{\"ready\":true}",
    });
    const response = await forwardDeviceRequest(request, "/v1/device/jobs/next");
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("https://jarvis.internal/v1/device/jobs/next");
    const headers = new Headers(init.headers);
    expect(headers.get("x-jarvis-device")).toBe("device-1");
    expect(headers.get("x-jarvis-signature")).toBe("signed");
    expect(headers.has("authorization")).toBe(false);
    expect(headers.has("x-evil")).toBe(false);
    expect(new TextDecoder().decode(init.body as ArrayBuffer)).toBe("{\"ready\":true}");
    expect(response.status).toBe(202);
    expect(response.headers.get("cache-control")).toBe("no-store");
    expect(response.headers.get("content-disposition")).toBe("attachment");
    expect(response.headers.has("x-internal-secret")).toBe(false);
    await expect(response.text()).resolves.toBe("binary");
  });

  it("does not attach a body to GET device requests", async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", fetchMock);
    await forwardDeviceRequest(new Request("https://console.test/v1/device/jobs/next"), "/v1/device/jobs/next");
    expect(fetchMock.mock.calls[0][1]).toEqual(expect.objectContaining({ method: "GET", body: undefined }));
  });
});
