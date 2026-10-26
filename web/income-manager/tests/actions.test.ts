import { beforeEach, describe, expect, it, vi } from "vitest";
const { backend } = vi.hoisted(() => ({ backend: vi.fn() }));
vi.mock("../src/lib/backend", () => ({
  backend, projectID: () => "saved-project",
  sameOrigin: (request: Request) => request.headers.get("origin") === new URL(request.url).origin,
}));
import { POST } from "../src/app/api/actions/[...path]/route";

const request = (origin = "http://localhost:3500") => new Request("http://localhost:3500/api/actions/work/saved-work/start", {
  method: "POST", headers: { origin, "Idempotency-Key": "browser-retry" }, body: "{}",
});
beforeEach(() => backend.mockReset());
describe("saved IncomeManager work retry proxy", () => {
  it("forwards the exact saved identity within the configured project", async () => {
    backend.mockResolvedValue(Response.json({ work_id: "saved-work", run_id: "original-run" }, { status: 202 }));
    const response = await POST(request(), { params: Promise.resolve({ path: ["work", "saved-work", "start"] }) });
    expect(response.status).toBe(202);
    expect(await response.json()).toEqual({ work_id: "saved-work", run_id: "original-run" });
    expect(backend).toHaveBeenCalledWith("/v1/projects/saved-project/income/work/saved-work/start", {
      method: "POST", body: "{}", headers: { "Idempotency-Key": "browser-retry" },
    });
  });
  it("rejects cross-origin retries and arbitrary upstream routes", async () => {
    expect((await POST(request("https://untrusted.example"), { params: Promise.resolve({ path: ["work", "saved-work", "start"] }) })).status).toBe(403);
    expect((await POST(request(), { params: Promise.resolve({ path: ["work", "..", "start"] }) })).status).toBe(404);
    expect(backend).not.toHaveBeenCalled();
  });
  it("preserves project scope denials from the backend", async () => {
    backend.mockResolvedValue(Response.json({ error: "Not found" }, { status: 404 }));
    const response = await POST(request(), { params: Promise.resolve({ path: ["work", "foreign-work", "start"] }) });
    expect(response.status).toBe(404);
    expect(await response.json()).toEqual({ error: "Not found" });
  });
});
