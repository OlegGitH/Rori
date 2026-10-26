import { afterEach, describe, expect, it, vi } from "vitest";
import { alienTaskStatus } from "@/features/alien-agents/alien-view-model";
import type { AlienTask } from "@/types/alien-agents";
import { alienService } from "@/services/alien-agents";
import { moduleStatusRegistry } from "@/config/module-status";

vi.mock("server-only", () => ({}));
vi.mock("next/headers", () => ({ cookies: vi.fn(async () => ({ get: () => ({ value: "session-token" }) })) }));
vi.mock("@workos-inc/authkit-nextjs", () => ({ withAuth: vi.fn() }));
import { GET, POST } from "@/app/api/control-plane/platform/[...path]/route";
const context = (...path: string[]) => ({ params: Promise.resolve({ path }) });

describe("Alien Agent service boundary", () => {
  afterEach(() => vi.unstubAllGlobals());
  it("does not turn a backend outage into demonstration records", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(JSON.stringify({ error: "Database unavailable" }), { status: 503 })));
    await expect(alienService.agents()).rejects.toThrow("Database unavailable");
  });
  it("binds a review to the exact report and stable operation key", async () => {
    const fetch = vi.fn().mockResolvedValue(new Response(null, { status: 204 })); vi.stubGlobal("fetch", fetch);
    await alienService.review("task", "report", "accept", "Reviewed actual test output", "same-key");
    expect(fetch.mock.calls[0][0]).toBe("/api/control-plane/platform/alien-tasks/task/review");
    expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual({ report_id: "report", decision: "accept", note: "Reviewed actual test output", operation_key: "same-key" });
  });
  it("refuses browser proxy access to the guest protocol", async () => {
    const fetch = vi.fn(); vi.stubGlobal("fetch", fetch);
    expect((await POST(new Request("http://console/x", { method: "POST", body: "{}" }), context("alien", "tasks", "task", "claim"))).status).toBe(404);
    expect(fetch).not.toHaveBeenCalled();
  });
  it("allows management metadata but forwards no arbitrary organization selector", async () => {
    const fetch = vi.fn().mockResolvedValue(new Response("[]")); vi.stubGlobal("fetch", fetch);
    expect((await GET(new Request("http://console/x?organization_id=foreign"), context("alien-agents"))).status).toBe(200);
    expect(fetch.mock.calls[0][0]).toMatch(/\/v1\/alien-agents$/);
  });
  it("labels expired execution leases as awaiting resume instead of running", () => {
    expect(alienTaskStatus({ status: "running", lease_active: false } as AlienTask)).toBe("awaiting_resume");
    expect(alienTaskStatus({ status: "running", lease_active: true } as AlienTask)).toBe("running");
    expect(alienTaskStatus({ status: "awaiting_review", lease_active: false } as AlienTask)).toBe("awaiting_review");
  });
  it("registers the operational route with an explicit guest authority boundary", () => {
    expect(moduleStatusRegistry["alien-agents"].status).toBe("operational");
    expect(moduleStatusRegistry["alien-agents"].enforcement).toContain("human handoff acceptance");
  });
  it("publishes project context with an expected revision and idempotency key", async () => {
    const fetch = vi.fn().mockResolvedValue(new Response('{"version":2}')); vi.stubGlobal("fetch", fetch);
    const content = { goal: "Finish Radar", rules: "No deployment", architecture: "Next.js", setup: "npm test", current_state: "Sources saved", next_steps: "Verify sources", references: ["JOB-123"] };
    await alienService.saveProjectContext("project", content, 1, "stable-context-key");
    expect(fetch.mock.calls[0][0]).toBe("/api/control-plane/platform/alien-project-context/project");
    expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual({ ...content, base_version: 1, operation_key: "stable-context-key" });
  });
  it("binds handover to the previous agent instead of silently overwriting another transfer", async () => {
    const fetch = vi.fn().mockResolvedValue(new Response(null, { status: 204 })); vi.stubGlobal("fetch", fetch);
    await alienService.handover("task", "claude", "codex", "Resume at saved parser", "transfer-key");
    expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual({ agent_id: "claude", expected_agent_id: "codex", note: "Resume at saved parser", operation_key: "transfer-key" });
  });
  it("allows typed project-context management without exposing the guest protocol", async () => {
    const fetch = vi.fn().mockResolvedValue(new Response('{"version":1}', { status: 201 })); vi.stubGlobal("fetch", fetch);
    const response = await POST(new Request("http://console/x", { method: "POST", body: '{"rules":"Bounded scope"}' }), context("alien-project-context", "project"));
    expect(response.status).toBe(200);
    expect(await response.json()).toEqual({ version: 1 });
    expect(fetch.mock.calls[0][0]).toMatch(/\/v1\/alien-project-context\/project$/);
  });
});
