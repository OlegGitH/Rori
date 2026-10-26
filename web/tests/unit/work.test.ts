import { afterEach, describe, expect, it, vi } from "vitest";
import { emptyBrief } from "@/types/work";
const mocks = vi.hoisted(() => {
  class APIError extends Error { constructor(public readonly status: number, message: string) { super(message); } }
  return { api: vi.fn(), APIError };
});
vi.mock("@/services/server-api", () => ({ jarvisAPI: mocks.api, JarvisAPIError: mocks.APIError }));
import { GET, POST } from "@/app/api/control-plane/work/route";
import { POST as launch } from "@/app/api/control-plane/work/[id]/launch/route";
import { workService } from "@/services/work";

describe("work intake boundaries", () => {
  afterEach(() => { mocks.api.mockReset(); vi.unstubAllGlobals(); });
  it("requires a submission key and bounds bytes before forwarding", async () => {
    const missing = new Request("http://app/work", { method: "POST", body: "{}" });
    expect((await POST(missing)).status).toBe(400);
    const big = new Request("http://app/work", { method: "POST", headers: { "Idempotency-Key": "a" }, body: "💡".repeat(6000) });
    expect((await POST(big)).status).toBe(413);
    expect(mocks.api).not.toHaveBeenCalled();
  });
  it("preserves an idempotency key and delegates authoritative validation to Go", async () => {
    mocks.api.mockResolvedValue({ id: "saved", brief: emptyBrief() });
    const body = JSON.stringify({ kind: "input", title: "Observation", brief: { ...emptyBrief(), source: "test", content: "observed" } });
    const response = await POST(new Request("http://app/work", { method: "POST", headers: { "Idempotency-Key": "stable" }, body }));
    expect(response.status).toBe(201);
    expect(mocks.api).toHaveBeenCalledWith("/v1/work-items", { method: "POST", headers: { "Idempotency-Key": "stable" }, body });
  });
  it("launches atomically using only the saved work ID and a stable key", async () => {
    const id = "a".repeat(32);
    mocks.api.mockResolvedValue({ id: "run" });
    expect((await launch(new Request("http://app/work", { method: "POST" }), { params: Promise.resolve({ id }) })).status).toBe(202);
    expect(mocks.api).toHaveBeenCalledExactlyOnceWith("/v1/runs", { method: "POST", headers: { "Idempotency-Key": `work-launch/${id}` }, body: JSON.stringify({ work_id: id }) });
  });
  it("rejects malformed identifiers and paging values", async () => {
    expect((await launch(new Request("http://app"), { params: Promise.resolve({ id: "../sessions" }) })).status).toBe(400);
    expect((await GET(new Request("http://app/work?offset=-1"))).status).toBe(400);
    expect(mocks.api).not.toHaveBeenCalled();
  });
  it("preserves backend errors without generating a mock success", async () => {
    mocks.api.mockRejectedValue(new mocks.APIError(403, "forbidden"));
    expect((await GET(new Request("http://app/work"))).status).toBe(403);
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(JSON.stringify({ error: "backend offline" }), { status: 503 })));
    await expect(workService.list()).rejects.toThrow("backend offline");
  });
});
